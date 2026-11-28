#!/usr/bin/env python3
"""Experiment E4 of appshapes/tally: what the `cost-state` record of Claude Code holds over a resume and a fork.

usage: run.py <output directory outside the repository> [model]

It runs four short headless sessions in an empty working directory, with the outer session's CLAUDE variables
stripped and no plugin of this repository:

  1  a new session, one turn
  2  the same session resumed, one turn
  3  the same session resumed again, one turn
  4  the same session resumed with --fork-session, one turn

After each it reads the session's transcript and prints, for every `cost-state` record in it: which line it is
on, its time, and the tokens of its `modelUsage` added over the models. Beside them it prints the tokens of
the model calls that the transcript itself shows, counted by hand, a message id one time, in all and since the
record before. It writes ids, counts and times: never a prompt's or a reply's text. `results.json` in the
output directory has the same, by model.

To see a record over `/clear`, run E2's terminal.py and give its two session ids to read.py.
"""
import glob, json, os, subprocess, sys

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
from read import config_dir, read_transcript, show  # noqa: E402

OK = "Reply with the single word: ok"


def clean_env():
    return {k: v for k, v in os.environ.items()
            if not (k.startswith("CLAUDE") and k != "CLAUDE_CONFIG_DIR") and not k.startswith("AI_AGENT")}


def main():
    out = os.path.abspath(sys.argv[1])
    model = sys.argv[2] if len(sys.argv) > 2 else "sonnet"
    work = os.path.join(out, "work")
    os.makedirs(work, exist_ok=True)
    results = []

    def claude(label, *args):
        p = subprocess.run(["claude", "-p", OK, "--model", model, "--output-format", "json", *args],
                           cwd=work, env=clean_env(), capture_output=True, text=True, timeout=420, stdin=subprocess.DEVNULL)
        try:
            sid = json.loads(p.stdout).get("session_id")
        except ValueError:
            sid = None
        print("== %s: exit %d, session %s" % (label, p.returncode, (sid or "none")[:8]), flush=True)
        if not sid:
            return None
        found = glob.glob(os.path.join(config_dir(), "projects", "*", sid + ".jsonl"))
        if not found:
            print("   no transcript")
            return sid
        entry = read_transcript(found[0])
        entry.update(label=label, session_id=sid)
        results.append(entry)
        show(entry)
        return sid

    sid = claude("1 a new session")
    if sid:
        claude("2 the same session, resumed", "--resume", sid)
        claude("3 the same session, resumed again", "--resume", sid)
        claude("4 the same session, resumed with --fork-session", "--resume", sid, "--fork-session")
    with open(os.path.join(out, "results.json"), "w", encoding="utf-8") as f:
        json.dump(results, f, indent=1)
    print("sessions:", sorted({r["session_id"] for r in results}))


if __name__ == "__main__":
    main()
