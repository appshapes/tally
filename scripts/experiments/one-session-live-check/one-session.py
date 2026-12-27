#!/usr/bin/env python3
"""One real headless session, counted by Tally and counted a second time from its transcript (work item 661).

usage: one-session.py <output directory outside the repository> [model]

Run it on a machine where Tally has no session file, so that `tally report` covers this session alone, and no
developer's pointer: the script stops when it finds either. It needs Claude Code, signed in, and Go: it runs
`make dev-on` itself, so the plugin's launcher runs the binary of this checkout.

The session has five turns: `tally on 661`; one subagent; `tally`; `tally off 661`; and one turn with nothing
on. The counts are held three ways, by model: Tally's file, the lines that `tally` prints and the lines that
`tally report` prints, each against Step 3's count by hand of the transcript and its subagent files. The split
is held too: after three turns each call is on 661, but for the one that asked for `tally on`, which can be on
either side; and the last turn is on no work item. Then the modes of Tally's directories and files.

It prints counts, modes, versions and the session's id: never a prompt's or a reply's text. It removes nothing,
also when it stops early: run `make dev-off`, and remove the session's files and its transcript by that id.
"""
import json, os, platform, re, stat, subprocess, sys

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.join(os.path.dirname(HERE), "step-3-live-checks"))
from live import BIN, OK, REPO, STATE, TALLY, Runs, by_hand, clean_env, session_file, tally_sums  # noqa: E402

KINDS = ("calls", "input", "output", "cache_read", "cache_write")
LINE = re.compile(r"^  (.+): ([\d,]+) calls(?:, fast calls [\d,]+)?, input ([\d,]+), output ([\d,]+), "
                  r"cache read ([\d,]+), cache write ([\d,]+)$")
failed = []


def check(what, ok):
    print("   %s: %s" % (what, "yes" if ok else "NO"), flush=True)
    if not ok:
        failed.append(what)


def tally(sid, *args):
    p = subprocess.run([BIN, *args], env=clean_env({"CLAUDE_CODE_SESSION_ID": sid}), capture_output=True, text=True,
                       timeout=60, stdin=subprocess.DEVNULL)
    if p.returncode or p.stderr:
        failed.append("tally %s: exit %d" % (" ".join(args), p.returncode))
        print(p.stderr)
    return p.stdout


def printed(text):
    """The counts that a command printed, added over the work items, by model. Claude Code's own total, which a
    report prints after them, has no `calls` and so no line here."""
    models = {}
    for line in text.splitlines():
        found = LINE.match(line)
        if found:
            m = models.setdefault(found[1], dict.fromkeys(KINDS, 0))
            for kind, n in zip(KINDS, found.groups()[1:]):
                m[kind] += int(n.replace(",", ""))
    return models


def tool_output_has(transcript, words):
    """Whether a tool's result in the session's own transcript has these words."""
    for line in open(transcript, encoding="utf-8"):
        rec = json.loads(line)
        content = (rec.get("message") or {}).get("content") if rec.get("type") == "user" else None
        for part in content if isinstance(content, list) else []:
            if part.get("type") == "tool_result" and words in json.dumps(part.get("content"), ensure_ascii=False):
                return True
    return False


def compare(when, sid, *commands):
    hand = by_hand(tally_sums(sid)["transcript"])["models"]
    print("== %s\n   by hand: %s" % (when, json.dumps(hand, sort_keys=True)))
    check("there is something to compare", bool(hand))
    check("Tally's file has the transcript's counts", tally_sums(sid)["models"] == hand)
    for args in commands:
        check("`%s` prints the transcript's counts" % " ".join(("tally",) + args), printed(tally(sid, *args)) == hand)
    return hand


def mode(path):
    return stat.S_IMODE(os.lstat(path).st_mode)


