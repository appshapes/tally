#!/usr/bin/env python3
"""Step 16 of Tally's plan: the live checks of the usage page (work item 545).

usage: live.py <output directory outside the repository> [model]

It builds this checkout's binary and copies the plugin into the output directory. The copy's hooks run with a
HOME of the check's own, so that nothing is added to the counts of the member who runs it, and their own Tally
goes on as it is. The sessions sign in as always, but load no user settings, so no installed plugin runs.
Needs Claude Code, signed in, Go and tmux.

  1  headless: a session of one turn; `tally on 346`; the same session resumed for a second turn
  2  in a terminal: a turn, `/clear`, a turn, `/exit`

Then it compares, with a count of its own from the transcripts: the cost of each session's file, the hour sums
and what `tally report --page` wrote. And what experiment E4 did not measure of the cost: over a resume it is not
lower than before, and after `/clear` it starts at nothing.

It prints counts, costs and the first characters of ids: never a prompt's or a reply's text. It removes nothing:
the last line names the sessions, whose transcripts whoever runs it removes.
"""
import collections, concurrent.futures, datetime, glob, hashlib, html, json, os, re, shutil, subprocess, sys, time

REPO = os.path.dirname(os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__)))))
OK = "Reply with the single word: ok"
KINDS = {"input": "input_tokens", "output": "output_tokens", "cache_read": "cache_read_input_tokens",
         "cache_write": "cache_creation_input_tokens"}
TMUX = ["tmux", "-L", "tally-16"]
failed = []


def check(what, ok):
    print("   %s: %s" % (what, "yes" if ok else "NO"), flush=True)
    if not ok:
        failed.append(what)


def clean_env(**more):
    env = {k: v for k, v in os.environ.items()
           if not (k.startswith("CLAUDE") and k != "CLAUDE_CONFIG_DIR") and not k.startswith("AI_AGENT")}
    env.update(more)
    return env


def records(sid):
    config = os.environ.get("CLAUDE_CONFIG_DIR") or os.path.join(os.path.expanduser("~"), ".claude")
    for path in glob.glob(os.path.join(config, "projects", "*", sid + ".jsonl")):
        for line in open(path, "rb"):
            try:
                yield json.loads(line)
            except ValueError:
                pass


def costs(sid):
    """The costs of the session's own records, in the order of the transcript."""
    return [r.get("totalCostUSD") for r in records(sid) if r.get("type") == "cost-state" and r.get("sessionId") == sid]


def by_hand(sid):
    """The tokens of the transcript's calls, each message one time, by UTC hour."""
    hours, seen = collections.defaultdict(lambda: dict.fromkeys(KINDS, 0)), set()
    for r in records(sid):
        m = r.get("message") or {}
        if r.get("type") != "assistant" or m.get("model") == "<synthetic>" or not m.get("usage") or m["id"] in seen:
            continue
        seen.add(m["id"])
        at = datetime.datetime.fromisoformat(r["timestamp"].replace("Z", "+00:00")).astimezone(datetime.timezone.utc)
        for kind, member in KINDS.items():
            hours[at.strftime("%Y-%m-%dT%H")][kind] += m["usage"].get(member) or 0
    return dict(hours)


