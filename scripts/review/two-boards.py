#!/usr/bin/env python3
"""Review of Tally's Step 11: the built binary, driven through its hooks and commands in a HOME of its own.

usage: two-boards.py <the built tally> <a work directory>
"""
import datetime, hashlib, json, os, shutil, stat, subprocess, sys, time

TALLY, WORK = os.path.abspath(sys.argv[1]), os.path.abspath(sys.argv[2])
HOME = os.path.join(WORK, "home")
STATE = os.path.join(HOME, ".local", "state", "tally", "sessions")
shutil.rmtree(WORK, ignore_errors=True)
os.makedirs(HOME)


def fake(name, body):
    d = os.path.join(WORK, "bin-" + name)
    os.makedirs(d)
    p = os.path.join(d, "brigade")
    with open(p, "w") as f:
        f.write("#!/bin/sh\ncat <<'EOF'\n" + body + "\nEOF\n")
    os.chmod(p, 0o755)
    return d


BIN = {
    "a": fake("a", '{"ok":true,"result":{"item":{"id":"aaaaaaaaaaaaaaaa"}}}'),
    "b": fake("b", '{"ok":true,"result":{"item":{"id":"bbbbbbbbbbbbbbbb"}}}'),
    "a2": fake("a2", '{"ok":true,"result":{"item":{"id":"aaaaaaaa22222222"}}}'),
    "esc": fake("esc", '{"ok":true,"result":{"item":{"id":"\\u001b[31mred"}}}'),
    "long": fake("long", '{"ok":true,"result":{"item":{"id":"' + "x" * 65 + '"}}}'),
    "empty": fake("empty", '{"ok":true,"result":{"item":{"id":""}}}'),
    "nf": fake("nf", '{"ok":false,"error":{"code":"not_found"}}'),
    "oknf": fake("oknf", '{"ok":true,"result":{"item":{"id":"bad id"}},"error":{"code":"not_found"}}'),
    "none": os.path.join(WORK, "bin-none"),
}
os.makedirs(BIN["none"])


def run(args, sid=None, path=None, stdin=None):
    env = {"HOME": HOME, "PATH": (BIN[path] if path else BIN["none"]) + ":/bin:/usr/bin"}
    if sid:
        env["CLAUDE_CODE_SESSION_ID"] = sid
    p = subprocess.run([TALLY] + args, env=env, input=stdin, capture_output=True, text=True, timeout=30)
    return p.returncode, p.stdout, p.stderr


def now():
    return datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%S.%f")[:-3] + "Z"


def hook(event, sid, transcript, **more):
    body = dict(session_id=sid, transcript_path=transcript, **more)
    rc, out, err = run(["hook", event], stdin=json.dumps(body))
    assert rc == 0, (event, rc, err)
    return out, err


def state_file(sid):
    with open(os.path.join(STATE, hashlib.sha256(sid.encode()).hexdigest()[:32] + ".json")) as f:
        return json.load(f)


def session(sid, path, number=346, out_tokens=20, off=False):
    """One session: a start, a prompt, `tally on`, one model call, a Stop."""
    t = os.path.join(WORK, sid + ".jsonl")
    hook("SessionStart", sid, t, source="startup")
    hook("UserPromptSubmit", sid, t)
    rc, out, err = run(["on", str(number)], sid=sid, path=path)
    with open(t, "a") as f:
        f.write(json.dumps({"type": "assistant", "timestamp": now(), "message": {
            "id": "msg_" + sid, "model": "claude-sonnet-5-5",
            "usage": {"input_tokens": 10, "output_tokens": out_tokens, "cache_read_input_tokens": 0,
                      "cache_creation_input_tokens": 0}}}) + "\n")
    time.sleep(1.2)
    if off:
        rc2, out2, err2 = run(["off", str(number)], sid=sid, path=path)
    hook("Stop", sid, t)
    return rc, out.strip(), err.strip()


def show(title, args, **kw):
    rc, out, err = run(args, **kw)
    print("--- %s (exit %d)" % (title, rc))
    print(out, end="")
    if err:
        print("stderr: " + err, end="")
    return out