def main():
    if len(sys.argv) < 2:
        sys.exit(__doc__)
    if os.path.isdir(STATE) and any(n.endswith(".json") for n in os.listdir(STATE)):
        sys.exit("Tally has session files here: the report would cover more than this session")
    out = os.path.abspath(sys.argv[1])
    if os.path.lexists(os.path.join(os.path.dirname(STATE), "dev-binary")):
        sys.exit("a developer's pointer is here already: `make dev-on` would write over it")
    # A usual umask, so that the private modes of `sessions` and its files are Tally's own doing. `make dev-on`
    # makes the directory above them and the pointer, with a umask of its own.
    os.umask(0o022)
    subprocess.run(["make", "dev-on"], cwd=REPO, check=True, stdout=subprocess.DEVNULL)
    print(platform.system(), platform.machine(), subprocess.run(["claude", "--version"], capture_output=True, text=True).stdout.strip())

    r = Runs(out, sys.argv[2] if len(sys.argv) > 2 else "sonnet")
    sid = None

    def turn(case, prompt, *allowed):
        args = (["--resume", sid] if sid else []) + (["--allowedTools", *allowed] if allowed else [])
        entry = r.claude(case, prompt, *args, plugins=(TALLY,))
        check("the turn ended well, in the same session", entry["exit"] == 0 and sid in (None, entry["session_id"]))
        if entry["exit"] != 0 or not entry["session_id"]:
            sys.exit("the turn failed: is Claude Code signed in?")
        return entry["session_id"]

    run = "Run the command `%s` with the Bash tool. Then reply with the single word: done"
    sid = turn("1 tally on 661", run % "tally on 661", "Bash(tally on 661)")
    print("   session", sid)
    check("the session is on 661", tally_sums(sid)["on"] == [661])
    turn("2 one subagent", "Start exactly one subagent with the Agent tool and ask it to reply with the single word ok. "
         "When it has answered, reply with the single word: done", "Agent", "Task")
    turn("3 tally", run % "tally", "Bash(tally)")
    transcript = tally_sums(sid)["transcript"]
    check("the transcript that Tally read is this session's", os.path.basename(transcript) == sid + ".jsonl")
    check("the subagent has a transcript of its own", by_hand(transcript)["files"] == 2)
    # `661 (on)` is a line of `tally` alone: `tally on 661` prints `on: 661`.
    check("the session's own `tally` said that 661 is on", tool_output_has(transcript, "661 (on)"))
    hand = compare("after three turns with 661 on", sid, ())
    split = tally_sums(sid)["by_work_item"]
    # The call that asked for `tally on` is on no work item when the transcript held it as the command read, and
    # on 661 when it came later (the plan's section 4, "Rules settled for step 2", point 3). Both were seen.
    none, all_calls = split.get("(no work item)", {}).get("calls", 0), sum(m["calls"] for m in hand.values())
    print("   the call that asked for `tally on` is on " + ("661" if none == 0 else "no work item"))
    check("each call is on 661, but for that one", none in (0, 1) and split["661"]["calls"] == all_calls - none)
    turn("4 tally off 661", run % "tally off 661", "Bash(tally off 661)")
    check("the session is on nothing", tally_sums(sid)["on"] == [])
    before = tally_sums(sid)["by_work_item"]
    turn("5 a turn with nothing on", OK)
    after = tally_sums(sid)["by_work_item"]
    check("the last turn added nothing to 661", after["661"] == before["661"])
    check("the last turn is on no work item", after.get("(no work item)", {}).get("calls", 0) > before.get("(no work item)", {}).get("calls", 0))
    compare("after the session's end", sid, (), ("report",))
    check("the session's file has no open turn", session_file(sid).get("turn") is None)

    print("   by work item: " + json.dumps(after, sort_keys=True))

    print("== modes")
    root = os.path.dirname(STATE)
    for folder, _, names in os.walk(root):
        print("   %04o %s/" % (mode(folder), os.path.relpath(folder, root)))
        check("the directory is 0700", mode(folder) == 0o700)
        for name in sorted(names):
            print("   %04o %s" % (mode(os.path.join(folder, name)), name))
            check("the file is 0600", mode(os.path.join(folder, name)) == 0o600)

    print("\n" + tally(sid, "report"))
    if failed:
        sys.exit("NOT as work item 661 says: " + "; ".join(failed))
    print("all as work item 661 says")


if __name__ == "__main__":
    main()