class Check:
    def __init__(self, out, model):
        self.out, self.model = out, model
        self.home, self.work, self.plugin = (os.path.join(out, d) for d in ("home", "work", "plugin"))
        self.terminal_work = os.path.join(out, "terminal")
        self.bin = os.path.join(out, "tally")
        state = os.path.join(self.home, ".local", "state", "tally")
        for d in (state, self.work, self.terminal_work):
            os.makedirs(d, mode=0o700)
        subprocess.run(["go", "build", "-o", self.bin, "./cmd/tally"], cwd=REPO, check=True)
        with open(os.path.join(state, "dev-binary"), "w") as f:
            f.write(self.bin + "\n")
        shutil.copytree(os.path.join(REPO, "plugin"), self.plugin)
        path = os.path.join(self.plugin, "hooks", "hooks.json")
        with open(path) as f:
            hooks = json.load(f)
        for entries in hooks["hooks"].values():
            for hook in entries[0]["hooks"]:
                hook["command"], hook["args"] = "/usr/bin/env", ["HOME=" + self.home, hook["command"], *hook["args"]]
        with open(path, "w") as f:
            json.dump(hooks, f)
        self.options = ["--model", model, "--setting-sources", "project", "--strict-mcp-config", "--plugin-dir", self.plugin]

    def tally(self, *args, sid=""):
        """Runs the built command with the check's own HOME, and with no `brigade` on the PATH."""
        p = subprocess.run([self.bin, *args], env={"HOME": self.home, "PATH": "/usr/bin:/bin", "CLAUDE_CODE_SESSION_ID": sid},
                           capture_output=True, text=True, timeout=60, stdin=subprocess.DEVNULL)
        check("tally %s exits 0 with nothing on stderr" % " ".join(args), p.returncode == 0 and not p.stderr)
        return p.stdout

    def file(self, sid):
        name = hashlib.sha256(sid.encode()).hexdigest()[:32] + ".json"
        try:
            with open(os.path.join(self.home, ".local", "state", "tally", "sessions", name)) as f:
                return json.load(f)
        except OSError:
            return {}

    def headless(self, *more):
        p = subprocess.run(["claude", "-p", OK, "--output-format", "json", *self.options, *more], cwd=self.work, env=clean_env(),
                           capture_output=True, text=True, timeout=300, stdin=subprocess.DEVNULL)
        answer = json.loads(p.stdout)
        if answer.get("is_error"):
            sys.exit("Claude Code did not answer: %s" % answer.get("result"))
        return answer["session_id"]

    def terminal(self):
        """A turn, /clear, a turn, /exit. Gives the ids of the two sessions."""
        def tmux(*args):
            return subprocess.run(TMUX + list(args), capture_output=True, text=True).stdout

        def files():
            found = glob.glob(os.path.join(self.home, ".local", "state", "tally", "sessions", "*.json"))
            return [json.load(open(p)) for p in sorted(found, key=os.path.getmtime)]

        def wait(what, ready):
            for _ in range(240):
                if ready():
                    return
                time.sleep(0.5)
            sys.exit("the terminal session: %s did not come; look with: tmux -L tally-16 attach" % what)

        def line(text):
            time.sleep(2)
            tmux("send-keys", "-t", "c", "-l", text)
            time.sleep(0.5)
            tmux("send-keys", "-t", "c", "Enter")

        def turn(sid):
            line(OK)
            wait("the end of a turn", lambda: self.file(sid).get("stopped_at") and by_hand(sid))

        def new():
            # The headless session runs at the same time, in another directory: the transcript's path tells them apart.
            return [f["session_id"] for f in files() if "-terminal/" in f.get("transcript_path", "")]

        tmux("kill-server")
        env = clean_env()
        subprocess.run(TMUX + ["new-session", "-d", "-s", "c", "-x", "150", "-y", "50", "-c", self.terminal_work, "claude", *self.options],
                       env=env, check=True)
        for _ in range(40):
            time.sleep(0.5)
            if new():
                break
            pane = tmux("capture-pane", "-t", "c", "-p")
            if "trust" in pane:
                # Enter only with the mark in front of the yes: a key that came too early is lost.
                tmux("send-keys", "-t", "c", "Enter" if any(
                    row.lstrip().startswith("❯") and "Yes" in row for row in pane.splitlines()) else "Down")
        wait("its start", new)
        first = new()[0]
        turn(first)
        line("/clear")
        wait("the session after /clear", lambda: len(new()) == 2)
        second = next(s for s in new() if s != first)
        turn(second)
        line("/exit")
        wait("the end", lambda: self.file(second).get("ended_at"))
        time.sleep(2)
        tmux("kill-server")
        return first, second


