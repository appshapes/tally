#!/usr/bin/env python3
"""Step 11 of Tally's plan: the live check that a sum keeps its work item's id.

usage: live.py <number> <a checkout on a team with a board> [<a checkout on another team>]

In each directory it runs one short headless session with Tally's plugin: the model runs `tally on <number>`
and replies. Then it prints, for each session, the first 8 characters of the ids that the session's file holds
for the number, in `on` and in its sum, and at the end what `tally report <number>` prints.

With two directories on two teams whose boards both have the number, the report prints two rows.

It prints ids' first characters, counts and times: never a prompt's or a reply's text. The sessions run with
the outer session's CLAUDE variables stripped. They leave their files in Tally's directory and their
transcripts in Claude Code's; whoever runs this removes them.
"""
import hashlib, json, os, subprocess, sys

REPO = os.path.dirname(os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__)))))
PLUGIN = os.path.join(REPO, "plugin")
# The plugin's launcher. Run `make dev-on` first, so that it runs the binary of this checkout.
BIN = os.path.join(PLUGIN, "bin", "tally")
STATE = os.path.join(os.path.expanduser("~"), ".local", "state", "tally", "sessions")


def clean_env():
    return {k: v for k, v in os.environ.items()
            if not (k.startswith("CLAUDE") and k != "CLAUDE_CONFIG_DIR") and not k.startswith("AI_AGENT")}


def session_file(sid):
    name = hashlib.sha256(sid.encode()).hexdigest()[:32] + ".json"
    try:
        with open(os.path.join(STATE, name), encoding="utf-8") as f:
            return json.load(f)
    except (OSError, ValueError):
        return None


def main():
    if len(sys.argv) not in (3, 4) or not sys.argv[1].isdigit():
        sys.exit(__doc__)
    number, dirs = sys.argv[1], sys.argv[2:]
    command = "tally on " + number
    prompt = "Run the command `%s` with the Bash tool. Then reply with the single word: done" % command
    for i, d in enumerate(dirs):
        p = subprocess.run(["claude", "-p", prompt, "--model", "sonnet", "--output-format", "json", "--plugin-dir", PLUGIN,
                            "--allowedTools", "Bash(%s)" % command],
                           cwd=d, env=clean_env(), capture_output=True, text=True, timeout=420, stdin=subprocess.DEVNULL)
        try:
            sid = json.loads(p.stdout).get("session_id")
        except ValueError:
            sid = None
        s = session_file(sid) if sid else None
        if not s:
            print("session %d: exit %s, no session file" % (i + 1, p.returncode))
            continue
        on = [w.get("id", "")[:8] for w in s.get("on", []) if str(w.get("number")) == number]
        total = s.get("sums", {}).get(number) or {}
        print("session %d: exit %s, session %s, on has the id %s, the sum has the id %r, %d seconds, %d calls" % (
            i + 1, p.returncode, sid[:8], on, total.get("id", "")[:8], total.get("seconds", 0),
            sum(m.get("calls", 0) for m in total.get("models", {}).values())))
    report = subprocess.run([BIN, "report", number], env=clean_env(), capture_output=True, text=True)
    print("tally report %s:" % number)
    print(report.stdout, end="")


if __name__ == "__main__":
    main()
