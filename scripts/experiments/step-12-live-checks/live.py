#!/usr/bin/env python3
"""Step 12 of Tally's plan: the live checks of `tally report --by roadmap|tag|model`.

usage: live.py <a checkout that is joined to a team with a board> <number> <number>...

Run it from a Claude Code session, so that `brigade` answers as it does for a session's own commands.

1. One short headless session in the checkout: the model runs `tally on <the numbers>` and replies. Its turn
   gives each number a row.
2. In the checkout, the six commands: by roadmap, by tag and by model, each as text and as JSON. It prints the
   texts, and how long the three calls to `brigade` take together.
3. For each row of the numbers it asks `brigade work-item show <number> --json` and compares: the row's block
   by roadmap item is the work item's roadmap item, and its blocks by tag are the work item's tags.
4. The command by tag in a new, empty directory, from the same session: `brigade` gives the session's board
   there too, so the groups are the same.
5. One short headless session that starts in a new, empty directory, which has no team: the model runs
   `tally report --by tag`. The command's output is read from the session's transcript: the plain report and
   the one line.
6. The three commands in the checkout, with every CLAUDE variable taken out, as a member's terminal outside a
   session has it: the plain report and the one line.

It prints numbers, ids' first characters, tags, roadmap items' titles and times: never a prompt's or a reply's
text. The sessions leave their files in Tally's directory and their transcripts in Claude Code's; whoever
runs this removes them.
"""
import hashlib, json, os, subprocess, sys, tempfile, time

REPO = os.path.dirname(os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__)))))
PLUGIN = os.path.join(REPO, "plugin")
# The plugin's launcher. Run `make dev-on` first, so that it runs the binary of this checkout.
BIN = os.path.join(PLUGIN, "bin", "tally")
WORDS = ("roadmap", "tag", "model")


def no_claude(env):
    return {k: v for k, v in env.items()
            if not (k.startswith("CLAUDE") and k != "CLAUDE_CONFIG_DIR") and not k.startswith("AI_AGENT")}


def run(argv, cwd, env):
    started = time.time()
    p = subprocess.run(argv, cwd=cwd, env=env, capture_output=True, text=True, timeout=120, stdin=subprocess.DEVNULL)
    return p, time.time() - started


def brigade(args, cwd):
    p, took = run(["brigade"] + args, cwd, dict(os.environ))
    try:
        return json.loads(p.stdout), took
    except ValueError:
        return {}, took


def tool_output(claude_json):
    """What the session's one Bash call printed, read from the transcript that Tally's file names."""
    try:
        sid = json.loads(claude_json)["session_id"]
        name = hashlib.sha256(sid.encode()).hexdigest()[:32] + ".json"
        with open(os.path.join(os.path.expanduser("~"), ".local", "state", "tally", "sessions", name), encoding="utf-8") as f:
            transcript = json.load(f)["transcript_path"]
        out = []
        with open(transcript, encoding="utf-8") as f:
            for line in f:
                content = (json.loads(line).get("message") or {}).get("content")
                for block in content if isinstance(content, list) else []:
                    if block.get("type") == "tool_result":
                        c = block.get("content")
                        out.append(c if isinstance(c, str) else "".join(x.get("text", "") for x in c or []))
        return "\n".join(out) + "\n"
    except (OSError, ValueError, KeyError) as err:
        return "the command's output was not found: %s\n" % type(err).__name__


def show(title, p):
    print("--- %s: exit %d" % (title, p.returncode))
    print(p.stdout, end="")
    if p.stderr:
        print("stderr: " + p.stderr, end="")