def cells(row):
    return [html.unescape(re.sub(r"<[^>]*>", "", c)).strip() for c in re.findall(r"<t[hd][^>]*>(.*?)</t[hd]>", row, re.S)]


def main():
    if len(sys.argv) < 2:
        sys.exit(__doc__)
    out = os.path.abspath(sys.argv[1])
    if out.startswith(REPO + os.sep) or os.path.exists(out):
        sys.exit("the output directory is outside the repository, and is not there yet")
    c = Check(out, sys.argv[2] if len(sys.argv) > 2 else "haiku")

    def resumed():
        sid = c.headless()
        c.tally("on", "346", sid=sid)
        c.headless("--resume", sid)
        return sid

    # The two parts share no session, so they run at the same time.
    with concurrent.futures.ThreadPoolExecutor() as pool:
        part1, part2 = pool.submit(resumed), pool.submit(c.terminal)
        one, (cleared, after) = part1.result(), part2.result()

    print("== 1 headless")
    print("   costs of the records:", costs(one))
    check("the resumed session's newest cost is not lower than the one before", len(costs(one)) > 1 and costs(one)[-1] >= costs(one)[0] > 0)

    print("== 2 in a terminal, over /clear")
    print("   costs before /clear %s, after it %s" % (costs(cleared), costs(after)))
    check("both sessions have a cost", bool(costs(cleared) and costs(after)))
    # One short turn costs about the same in both. A cost that went over the clear would be about double.
    check("the cost after /clear starts at nothing", costs(after)[-1] < 1.5 * costs(cleared)[-1])

    sessions = [one, cleared, after]
    if "hours" not in c.file(one):
        sys.exit("this build keeps no hours: the rest is not checked. sessions: %s" % sessions)
    print("== 3 the page")
    path = c.tally("report", "--page").strip()
    report = json.loads(c.tally("report", "--json"))
    with open(path) as f:
        page = f.read()
    hand = collections.defaultdict(lambda: dict.fromkeys(KINDS, 0))
    for sid in sessions:
        file = c.file(sid)
        check("%s: the hours of the file are the transcript's" % sid[:8], file.get("hours") == by_hand(sid))
        check("%s: the cost of the file is the newest record's" % sid[:8], (file.get("claude_code") or {}).get("cost_usd") == costs(sid)[-1])
        for hour, sums in by_hand(sid).items():
            for kind, n in sums.items():
                hand[hour][kind] += n
    totals = collections.Counter()
    for row in report["rows"]:
        for counts in row["models"].values():
            for kind, n in counts.items():
                totals["cache_write" if kind.startswith("cache_write") else kind] += n
    want = ["{:,}".format(totals[k]) for k in ("calls", *KINDS)]
    rows = [cells(r) for r in re.findall(r"<tr[^>]*>(.*?)</tr>", page, re.S)]
    print("   totals of the report:", want)
    check("the page has the totals of tally report --json", any(row[-len(want):] == want or row[1:1 + len(want)] == want for row in rows))
    for hour, sums in sorted(hand.items()):
        local = datetime.datetime.strptime(hour, "%Y-%m-%dT%H").replace(tzinfo=datetime.timezone.utc).astimezone()
        want = ["{:,}".format(sums[k]) for k in KINDS]
        print("   the hour %s:" % local.strftime("%Y-%m-%d %H:%M"), want)
        check("the page has that hour", any(local.strftime("%H:%M") in row[0] and row[-4:] == want for row in rows if row))
    cost = "$%.2f" % sum(costs(s)[-1] for s in sessions)
    check("the page has the cost %s of 3 sessions" % cost, cost in page and "3 sessions" in page)
    print("the page:", path)
    print("sessions:", sessions)
    if failed:
        sys.exit("NOT as the step says: " + "; ".join(failed))
    print("all as the step says")


if __name__ == "__main__":
    main()
