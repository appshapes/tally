#!/usr/bin/env python3
"""Step 9a of Tally's plan: the live checks of Claude Code's own total in a session's file.

usage: live.py headless <output directory outside the repository> [model]
       live.py terminal <the output directory that E2's terminal.py was given>

headless: three short headless sessions in an empty working directory, with the outer session's CLAUDE
variables stripped and with Tally's plugin of this checkout. `make dev-on` runs first, so that the plugin's
launcher runs the binary of this checkout; run `make dev-off` afterwards.

  1  a new session, one turn
  2  the same session resumed, one turn
  3  the same session resumed with --fork-session, one turn

After 1 and 2 the session's file has `from_start` and a total, the second with more tokens than the first,
and each kind of it is what the newest `cost-state` record of the transcript holds. The fork's file has no
`from_start` and no total.

terminal: run E2's `terminal.py <dir> 5` first. It leaves two sessions: one that ended with `/clear`, and
the one after it, which ended with `/exit`. This reads `<dir>/results.json` for their ids and checks: the
first one's file has `ended_at` and no total; after one `tally report` it has a total, with more output
tokens than Tally counted for that session; the second one's file had its total with no report.

It prints ids' first characters, counts and the names of members: never a prompt's or a reply's text. It
removes nothing: whoever runs it removes the sessions' files and transcripts, by their ids, which the last
line names.
"""
import glob, hashlib, json, os, subprocess, sys

REPO = os.path.dirname(os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__)))))
PLUGIN = os.path.join(REPO, "plugin")
BIN = os.path.join(PLUGIN, "bin", "tally")
STATE = os.path.join(os.path.expanduser("~"), ".local", "state", "tally", "sessions")
OK = "Reply with the single word: ok"
KINDS = {"input": "inputTokens", "output": "outputTokens", "cache_read": "cacheReadInputTokens",
         "cache_write": "cacheCreationInputTokens"}
failed = []


def check(what, ok):
    print("   %s: %s" % (what, "yes" if ok else "NO"), flush=True)
    if not ok:
        failed.append(what)


def clean_env():
    return {k: v for k, v in os.environ.items()
            if not (k.startswith("CLAUDE") and k != "CLAUDE_CONFIG_DIR") and not k.startswith("AI_AGENT")}


def config_dir():
    return os.environ.get("CLAUDE_CONFIG_DIR") or os.path.join(os.path.expanduser("~"), ".claude")


def session_file(sid):
    try:
        with open(os.path.join(STATE, hashlib.sha256(sid.encode()).hexdigest()[:32] + ".json"), encoding="utf-8") as f:
            return json.load(f)
    except (OSError, ValueError):
        return None


def newest_record(sid):
    """The newest `cost-state` record of the session's own transcript that names the session, as Tally's four
    kinds by model; and the names of the record's members."""
    found = glob.glob(os.path.join(config_dir(), "projects", "*", sid + ".jsonl"))
    record = None
    for line in open(found[0], "rb") if found else []:
        try:
            rec = json.loads(line)
        except ValueError:
            continue
        if isinstance(rec, dict) and rec.get("type") == "cost-state" and rec.get("sessionId") == sid:
            record = rec
    if record is None:
        return None, []
    return ({model: {kind: usage.get(member) for kind, member in KINDS.items()}
             for model, usage in (record.get("modelUsage") or {}).items()}, sorted(record))


def kept(sid):
    return ((session_file(sid) or {}).get("claude_code") or {}).get("models")


def counted_output(sid):
    return sum(c.get("output", 0) for total in ((session_file(sid) or {}).get("sums") or {}).values()
               for c in (total.get("models") or {}).values())


def tokens(models):
    return {kind: sum(m.get(kind, 0) for m in (models or {}).values()) for kind in KINDS}


