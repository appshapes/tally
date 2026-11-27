#!/usr/bin/env python3
"""Experiment E1 driver: short headless Claude Code sessions with the logging plugin of this folder.

usage: run.py <output directory outside the repository> [model] [letters of the cases to run]

It writes hooks.jsonl (one line for each hook call, written by plugin/log-hook) and runs.json (one entry for each
case) into the output directory. Nothing it writes holds a prompt, a reply or a file's content. Each session
runs in an empty working directory, so no project's own plugins or team file take part.
"""
import json
import os
import signal
import subprocess
import sys
import time

HERE = os.path.dirname(os.path.abspath(__file__))
OK = "Reply with the single word: ok"


def clean_env(extra):
    """The outer session's variables are stripped by prefix; CLAUDE_CONFIG_DIR is kept."""
    env = {
        k: v
        for k, v in os.environ.items()
        if not (k.startswith("CLAUDE") and k != "CLAUDE_CONFIG_DIR") and not k.startswith("AI_AGENT")
    }
    env.update(extra)
    return env


class Runs:
    def __init__(self, out, model):
        self.out, self.model, self.log = out, model, os.path.join(out, "hooks.jsonl")
        self.work = os.path.join(out, "work")
        os.makedirs(self.work, exist_ok=True)
        open(self.log, "w").close()
        self.runs = []

    def mark(self, case):
        with open(self.log, "a", encoding="utf-8") as f:
            f.write(json.dumps({"marker": case, "t": time.time()}) + "\n")

    def argv(self, plugin, prompt, args):
        return ["claude", "-p", prompt, "--model", self.model, "--plugin-dir", os.path.join(HERE, plugin),
                "--output-format", "json", *args]

    def claude(self, case, plugin, prompt, *args, extra=None, timeout=240):
        self.mark(case)
        env = clean_env({"TALLY_E1_LOG": self.log, **(extra or {})})
        started = time.time()
        try:
            p = subprocess.run(self.argv(plugin, prompt, args), cwd=self.work, env=env, capture_output=True,
                               text=True, timeout=timeout, stdin=subprocess.DEVNULL)
            code, stdout = p.returncode, p.stdout
        except subprocess.TimeoutExpired:
            code, stdout = "timeout", ""
        entry = {"case": case, "exit": code, "wall_s": round(time.time() - started, 2)}
        try:
            doc = json.loads(stdout)
            entry["session_id"] = doc.get("session_id")
            entry["result_chars"] = len(doc.get("result") or "")
            entry["result_is_session_id"] = (doc.get("result") or "").strip() == doc.get("session_id")
        except ValueError:
            entry["session_id"] = None
        self.runs.append(entry)
        print(case, entry["exit"], entry["wall_s"], flush=True)
        return entry

    def interrupt(self, case, plugin, prompt, after):
        """SIGINT to a headless session in the middle of a turn. It is not the Esc key of a terminal session."""
        self.mark(case)
        env = clean_env({"TALLY_E1_LOG": self.log})
        started = time.time()
        p = subprocess.Popen(self.argv(plugin, prompt, []), cwd=self.work, env=env, stdin=subprocess.DEVNULL,
                             stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        time.sleep(after)
        p.send_signal(signal.SIGINT)
        try:
            code = p.wait(timeout=30)
        except subprocess.TimeoutExpired:
            p.kill()
            code = "killed"
        self.runs.append({"case": case, "exit": code, "wall_s": round(time.time() - started, 2)})
        print(case, code, flush=True)

    def save(self):
        with open(os.path.join(self.out, "runs.json"), "w", encoding="utf-8") as f:
            json.dump(self.runs, f, indent=1)


def main():
    if len(sys.argv) < 2:
        sys.exit(__doc__)
    r = Runs(os.path.abspath(sys.argv[1]), sys.argv[2] if len(sys.argv) > 2 else "haiku")
    only = sys.argv[3] if len(sys.argv) > 3 else ""  # letters of the cases to run, such as DHI; empty for all
    if only:
        whole = r.claude
        r.claude = lambda case, *a, **k: whole(case, *a, **k) if case[0] in only else {}
        if "G" not in only:
            r.interrupt = lambda *a, **k: None

    first = r.claude("A one turn", "plugin", OK)
    sid = first.get("session_id")
    if sid:
        for i in range(1, 21):
            r.claude("B resumed turn %02d" % i, "plugin", OK, "--resume", sid)
    r.claude("C subagent", "plugin",
             "Start exactly one subagent with the Agent tool and ask it to reply with the single word ok. "
             "When it has answered, reply with the single word: done",
             "--allowedTools", "Agent", "Task")
    r.claude("D command sees the session id", "plugin",
             "Run the command `printenv CLAUDE_CODE_SESSION_ID` with the Bash tool. Reply with exactly what it "
             "printed and nothing else.",
             "--allowedTools", "Bash(printenv CLAUDE_CODE_SESSION_ID)")
    r.claude("H path without the plugins' entries", "plugin", OK, extra={"PATH": os.pathsep.join(
        x for x in os.environ.get("PATH", "").split(os.pathsep) if "/plugins/" not in x)})
    r.claude("I slow subagent", "plugin",
             "Start exactly one subagent with the Agent tool. Its whole task: run the command `sleep 12` with the "
             "Bash tool, then reply with the single word ok. Do not wait for it: reply with the single word "
             "started. When it has answered, reply with the single word: done",
             "--allowedTools", "Agent", "Task", "Bash(sleep 12)")
    r.claude("J background command", "plugin",
             "Run the command `sleep 15` with the Bash tool in the background: set run_in_background to true. Do "
             "not wait for it. Reply with the single word: started",
             "--allowedTools", "Bash(sleep 15)")
    r.claude("E stop hook of 3 s, foreground", "plugin-slow", OK, extra={"TALLY_E1_SLEEP": "3"})
    r.claude("F stop hook of 3 s, async", "plugin-async", OK, extra={"TALLY_E1_SLEEP": "3"})
    r.interrupt("G SIGINT in a turn", "plugin", "Count from 1 to 600, one number on each line.", after=6)
    time.sleep(6)  # let a late async hook write its line
    r.save()


if __name__ == "__main__":
    main()
