#!/usr/bin/env python3
"""Review of Tally's Step 12: the built command against the real board of this session's team.

usage: groups-on-the-real-board.py <the built tally>

It writes a few session files of its own into Tally's directory (which must be empty or absent), runs the three
reports, works out the groups by itself from brigade's answers, compares, and removes its files again.
It prints numbers, ids' first characters, tags and roadmap titles: all of them the team's own board.
"""
import hashlib, json, os, subprocess, sys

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
roadmap = answer["roadmap"] + sorted(answer.get("ended", []), key=lambda r: r["number"])
work = open_items + closed_items
# The listings do not name a closed roadmap item: its own page says what is under it (ADR 0011).
for r in answer.get("ended", []):
    under = {c["id"] for c in brigade("work-item", "show", str(r["number"]), "--json")["result"].get("carries", [])}
    for i in work:
        if i["id"] in under:
            i.setdefault("roadmap", r["number"])
print("board: %d open, %d closed, %d roadmap items" % (len(open_items), len(closed_items), len(roadmap)))


def pick(pred, n=1, pool=None):
    out = [i for i in (pool or work) if pred(i)][:n]
    return out


chosen = []
chosen += pick(lambda i: i.get("roadmap") and i.get("tags"), 3, open_items)
chosen += pick(lambda i: i.get("roadmap"), 1, closed_items)
chosen += pick(lambda i: not i.get("roadmap") and len(i.get("tags") or []) >= 2, 1)
chosen += pick(lambda i: not i.get("tags") and not i.get("roadmap"), 1)
numbers = {i["number"] for i in chosen}
idless = pick(lambda i: i["number"] not in numbers and i.get("tags"), 1)[0]
twice = pick(lambda i: i["number"] not in numbers and i["number"] != idless["number"] and i.get("roadmap"), 1)[0]
ritem = roadmap[0]

MODEL = "claude-sonnet-5-5"


def counts(out):
    return {MODEL: {"calls": 1, "input": 1, "output": out, "cache_read": 0, "cache_write_5m": 0, "cache_write_1h": 0,
                    "cache_write_unsplit": 0, "fast_calls": 0}}


# (number, id, seconds, output tokens): what each sum of the made-up sessions holds
sums_a, sums_b = {}, {}
n = 0
for it in chosen:
    n += 1
    sums_a[str(it["number"])] = {"id": it["id"], "seconds": 600 * n, "models": counts(100 * n)}
sums_a[str(ritem["number"])] = {"id": ritem["id"], "seconds": 60, "models": counts(7)}
sums_a["999999"] = {"id": "ffffffffffffffff", "seconds": 120, "models": counts(11)}
sums_a[str(idless["number"])] = {"seconds": 180, "models": counts(13)}
sums_a[str(twice["number"])] = {"id": twice["id"], "seconds": 240, "models": counts(17)}
sums_a[""] = {"seconds": 300, "models": counts(19)}
sums_b[str(twice["number"])] = {"id": "0000000000000000", "seconds": 360, "models": counts(23)}

os.makedirs(SESSIONS, mode=0o700, exist_ok=True)
os.chmod(STATE, 0o700)
made = []
for sid, sums in (("review-step-12-a", sums_a), ("review-step-12-b", sums_b)):
    p = os.path.join(SESSIONS, hashlib.sha256(sid.encode()).hexdigest()[:32] + ".json")
    made.append(p)
    with open(p, "w") as f:
        json.dump({"v": 1, "session_id": sid, "files": {}, "on": [], "sums": sums}, f)
    os.chmod(p, 0o600)