def headless(out, model):
    work = os.path.join(out, "work")
    os.makedirs(work, exist_ok=True)
    subprocess.run(["make", "dev-on"], cwd=REPO, check=True, stdout=subprocess.DEVNULL)
    sessions = []

    def claude(label, *args):
        p = subprocess.run(["claude", "-p", OK, "--model", model, "--output-format", "json", "--plugin-dir", PLUGIN, *args],
                           cwd=work, env=clean_env(), capture_output=True, text=True, timeout=420, stdin=subprocess.DEVNULL)
        try:
            sid = json.loads(p.stdout).get("session_id")
        except ValueError:
            sid = None
        print("== %s: exit %d, session %s" % (label, p.returncode, (sid or "none")[:8]), flush=True)
        if sid and sid not in sessions:
            sessions.append(sid)
        return sid

    def from_start_with_the_records_total(sid):
        file, (record, members) = session_file(sid) or {}, newest_record(sid)
        print("   the record's members:", ", ".join(members))
        print("   the record:", json.dumps(record, sort_keys=True))
        print("   the file:  ", json.dumps(kept(sid), sort_keys=True))
        check("the file has from_start", file.get("from_start") is True)
        check("the file has ended_at", bool(file.get("ended_at")))
        check("the file has a total, and each kind of it is the newest record's", record is not None and kept(sid) == record)
        check("the file holds no cost and no duration", not any(w in json.dumps(file.get("claude_code")) for w in ("ost", "uration")))
        return tokens(kept(sid))

    sid = claude("1 a new session")
    if not sid:
        sys.exit("no session")
    first = from_start_with_the_records_total(sid)
    claude("2 the same session, resumed", "--resume", sid)
    second = from_start_with_the_records_total(sid)
    print("   the totals added over the models: first %s, second %s" % (first, second))
    check("the second total has more tokens than the first", all(second[k] >= first[k] for k in KINDS) and second["output"] > first["output"])
    fork = claude("3 the same session, resumed with --fork-session", "--resume", sid, "--fork-session")
    file = session_file(fork or "") or {}
    record, _ = newest_record(fork or "")
    check("the fork is a session of its own", bool(fork) and fork != sid)
    check("the fork's transcript has a record", record is not None)
    check("the fork's file has no from_start", bool(file) and "from_start" not in file)
    check("the fork's file has no total", bool(file) and "claude_code" not in file)
    check("the first session's file still has its total", kept(sid) is not None and tokens(kept(sid)) == second)
    print("sessions:", sessions)


def terminal(out):
    with open(os.path.join(out, "results.json"), encoding="utf-8") as f:
        sessions = json.load(f)["sessions"]
    if len(sessions) != 2:
        sys.exit("terminal.py left %d sessions, not two" % len(sessions))
    cleared, after = sessions
    print("== the session that ended with /clear, %s, right after the run" % cleared[:8])
    file, (record, _) = session_file(cleared) or {}, newest_record(cleared)
    check("its file has from_start", file.get("from_start") is True)
    check("its file has ended_at", bool(file.get("ended_at")))
    check("its file has no total", bool(file) and "claude_code" not in file)
    check("its transcript has a record", record is not None)
    print("== the session after the clear, %s, with no report" % after[:8])
    file, (record_after, _) = session_file(after) or {}, newest_record(after)
    check("its file has from_start", file.get("from_start") is True)
    check("its file has a total, and each kind of it is the newest record's", record_after is not None and kept(after) == record_after)
    print("== one `tally report`")
    env = clean_env()
    p = subprocess.run([BIN, "report"], env=env, capture_output=True, text=True, timeout=60, stdin=subprocess.DEVNULL)
    check("the report exits 0 with nothing on stderr", p.returncode == 0 and p.stderr == "")
    check("the report prints nothing of the total", "own total" not in p.stdout and "claude_code" not in p.stdout)
    check("the cleared session's file now has a total, and each kind of it is the newest record's", record is not None and kept(cleared) == record)
    total, counted = tokens(kept(cleared))["output"], counted_output(cleared)
    print("   output tokens: Claude Code's total %d, Tally counted %d" % (total, counted))
    check("the total has more output tokens than Tally counted", total > counted)
    print("sessions:", sessions)


def main():
    if len(sys.argv) >= 3 and sys.argv[1] == "headless":
        headless(os.path.abspath(sys.argv[2]), sys.argv[3] if len(sys.argv) > 3 else "sonnet")
    elif len(sys.argv) == 3 and sys.argv[1] == "terminal":
        terminal(os.path.abspath(sys.argv[2]))
    else:
        sys.exit(__doc__)
    if failed:
        sys.exit("NOT as the step says: " + "; ".join(failed))
    print("all as the step says")


if __name__ == "__main__":
    main()