def main():
    if len(sys.argv) < 3 or not all(a.isdigit() for a in sys.argv[2:]):
        sys.exit(__doc__)
    checkout, numbers = sys.argv[1], sys.argv[2:]
    here = dict(os.environ)

    command = "tally on " + " ".join(numbers)
    prompt = "Run the command `%s` with the Bash tool. Then reply with the single word: done" % command
    p, _ = run(["claude", "-p", prompt, "--model", "sonnet", "--output-format", "json", "--plugin-dir", PLUGIN,
                "--allowedTools", "Bash(%s)" % command], checkout, no_claude(here))
    print("the session: exit %d" % p.returncode)

    took = sum(brigade(args, checkout)[1] for args in (["work-item", "list", "--all", "--json"],
                                                        ["work-item", "list", "--closed", "--json"], ["roadmap", "--json"]))
    print("the three calls to brigade took %.2f seconds together" % took)

    docs = {}
    for word in WORDS:
        p, took = run([BIN, "report", "--by", word], checkout, here)
        show("in the checkout, by %s (%.2f seconds)" % (word, took), p)
        p, _ = run([BIN, "report", "--by", word, "--json"], checkout, here)
        try:
            docs[word] = json.loads(p.stdout)
        except ValueError:
            docs[word] = {}
        print("    --json: exit %d, %d bytes, by %r, board %r, %d groups, %d rows" % (
            p.returncode, len(p.stdout), docs[word].get("by"), docs[word].get("board"),
            len(docs[word].get("groups") or []), len(docs[word].get("rows") or [])))

    # Each row against the board, asked one work item at a time.
    roadmap, _ = brigade(["roadmap", "--json"], checkout)
    by_id = {r["id"]: r["number"] for r in (roadmap.get("result") or {}).get("roadmap", [])}
    in_roadmap, in_tags = {}, {}
    for g in docs["roadmap"].get("groups") or []:
        for row in g["rows"]:
            in_roadmap[str(row["number"])] = g["kind"] + ":" + g["key"]
    for g in docs["tag"].get("groups") or []:
        for row in g["rows"]:
            in_tags.setdefault(str(row["number"]), []).append(g["kind"] + ":" + g["key"])
    right = 0
    for n in numbers:
        doc, _ = brigade(["work-item", "show", n, "--json"], checkout)
        item = (doc.get("result") or {}).get("item") or {}
        if int(n) in by_id.values():
            want_roadmap, want_tags = "roadmap:" + n, ["other:roadmap_items"]
        else:
            under = by_id.get(item.get("roadmap"))
            want_roadmap = "roadmap:%d" % under if under else "other:none"
            want_tags = sorted("tag:" + t for t in item.get("tags") or []) or ["other:none"]
        ok = in_roadmap.get(n) == want_roadmap and sorted(in_tags.get(n, [])) == want_tags
        right += ok
        print("%s: the board says %s and %s; the report has %s and %s: %s" % (
            n, want_roadmap, want_tags, in_roadmap.get(n), sorted(in_tags.get(n, [])), "equal" if ok else "NOT EQUAL"))
    print("%d of %d rows are equal to the board" % (right, len(numbers)))

    with tempfile.TemporaryDirectory() as empty:
        p, _ = run([BIN, "report", "--by", "tag"], empty, here)
        same = p.stdout == run([BIN, "report", "--by", "tag"], checkout, here)[0].stdout
        print("--- in an empty directory, from the same session, by tag: exit %d, %s" % (
            p.returncode, "the same output as in the checkout" if same else "NOT the same output as in the checkout"))

    with tempfile.TemporaryDirectory() as empty:
        command = "tally report --by tag"
        prompt = "Run the command `%s` with the Bash tool. Then reply with the single word: done" % command
        p, _ = run(["claude", "-p", prompt, "--model", "sonnet", "--output-format", "json", "--plugin-dir", PLUGIN,
                    "--allowedTools", "Bash(%s)" % command], empty, no_claude(here))
        print("--- a session that started in a directory with no team: exit %d" % p.returncode)
        print(tool_output(p.stdout), end="")
    for word in WORDS:
        p, _ = run([BIN, "report", "--by", word], checkout, no_claude(here))
        show("in the checkout, with no CLAUDE variable, by " + word, p)


if __name__ == "__main__":
    main()
