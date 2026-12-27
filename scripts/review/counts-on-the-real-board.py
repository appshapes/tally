#!/usr/bin/env python3
"""Review of Tally's Step 13: the board's counts in the built command against the real board, worked out twice.

usage: counts-on-the-real-board.py <the built tally>
"""
import datetime, hashlib, json, os, subprocess, sys

TALLY = os.path.abspath(sys.argv[1])
STATE = os.path.join(os.path.expanduser("~"), ".local", "state", "tally")
SESSIONS = os.path.join(STATE, "sessions")
if os.path.isdir(SESSIONS) and os.listdir(SESSIONS):
    sys.exit("Tally's directory is not empty: this check will not write into it")


def brigade(*args):
    return json.loads(subprocess.run(["brigade", *args], capture_output=True, text=True, timeout=30).stdout)


open_items = brigade("work-item", "list", "--all", "--json")["result"]["items"]
closed_items = brigade("work-item", "list", "--closed", "--json")["result"]["items"]
answer = brigade("roadmap", "--json")["result"]
roadmap, ended = answer["roadmap"], answer.get("ended", [])
# The listings do not name a closed roadmap item: its own page says what is under it (ADR 0011).
for r in ended:
    under = {c["id"] for c in brigade("work-item", "show", str(r["number"]), "--json")["result"].get("carries", [])}
    for i in open_items + closed_items:
        if i["id"] in under:
            i.setdefault("roadmap", r["number"])
now = datetime.datetime.now(datetime.timezone.utc)
since = now - datetime.timedelta(days=30)


def created(i):
    try:
        return datetime.datetime.fromisoformat(i["created_at"].replace("Z", "+00:00")) >= since
    except (KeyError, ValueError, AttributeError):
        return False


def count(items_open, items_closed):
    both = items_open + items_closed
    return {"work_items": len(both), "open": len(items_open), "closed": len(items_closed),
            "created_last_30_days": sum(1 for i in both if created(i))}


one = [i for i in open_items if i.get("roadmap") and i.get("tags")][0]
os.makedirs(SESSIONS, mode=0o700, exist_ok=True)
os.chmod(STATE, 0o700)
p = os.path.join(SESSIONS, hashlib.sha256(b"review-step-13").hexdigest()[:32] + ".json")
made = [p]
json.dump({"v": 1, "session_id": "review-step-13", "files": {}, "on": [], "sums": {
    str(one["number"]): {"id": one["id"], "seconds": 600, "models": {"claude-sonnet-5-5": {
        "calls": 1, "input": 1, "output": 5, "cache_read": 0, "cache_write_5m": 0, "cache_write_1h": 0,
        "cache_write_unsplit": 0, "fast_calls": 0}}}}}, open(p, "w"))
os.chmod(p, 0o600)

try:
    def tally(*args):
        r = subprocess.run([TALLY, *args], capture_output=True, text=True, timeout=120)
        return r.returncode, r.stdout, r.stderr

    rc, out, err = tally("report", "--by", "roadmap", "--json")
    got = json.loads(out)
    expect = {}
    for r in roadmap + ended:
        n = r["number"]
        expect[("roadmap", str(n))] = count([i for i in open_items if i.get("roadmap") == n], [i for i in closed_items if i.get("roadmap") == n])
    listed = {r["number"] for r in roadmap + ended}
    for n in sorted({i["roadmap"] for i in open_items + closed_items if i.get("roadmap")} - listed):
        expect[("roadmap", str(n))] = count([i for i in open_items if i.get("roadmap") == n], [i for i in closed_items if i.get("roadmap") == n])
    expect[("other", "none")] = count([i for i in open_items if not i.get("roadmap")], [i for i in closed_items if not i.get("roadmap")])
    got_counts = {(g["kind"], g["key"]): g.get("on_board") for g in got["groups"]}
    wrong = {k: (v, got_counts.get(k)) for k, v in expect.items() if got_counts.get(k) != v}
    extra = [k for k in got_counts if k not in expect and got_counts[k] is not None]
    print("--by roadmap: exit %d, %d groups | counts of %d groups worked out here: %d differ, %d groups with counts that were not expected" % (
        rc, len(got["groups"]), len(expect), len(wrong), len(extra)))
    for k, v in list(wrong.items())[:5]:
        print("   differs:", k, "here", v[0], "tally", v[1])
    print("   order is the roadmap's:", [g["key"] for g in got["groups"] if g["kind"] == "roadmap"][:len(roadmap)] == [str(r["number"]) for r in roadmap])
    print("   total from brigade roadmap equals work_items:", sum(1 for r in roadmap if got_counts[("roadmap", str(r["number"]))]["work_items"] == r["total"]), "of", len(roadmap))
    print("   groups with no row have seconds 0, no models, no rows:", all(g["seconds"] == 0 and g["models"] == {} and g["rows"] == [] for g in got["groups"] if not g["rows"]))

    rc, out, err = tally("report", "--by", "tag", "--json")
    got = json.loads(out)
    tags = sorted({t for i in open_items + closed_items for t in (i.get("tags") or [])})
    expect = {("tag", t): count([i for i in open_items if t in (i.get("tags") or [])], [i for i in closed_items if t in (i.get("tags") or [])]) for t in tags}
    expect[("other", "none")] = count([i for i in open_items if not i.get("tags")], [i for i in closed_items if not i.get("tags")])
    got_counts = {(g["kind"], g["key"]): g.get("on_board") for g in got["groups"]}
    wrong = {k: (v, got_counts.get(k)) for k, v in expect.items() if got_counts.get(k) != v}
    print("--by tag: exit %d, %d groups, %d tags on the board | counts worked out here: %d differ" % (rc, len(got["groups"]), len(tags), len(wrong)))
    for k, v in list(wrong.items())[:5]:
        print("   differs:", k, "here", v[0], "tally", v[1])
    print("   tags in the order of their names:", [g["key"] for g in got["groups"] if g["kind"] == "tag"] == tags)

    for word in ("roadmap", "tag"):
        rc, out, err = tally("report", "--by", word)
        lines = out.splitlines()
        print("---- tally report --by %s: %d lines; the first 12 and the last 6" % (word, len(lines)))
        print("\n".join(lines[:12]))
        print("  ...")
        print("\n".join(lines[-6:]))
    rc, m, _ = tally("report", "--by", "model")
    rc, pl, _ = tally("report")
    print("---- by model and the plain report are as before:", m.splitlines()[0] == "by model", "|", "on the board" not in m + pl)
finally:
    # Only what this check made. Since Step 5a Tally's directory also holds the developer's pointer and the
    # release's binaries, so the directory is never removed whole.
    for p in made:
        for q in (p, p[:-len(".json")] + ".lock"):
            try:
                os.remove(q)
            except FileNotFoundError:
                pass
    for d in (SESSIONS, STATE):
        try:
            os.rmdir(d)
        except OSError:
            pass
    print("removed this check's files again:", not any(os.path.exists(p) for p in made))