try:
    def tally(*args):
        p = subprocess.run([TALLY, *args], capture_output=True, text=True, timeout=120)
        return p.returncode, p.stdout, p.stderr

    by_id = {i["id"]: i for i in work}
    by_number = {i["number"]: i for i in work}
    r_by_id = {r["id"]: r for r in roadmap}
    r_by_number = {r["number"]: r for r in roadmap}

    # ---- by roadmap item
    rc, out, err = tally("report", "--by", "roadmap", "--json")
    got = json.loads(out)
    print("--by roadmap --json: exit %d, board %s, %d groups, %d rows, stderr %r" % (rc, got.get("board"), len(got["groups"]), len(got["rows"]), err.strip()[:80]))
    expect = {}
    for row in got["rows"]:
        if row["number"] is None:
            continue
        item = by_id.get(row["id"]) if row["id"] else by_number.get(row["number"])
        ritem_ = r_by_id.get(row["id"]) if row["id"] else r_by_number.get(row["number"])
        if ritem_:
            key = str(ritem_["number"])
        elif item is None:
            key = "not_on_board"
        elif item.get("roadmap"):
            key = str(item["roadmap"])
        else:
            key = "none"
        expect.setdefault(key, []).append((row["number"], row["id"]))
    got_groups = {g["key"]: [(r["number"], r["id"]) for r in g["rows"]] for g in got["groups"]}
    # Since Step 13 every roadmap item of the board has a block, also one that no row is in (the plan's point 43):
    # the blocks with rows are compared with what was worked out here, and the others must be the board's own.
    with_rows = {k: sorted(v) for k, v in got_groups.items() if v}
    print("groups with rows, as worked out here, equal Tally's:", {k: sorted(v) for k, v in expect.items()} == with_rows)
    empty = [k for k, v in got_groups.items() if not v]
    print("blocks with no row are the board's own roadmap items, or 'none':",
          all(k == "none" or (k.isdigit() and int(k) in r_by_number) for k in empty), "| %d of them" % len(empty))
    order = [g["key"] for g in got["groups"]]
    listed = [str(r["number"]) for r in roadmap if r["number"] > 0]
    print("order of the blocks:", order, "| all of the roadmap first, in its order:", order[:len(listed)] == listed, "| then:", order[len(listed):])
    for g in got["groups"]:
        ok_s = g["seconds"] == sum(r["seconds"] for r in g["rows"])
        ok_o = sum(m["output"] for m in g["models"].values()) == sum(m["output"] for r in g["rows"] for m in r["models"].values())
        if not (ok_s and ok_o):
            print("  a group does not add up:", g["key"])
    total_rows = sum(r["seconds"] for r in got["rows"])
    total_groups = sum(g["seconds"] for g in got["groups"]) + sum(r["seconds"] for r in got["rows"] if r["number"] is None)
    print("seconds: all rows %d | the blocks and no work item %d" % (total_rows, total_groups))
    titles_ok = all((g["title"] == " ".join(r_by_number[int(g["key"])]["title"].split())[:80] or len(r_by_number[int(g["key"])]["title"]) > 80)
                    for g in got["groups"] if g["kind"] == "roadmap" and int(g["key"]) in r_by_number)
    print("titles are the roadmap's, cleaned:", titles_ok)

    # ---- by tag
    rc, out, err = tally("report", "--by", "tag", "--json")
    got = json.loads(out)
    expect = {}
    for row in got["rows"]:
        if row["number"] is None:
            continue
        item = by_id.get(row["id"]) if row["id"] else by_number.get(row["number"])
        ritem_ = r_by_id.get(row["id"]) if row["id"] else r_by_number.get(row["number"])
        if ritem_:
            keys = [("other", "roadmap_items")]
        elif item is None:
            keys = [("other", "not_on_board")]
        elif item.get("tags"):
            keys = [("tag", t) for t in item["tags"]]
        else:
            keys = [("other", "none")]
        for k in keys:
            expect.setdefault(k, []).append((row["number"], row["id"]))
    got_groups = {(g["kind"], g["key"]): [(r["number"], r["id"]) for r in g["rows"]] for g in got["groups"]}
    # Since Step 13 every tag of the board has a block, also one that no row is in.
    with_rows = {k: sorted(v) for k, v in got_groups.items() if v}
    board_tags = {t for i in work for t in (i.get("tags") or [])}
    empty = [k for k, v in got_groups.items() if not v]
    print("--by tag --json: exit %d, %d groups | the ones with rows equal what was worked out here: %s | the %d with no row are the board's own tags, or 'none': %s" % (
        rc, len(got["groups"]), {k: sorted(v) for k, v in expect.items()} == with_rows, len(empty),
        all((kind == "tag" and key in board_tags) or (kind, key) == ("other", "none") for kind, key in empty)))
    print("every tag of the board has a block:", board_tags == {key for kind, key in got_groups if kind == "tag"})
    tag_keys = [g["key"] for g in got["groups"] if g["kind"] == "tag"]
    print("tags in the order of their names:", tag_keys == sorted(tag_keys), tag_keys)

    # ---- by model, and the texts
    rc, out, err = tally("report", "--by", "model", "--json")
    got = json.loads(out)
    print("--by model --json: exit %d, keys %s, output tokens %d (rows: %d)" % (
        rc, sorted(got.keys()), got["models"][MODEL]["output"], sum(m["output"] for r in got["rows"] for m in r["models"].values())))
    for word in ("roadmap", "tag", "model"):
        rc, out, err = tally("report", "--by", word)
        print("---- tally report --by %s (exit %d)%s" % (word, rc, " stderr: " + err.strip() if err.strip() else ""))
        print(out, end="")
    rc, plain, err = tally("report")
    print("---- the made-up rows: the one with no id is %d, the one twice is %d, the roadmap item is %d" % (idless["number"], twice["number"], ritem["number"]))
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