def totals_of_files():
    secs, outs = 0, 0
    for name in os.listdir(STATE):
        if name.endswith(".json"):
            s = json.load(open(os.path.join(STATE, name)))
            for sum_ in s.get("sums", {}).values():
                secs += sum_["seconds"]
                outs += sum(m["output"] for m in sum_["models"].values())
    return secs, outs


def totals_of_rows():
    rows = json.loads(run(["report", "--json"])[1])["rows"]
    return sum(r["seconds"] for r in rows), sum(m["output"] for r in rows for m in r["models"].values()), rows


print("== 1. ids that are no ids, and the two kinds of not found")
for name in ("esc", "long", "empty", "nf", "oknf"):
    sid = "s-" + name
    t = os.path.join(WORK, sid + ".jsonl")
    hook("SessionStart", sid, t, source="startup")
    rc, out, err = run(["on", "346"], sid=sid, path=name)
    on = state_file(sid).get("on") if os.path.exists(os.path.join(STATE, hashlib.sha256(sid.encode()).hexdigest()[:32] + ".json")) else None
    print("%-6s exit %d | stdout %r | stderr %r | on %s" % (name, rc, out.strip(), err.strip()[:90], on))
shutil.rmtree(STATE)

print("== 2. one id and a session with no brigade: one row")
print(session("s-a1", "a"))
print(session("s-none", None))
print("file of s-a1: on", state_file("s-a1")["on"], "| sum id", state_file("s-a1")["sums"]["346"].get("id"))
print("file of s-none: on", state_file("s-none")["on"], "| sum id", state_file("s-none")["sums"]["346"].get("id"))
show("tally report", ["report"])

print("== 3. a second id: two rows, and the row with no id")
print(session("s-b1", "b"))
show("tally report", ["report"])
show("tally report 346 --json", ["report", "346", "--json"])

print("== 4. on, a call and off inside one turn: the sum has the id")
print(session("s-a-off", "a", number=501, off=True))
print("file of s-a-off: on", state_file("s-a-off")["on"], "| sum 501", {k: v for k, v in state_file("s-a-off")["sums"]["501"].items() if k != "models"})

print("== 5. two ids that begin with the same 8 characters print whole")
print(session("s-a2", "a2"))
show("tally report 346", ["report", "346"])

print("== 6. the rows add up to the files")
fs, fo = totals_of_files()
rs, ro, rows = totals_of_rows()
print("files: %d s, %d output tokens | rows: %d s, %d output tokens | %s" % (fs, fo, rs, ro, "equal" if (fs, fo) == (rs, ro) else "NOT EQUAL"))
print("rows:", [(r["number"], r["id"][:8], r["seconds"]) for r in rows])

print("== 7. a file as the first version wrote it: an id in `on`, none in the sum, the session ended")
sid = "s-v1"
v1 = {"v": 1, "session_id": sid, "files": {}, "on": [{"number": 777, "id": "cccccccccccccccc"}],
      "sums": {"777": {"seconds": 600, "models": {"claude-sonnet-5-5": {"calls": 3, "input": 1, "output": 9, "cache_read": 0,
               "cache_write_5m": 0, "cache_write_1h": 0, "cache_write_unsplit": 0, "fast_calls": 0}}}}}
p = os.path.join(STATE, hashlib.sha256(sid.encode()).hexdigest()[:32] + ".json")
with open(p, "w") as f:
    json.dump(v1, f)
os.chmod(p, 0o600)
show("tally report 777 --json", ["report", "777", "--json"])

print("== 8. a file with a key that is no number is left out, and the report goes on")
sid = "s-badkey"
bad = dict(v1, session_id=sid, sums={"0346": v1["sums"]["777"]})
p = os.path.join(STATE, hashlib.sha256(sid.encode()).hexdigest()[:32] + ".json")
with open(p, "w") as f:
    json.dump(bad, f)
os.chmod(p, 0o600)
rc, out, err = run(["report", "346"])
print("exit %d | stderr %r" % (rc, err.strip()[:120]))
print(out, end="")
