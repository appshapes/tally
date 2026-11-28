#!/usr/bin/env python3
"""Experiment E2 of appshapes/tally, the terminal cases: a session in a real terminal, driven through tmux.

usage: terminal.py <output directory outside the repository> [seconds to wait at a dialog, default 30]

It starts terminal.sh in a tmux server of its own, types the prompts and the keys, and prints, for each case,
what Tally added beside what Claude Code itself wrote as the turn's duration. Needs tmux. The cases:

  permission  a command that needs the member's yes; the dialog is left open for the wait, then allowed
  question    the session asks a question (AskUserQuestion); it is left open for the wait, then answered
  esc         a long reply is interrupted with the Esc key; the next prompt comes 25 seconds later
  reject      a permission dialog is left open for 20 seconds and then closed with the Esc key
  clear       /clear, then a prompt

It never prints the terminal's text: it looks in it for the words of a dialog only. The log holds field names,
ids, sizes and times.
"""
import datetime, hashlib, json, os, subprocess, sys, time

HERE = os.path.dirname(os.path.abspath(__file__))
TMUX = ["tmux", "-L", "tally-e2"]
STATE = os.path.join(os.path.expanduser("~"), ".local", "state", "tally", "sessions")
OK = "Reply with the single word: ok"


def tmux(*args):
    return subprocess.run(TMUX + list(args), capture_output=True, text=True).stdout


def pane():
    return tmux("capture-pane", "-t", "e2", "-p")


def type_line(text):
    tmux("send-keys", "-t", "e2", "-l", text)
    time.sleep(0.5)
    tmux("send-keys", "-t", "e2", "Enter")


def key(name):
    tmux("send-keys", "-t", "e2", name)


class Log:
    def __init__(self, path):
        self.path = path

    def events(self):
        try:
            return [json.loads(line) for line in open(self.path, encoding="utf-8")]
        except OSError:
            return []

    def count(self, event, **facts):
        return sum(1 for e in self.events()
                   if e.get("event") == event and all(e.get("facts", {}).get(k) == v for k, v in facts.items()))

    def wait(self, event, after, seconds=120, **facts):
        """Wait until the log has more than `after` events of that kind. False when the time is over."""
        end = time.time() + seconds
        while time.time() < end:
            if self.count(event, **facts) > after:
                return True
            time.sleep(0.5)
        return False

    def sessions(self):
        out = []
        for e in self.events():
            if e.get("session_id") and e["session_id"] not in out:
                out.append(e["session_id"])
        return out


def session_file(sid):
    try:
        with open(os.path.join(STATE, hashlib.sha256(sid.encode()).hexdigest()[:32] + ".json"), encoding="utf-8") as f:
            return json.load(f)
    except (OSError, ValueError):
        return None


def tally_seconds(sid):
    s = session_file(sid) or {}
    return sum(total.get("seconds", 0) for total in (s.get("sums") or {}).values())


def tally_calls(sid):
    s = session_file(sid) or {}
    return sum(c.get("calls", 0) for total in (s.get("sums") or {}).values() for c in (total.get("models") or {}).values())


def harness_turns(sid):
    """Claude Code's own turn durations in the session's transcript, in milliseconds."""
    s = session_file(sid) or {}
    out = []
    try:
        for line in open(s.get("transcript_path") or "", "rb"):
            try:
                rec = json.loads(line)
            except ValueError:
                continue
            if isinstance(rec, dict) and rec.get("type") == "system" and rec.get("subtype") == "turn_duration":
                out.append(rec.get("durationMs"))
    except OSError:
        pass
    return out


