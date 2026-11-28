#!/usr/bin/env python3
"""Step 13 of Tally's plan: the live checks of the board's counts in `tally report --by roadmap|tag`.

usage: live.py <a checkout that is joined to a team with a board> <tag> <tag>

Run it from a Claude Code session, so that `brigade` answers as it does for a session's own commands. It
starts no session and it counts nothing: the board's counts need no row of this machine.

1. It builds the command from this checkout into a new directory, which it removes at its end.
2. In the checkout given: `tally report --by roadmap --json`. For every roadmap item it compares the group's
   "work_items" with the `total` that `brigade roadmap --json` gives for it, and prints the first three and
   how many of all are the same.
3. `tally report --by tag --json`. For each of the two tags it compares the group's counts with the number of
   items of `brigade work-item list --tag <tag> --all --json` (open) and of the same with `--closed`, and the
   number created in the last 30 days with the `created_at` of those items, worked out here a second time.
4. The two reports as text: it prints the first two lines and one block's lines.

It prints numbers, tags and roadmap items' numbers: never a title of a work item.
"""
import atexit, json, os, shutil, subprocess, sys, tempfile
from datetime import datetime, timedelta, timezone

REPO = os.path.dirname(os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__)))))


def out(argv, cwd):
    return subprocess.run(argv, cwd=cwd, capture_output=True, text=True, timeout=120, stdin=subprocess.DEVNULL)


def main():
    if len(sys.argv) != 4:
        sys.exit(__doc__)
    checkout, tags = sys.argv[1], sys.argv[2:]
    build = tempfile.mkdtemp(prefix="tally-step-13-")
    atexit.register(shutil.rmtree, build, True)
    tally = os.path.join(build, "tally")
    p = out(["go", "build", "-o", tally, "./cmd/tally"], REPO)
    if p.returncode != 0:
        sys.exit("the build failed: " + p.stderr)
    failed = 0

    # 2. By roadmap item, against `brigade roadmap --json`.
    p = out([tally, "report", "--by", "roadmap", "--json"], checkout)
    report = json.loads(p.stdout)
    if not report.get("board"):
        sys.exit("no board: " + p.stderr.strip())
    roadmap = json.loads(out(["brigade", "roadmap", "--json"], checkout).stdout)["result"]["roadmap"]
    groups = {g["key"]: g for g in report["groups"] if g["kind"] == "roadmap"}
    same = 0
    for i, item in enumerate(roadmap):
        g = groups.get(str(item["number"]))
        counted = g["on_board"]["work_items"] if g else None
        same += counted == item["total"]
        if i < 3:
            print(f"roadmap {item['number']}: Tally's work items {counted}, brigade's total {item['total']}:",
                  "the same" if counted == item["total"] else "NOT the same")
    print(f"of the {len(roadmap)} roadmap items, {same} have the same number in both")
    failed += same != len(roadmap)
    order = [g["key"] for g in report["groups"] if g["kind"] == "roadmap"][:len(roadmap)]
    print("the blocks are in the roadmap's order:", order == [str(item["number"]) for item in roadmap])
    failed += order != [str(item["number"]) for item in roadmap]

    # 3. By tag, against the listings by tag.
    p = out([tally, "report", "--by", "tag", "--json"], checkout)
    by_tag = {g["key"]: g for g in json.loads(p.stdout)["groups"] if g["kind"] == "tag"}
    for tag in tags:
        open_items = json.loads(out(["brigade", "work-item", "list", "--tag", tag, "--all", "--json"], checkout).stdout)["result"]["items"]
        closed_items = json.loads(out(["brigade", "work-item", "list", "--tag", tag, "--closed", "--json"], checkout).stdout)["result"]["items"]
        open_, closed = len(open_items), len(closed_items)
        since = datetime.now(timezone.utc) - timedelta(days=30)
        created = sum(1 for item in open_items + closed_items
                      if datetime.fromisoformat(item["created_at"].replace("Z", "+00:00")) >= since)
        c = by_tag[tag]["on_board"]
        ok = (c["work_items"], c["open"], c["closed"], c["created_last_30_days"]) == (open_ + closed, open_, closed, created)
        print(f"tag {tag}: Tally's {c['work_items']} work items, {c['open']} open, {c['closed']} closed, "
              f"{c['created_last_30_days']} created in the last 30 days; brigade's listings: {open_} open, {closed} closed, "
              f"{created} created in the last 30 days:", "the same" if ok else "NOT the same")
        failed += not ok

    # 4. The texts.
    for word in ("roadmap", "tag"):
        lines = out([tally, "report", "--by", word], checkout).stdout.splitlines()
        print(f"--- report --by {word}: {len(lines)} lines; the first two, and the lines of counts of the first block:")
        print("\n".join(lines[:2]))
        print("\n".join(line for line in lines[2:4] if line.startswith("  on the board")))
    sys.exit(1 if failed else 0)


if __name__ == "__main__":
    main()
