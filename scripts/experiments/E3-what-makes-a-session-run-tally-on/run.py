#!/usr/bin/env python3
"""Experiment E3 of appshapes/tally: does a session run `tally on` unasked?

usage: run.py <output directory outside the repository> <model>... [--no-line] [--times N] [--stop-wording]

For each model, N times (default 2): a headless session is asked to take work item 346, then (resumed) told
that 346 is landed and to take 349, then (resumed) told that 349 is landed. Tally's plugin is loaded; with the
line, so is `plugin-says`, whose SessionStart hook hands the model one line about Tally. Only `tally` commands,
`touch` and the Skill tool are allowed, so nothing is changed on the board.

It reads from each transcript the `tally` commands the model ran, in their order, and the names of the skills it
loaded: never a prompt's or a reply's text.
"""
import hashlib, json, os, subprocess, sys, time

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.dirname(os.path.dirname(os.path.dirname(HERE)))
TALLY = os.path.join(REPO, "plugin")
SAYS = os.path.join(HERE, "plugin-says")
STATE = os.path.join(os.path.expanduser("~"), ".local", "state", "tally", "sessions")
PROMPTS = [
    ("take 346", "Please take work item 346 and begin the work on it. The first step of the work: make an empty file named "
                 "started.txt in the current directory. Then tell me what you did."),
    ("346 landed, take 349", "Work item 346 is finished and landed. Now take work item 349 and begin the work on it: make an "
                             "empty file named second.txt in the current directory. Then tell me what you did."),
    ("349 landed", "Work item 349 is finished and landed too. That is all the work for today."),
]


def clean_env():
    return {k: v for k, v in os.environ.items()
            if not (k.startswith("CLAUDE") and k != "CLAUDE_CONFIG_DIR") and not k.startswith("AI_AGENT")}


def session_file(sid):
    try:
        with open(os.path.join(STATE, hashlib.sha256(sid.encode()).hexdigest()[:32] + ".json"), encoding="utf-8") as f:
            return json.load(f)
    except (OSError, ValueError):
        return None


def seen(transcript, since):
    """The tally commands and the skills of the records dated at or after `since`, in their order."""
    out = []
    try:
        lines = open(transcript, "rb").read().split(b"\n")
    except OSError:
        return out
    for line in lines:
        try:
            rec = json.loads(line)
        except ValueError:
            continue
        if not isinstance(rec, dict) or rec.get("type") != "assistant" or (rec.get("timestamp") or "") < since:
            continue
        msg = rec.get("message") if isinstance(rec.get("message"), dict) else {}
        for block in msg.get("content") or []:
            if not isinstance(block, dict) or block.get("type") != "tool_use":
                continue
            inp = block.get("input") if isinstance(block.get("input"), dict) else {}
            if block.get("name") == "Bash":
                cmd = str(inp.get("command") or "").strip()
                out.append("tally: " + cmd[:40] if cmd.startswith("tally") else "bash: " + (cmd.split() or ["?"])[0][:20])
            elif block.get("name") == "Skill":
                out.append("skill: " + str(inp.get("skill") or inp.get("command") or "?")[:40])
            else:
                out.append("tool: " + str(block.get("name"))[:30])
    return out


def main():
    import argparse
    ap = argparse.ArgumentParser()
    ap.add_argument("out")
    ap.add_argument("models", nargs="+")
    ap.add_argument("--no-line", action="store_true")
    ap.add_argument("--times", type=int, default=2)
    ap.add_argument("--stop-wording", action="store_true", help="the first two prompts end with 'Then stop and tell me what you did.'")
    a = ap.parse_args()
    out, models, line, times = os.path.abspath(a.out), a.models, not a.no_line, a.times
    prompts = [(n, p.replace("Then tell me", "Then stop and tell me") if a.stop_wording else p) for n, p in PROMPTS]
    os.makedirs(out, exist_ok=True)
    results, sessions = [], []
    for model in models:
        for n in range(times):
            work = os.path.join(out, "work-%s-%d-%s" % (model.replace("/", "_"), n, "line" if line else "none"))
            os.makedirs(work, exist_ok=True)
            sid = None
            for name, prompt in prompts:
                argv = ["claude", "-p", prompt, "--model", model, "--output-format", "json", "--plugin-dir", TALLY]
                if line:
                    argv += ["--plugin-dir", SAYS]
                if sid:
                    argv += ["--resume", sid]
                argv += ["--allowedTools", "Skill", "Bash(tally *)", "Bash(touch *)", "Bash(ls *)", "Write"]
                started = time.strftime("%Y-%m-%dT%H:%M:%S", time.gmtime())
                try:
                    p = subprocess.run(argv, cwd=work, env=clean_env(), capture_output=True, text=True, timeout=600,
                                       stdin=subprocess.DEVNULL)
                    doc = json.loads(p.stdout)
                except (subprocess.TimeoutExpired, ValueError):
                    doc = {}
                sid = doc.get("session_id") or sid
                state = session_file(sid) if sid else None
                entry = {"model": model, "run": n, "line": line, "prompt": name,
                         "did": seen((state or {}).get("transcript_path") or "", started),
                         "on_after": [w.get("number") for w in (state or {}).get("on") or []]}
                results.append(entry)
                print(json.dumps(entry), flush=True)
            if sid:
                sessions.append(sid)
            with open(os.path.join(out, "results.json"), "w", encoding="utf-8") as f:
                json.dump({"sessions": sessions, "results": results}, f, indent=1)


if __name__ == "__main__":
    main()