def main():
    out = os.path.abspath(sys.argv[1])
    wait = float(sys.argv[2]) if len(sys.argv) > 2 else 30.0
    os.makedirs(out, exist_ok=True)
    log = Log(os.path.join(out, "hooks.jsonl"))
    tmux("kill-server")
    subprocess.run(TMUX + ["new-session", "-d", "-s", "e2", "-x", "170", "-y", "50",
                           "%s %s; sleep 600" % (os.path.join(HERE, "terminal.sh"), out)])
    # A folder that Claude Code has not seen asks whether it is trusted: the second choice is yes. The key
    # Enter is sent only when the pane shows the mark in front of that choice: a Down that came too early is
    # lost, and Enter on the first choice ends Claude Code.
    for _ in range(40):
        time.sleep(0.5)
        if "trust" in pane():
            for _ in range(20):
                if any(line.lstrip().startswith("❯") and "Yes" in line for line in pane().splitlines()):
                    key("Enter")
                    break
                key("Down")
                time.sleep(0.5)
            break
        if log.count("SessionStart"):
            break
    if not log.wait("SessionStart", 0, 60):
        sys.exit("the session did not start; look at the pane with: tmux -L tally-e2 attach")
    time.sleep(3)
    sid = log.sessions()[0]
    results = []

    def case(name, run):
        before = (tally_seconds(sid), tally_calls(sid), len(harness_turns(sid)))
        started = time.time()
        note = run()
        time.sleep(2)
        turns = harness_turns(sid)[before[2]:]
        entry = {"case": name, "wall_s": round(time.time() - started, 1), "tally_seconds_added": tally_seconds(sid) - before[0],
                 "tally_calls_added": tally_calls(sid) - before[1], "claude_code_turn_duration_ms": turns, "note": note}
        results.append(entry)
        print(json.dumps(entry), flush=True)

    def permission():
        dialogs, stops = log.count("PermissionRequest"), log.count("Stop")
        type_line("Run the command `touch probe-1` with the Bash tool. Then reply with the single word: done")
        if not log.wait("PermissionRequest", dialogs, 30):
            log.wait("Stop", stops, 60)
            return "no dialog came: a setting of this machine allows the command"
        time.sleep(wait)
        key("Enter")
        return "allowed after %.0f s" % wait if log.wait("Stop", stops, 60) else "no Stop came"

    def question():
        dialogs, stops = log.count("PermissionRequest"), log.count("Stop")
        type_line("Ask me one question with the AskUserQuestion tool: which colour, red or blue? Then reply with the single word I chose.")
        if not log.wait("PermissionRequest", dialogs, 30):
            log.wait("Stop", stops, 60)
            return "no question came"
        time.sleep(wait)
        key("Enter")
        return "answered after %.0f s" % wait if log.wait("Stop", stops, 60) else "no Stop came"

    def esc():
        stops = log.count("Stop")
        type_line("Write the numbers from 1 to 400, one number on each line, each followed by a sentence of ten words about that number. No tools.")
        time.sleep(6)
        key("Escape")
        time.sleep(1)
        # An Esc that comes before the reply has begun puts the prompt back into the input line: empty it.
        key("C-u"); key("C-u")
        fired = log.count("Stop") - stops
        time.sleep(24)
        type_line(OK)
        log.wait("Stop", stops + fired, 60)
        return "Esc after 6 s fired %d Stop; the next prompt came 25 s later" % fired

    def reject():
        dialogs = log.count("PermissionRequest")
        type_line("Run the command `touch probe-2` with the Bash tool. Then reply with the single word: done")
        if not log.wait("PermissionRequest", dialogs, 30):
            return "no dialog came"
        time.sleep(20)
        key("Escape")
        time.sleep(15)
        return "the dialog was closed with Esc after 20 s; then 15 s of nothing"

    case("permission", permission)
    case("question", question)
    case("esc", esc)
    case("reject", reject)

    # /clear: the session that ends and the one that starts.
    starts = log.count("SessionStart", source="clear")
    before = tally_seconds(sid)
    type_line("/clear")
    log.wait("SessionStart", starts, 30, source="clear")
    time.sleep(2)
    new = log.sessions()[-1]
    stops = log.count("Stop")
    type_line(OK)
    log.wait("Stop", stops, 60)
    events = log.events()
    ends = [e for e in events if e.get("event") == "SessionEnd" and e.get("session_id") == sid]
    begins = [e for e in events if e.get("event") == "SessionStart" and e.get("session_id") == new]
    print(json.dumps({"case": "clear", "new_session_id": new != sid, "end_reason": ends[-1]["facts"].get("reason") if ends else None,
                      "start_source": begins[-1]["facts"].get("source") if begins else None,
                      "same_parent_process": bool(ends and begins and ends[-1].get("ppid") == begins[-1].get("ppid")),
                      "seconds_between": round(begins[-1]["t"] - ends[-1]["t"], 2) if ends and begins else None,
                      "tally_seconds_added_to_the_old_session_at_its_end": tally_seconds(sid) - before,
                      "on_in_the_new_session": (session_file(new) or {}).get("on")}), flush=True)

    type_line("/exit")
    log.wait("SessionEnd", log.count("SessionEnd"), 30)
    time.sleep(2)
    tmux("kill-server")
    print(json.dumps({"sessions": log.sessions(), "tally_seconds": {s[:8]: tally_seconds(s) for s in log.sessions()},
                      "claude_code_turn_durations_ms": {s[:8]: harness_turns(s) for s in log.sessions()},
                      "at_stop_the_last_call_was_in_the_transcript": "see the log: model_calls at each Stop and at the event after it"}))
    with open(os.path.join(out, "results.json"), "w", encoding="utf-8") as f:
        json.dump({"wait_s": wait, "sessions": log.sessions(), "results": results}, f, indent=1)


if __name__ == "__main__":
    main()
