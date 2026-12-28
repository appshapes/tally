#!/usr/bin/env python3
"""E6: where a plugin inside a Claude Code session can read the member's subscription limits (work item 546).

usage: run.py <output directory outside the repository> [model]

It writes a probe plugin into the output directory, and runs three things at the same time:

  member    a terminal session with a status line of the member's (--settings); a turn, then the /usage screen
  plugin    a terminal session with no status line but the one in the plugin's settings.json; a turn
  headless  `claude -p` with stream-json; a turn; and after it `claude -p /usage`

The probe has command hooks on seven events, each of which stores its input and the names of its variables, and a
hooks module that asks `$.session.usage()` at four events. The sessions sign in as always and load no user
settings. It reads no sign-in file. Needs Claude Code, signed in to a subscription, and tmux.

It prints names of members, and whether the figures are the same. The figures themselves are the member's: they
stay in the output directory. It removes nothing: the last line names the sessions.
"""
import concurrent.futures, datetime, glob, json, os, re, subprocess, sys, time

OK = "Reply with the single word: ok"
TMUX = ["tmux", "-L", "tally-e6"]
EVENTS = ["SessionStart", "UserPromptSubmit", "PreToolUse", "SubagentStop", "Notification", "Stop", "SessionEnd"]
LIMIT = re.compile(r"rate.?limit|five.?hour|seven.?day|resets.?at|percent|utiliz", re.I)
MODULE = """
const OUT = %s
const put = async ($, event, more) => {
  const { rateLimits } = await $.session.usage()
  await $.process.run(["/usr/bin/tee", "-a", OUT], { stdin: JSON.stringify({ event, rateLimits, ...more }) + "\\n" })
}
export const register = on => {
  on("session.start", async ($, e, next) => { const r = await next(e); await put($, "session.start"); return r })
  on("session.measure", async ($, e, next) => { await put($, "session.measure", { changed: e.changed, ofTheEvent: e.rateLimits }); return next(e) })
  on("classic.Stop", async ($, e, next) => { await put($, "classic.Stop"); return next(e) })
  on("session.end", async ($, e, next) => { await put($, "session.end"); return next(e) })
}
"""


def clean_env():
    return {k: v for k, v in os.environ.items()
            if not (k.startswith("CLAUDE") and k != "CLAUDE_CONFIG_DIR") and not k.startswith("AI_AGENT")}


def members(value, path=""):
    """The names of the members that say something of a limit, with their path."""
    if isinstance(value, dict):
        for k, v in value.items():
            here = path + "." + k if path else k
            if LIMIT.search(k):
                yield here
            yield from members(v, here)
    elif isinstance(value, list):
        for v in value:
            yield from members(v, path + "[]")


def lines(path):
    try:
        with open(path) as f:
            return [json.loads(l) for l in f if l.strip()]
    except OSError:
        return []


class Session:
    def __init__(self, out, name, model):
        self.dir, self.name = os.path.join(out, name), name
        self.work, plugin = os.path.join(self.dir, "work"), os.path.join(self.dir, "plugin")
        for d in (self.work, os.path.join(plugin, "hooks"), os.path.join(plugin, ".claude-plugin")):
            os.makedirs(d)
        self.write("plugin/.claude-plugin/plugin.json", {"name": "e6-probe", "version": "0.0.1", "description": "E6"})
        store = "tee -a '%s'; env | cut -d= -f1 | sort -u >> '%s'" % (self.at("hooks.jsonl"), self.at("names.txt"))
        # A hook's stdout goes to the harness: nothing of the probe is printed there.
        hook = [{"hooks": [{"type": "command", "command": "{ %s; echo >> '%s'; } > /dev/null" % (store, self.at("hooks.jsonl"))}]}]
        self.write("plugin/hooks/hooks.json", {"hooks": {e: hook for e in EVENTS}, "modules": ["./register.js"]})
        with open(self.at("plugin/hooks/register.js"), "w") as f:
            f.write(MODULE % json.dumps(self.at("module.jsonl")))
        self.write("plugin/settings.json", {"statusLine": self.line("plugin-status.jsonl")})
        self.options = ["--model", model, "--setting-sources", "project", "--strict-mcp-config", "--plugin-dir", plugin]
        if name == "member":
            self.options += ["--settings", json.dumps({"statusLine": self.line("member-status.jsonl")})]

    def at(self, name):
        return os.path.join(self.dir, name)

    def write(self, name, value):
        with open(self.at(name), "w") as f:
            json.dump(value, f)

    def line(self, name):
        return {"type": "command", "command": "tee -a '%s' > /dev/null; echo >> '%s'; echo e6" % (self.at(name), self.at(name))}

    def tmux(self, *args):
        return subprocess.run(TMUX + list(args), capture_output=True, text=True).stdout

    def pane(self):
        return self.tmux("capture-pane", "-t", self.name, "-p")

    def wait(self, what, ready, seconds=90):
        end = time.time() + seconds
        while time.time() < end:
            if ready():
                return
            time.sleep(0.5)
        sys.exit("%s: %s did not come; look with: tmux -L tally-e6 attach -t %s" % (self.name, what, self.name))

    def type(self, text):
        time.sleep(2)
        self.tmux("send-keys", "-t", self.name, "-l", text)
        time.sleep(1)
        self.tmux("send-keys", "-t", self.name, "Enter")

    def seen(self, event):
        return any(h.get("hook_event_name") == event for h in lines(self.at("hooks.jsonl")))

    def terminal(self):
        subprocess.run(TMUX + ["new-session", "-d", "-s", self.name, "-x", "150", "-y", "60", "-c", self.work, "claude", *self.options],
                       env=clean_env(), check=True)
        for _ in range(60):
            time.sleep(0.5)
            if self.seen("SessionStart"):
                break
            pane = self.pane()
            if "trust" in pane:
                self.tmux("send-keys", "-t", self.name, "Enter" if any(
                    row.lstrip().startswith("❯") and "Yes" in row for row in pane.splitlines()) else "Down")
        self.wait("its start", lambda: self.seen("SessionStart"))
        self.type(OK)
        self.wait("the end of the turn", lambda: self.seen("Stop"))
        time.sleep(3)
        if self.name == "member":
            self.type("/usage")
            self.wait("the /usage screen", lambda: "% used" in self.pane(), 30)
            with open(self.at("usage-screen.txt"), "w") as f:
                f.write(self.pane())
            self.tmux("send-keys", "-t", self.name, "Escape")
        self.type("/exit")
        self.wait("the end", lambda: self.seen("SessionEnd"))

    def headless(self):
        for name, prompt, form in (("stream.jsonl", OK, ["--output-format", "stream-json", "--verbose"]), ("usage.txt", "/usage", [])):
            p = subprocess.run(["claude", "-p", prompt, *form, *self.options], cwd=self.work, env=clean_env(),
                               capture_output=True, text=True, timeout=120, stdin=subprocess.DEVNULL)
            with open(self.at(name), "w") as f:
                f.write(p.stdout)


def main():
    if len(sys.argv) < 2:
        sys.exit(__doc__)
    out = os.path.abspath(sys.argv[1])
    os.makedirs(out)
    subprocess.run(TMUX + ["kill-server"], capture_output=True)
    sessions = [Session(out, n, sys.argv[2] if len(sys.argv) > 2 else "haiku") for n in ("member", "plugin", "headless")]
    with concurrent.futures.ThreadPoolExecutor() as pool:
        for done in [pool.submit(s.headless if s.name == "headless" else s.terminal) for s in sessions]:
            done.result()
    subprocess.run(TMUX + ["kill-server"], capture_output=True)

    ids = set()
    for s in sessions:
        print("==", s.name)
        hooks = lines(s.at("hooks.jsonl"))
        ids |= {h["session_id"] for h in hooks}
        for event in EVENTS:
            of = [h for h in hooks if h["hook_event_name"] == event]
            print("   hook %-17s %s" % (event, "limits: %s" % sorted({m for h in of for m in members(h)}) if of else "did not run"))
        try:
            with open(s.at("names.txt")) as f:
                print("   variables of a hook that name a limit:", sorted({n.strip() for n in f if LIMIT.search(n)}))
        except OSError:
            pass
        for f in ("member-status.jsonl", "plugin-status.jsonl"):
            of = lines(s.at(f))
            print("   %-20s ran %d times; limits: %s" % (f, len(of), sorted({m for h in of for m in members(h) if "rate" in m})))
        for m in lines(s.at("module.jsonl")):
            print("   module %-16s windows %s %s" % (m["event"], [sorted(w) + [w["kind"]] for w in m["rateLimits"]], m.get("changed", "")))
        for r in lines(s.at("stream.jsonl")):
            if set(members(r)):
                print("   stream record %s: %s" % (r.get("type"), sorted(set(members(r)))))
        status = [h["rate_limits"] for h in lines(s.at("member-status.jsonl")) if h.get("rate_limits")]
        module = [m["rateLimits"] for m in lines(s.at("module.jsonl")) if m["rateLimits"]]
        if status and module:
            def same(w):
                other = status[-1][w["kind"]]
                at = datetime.datetime.fromisoformat(w["resetsAt"].replace("Z", "+00:00")).timestamp()
                return abs(w["percentUsed"] - other["used_percentage"]) < 0.1 and abs(at - other["resets_at"]) < 1
            print("   the module's newest percentages and reset times are the status line's:", {w["kind"]: same(w) for w in module[-1]})
        events = [m for m in lines(s.at("module.jsonl")) if "ofTheEvent" in m]
        if events:
            print("   the event has the limits of $.session.usage():", all(m["ofTheEvent"] == m["rateLimits"] for m in events))
    config = os.environ.get("CLAUDE_CONFIG_DIR") or os.path.join(os.path.expanduser("~"), ".claude")
    for sid in sorted(ids):
        for path in glob.glob(os.path.join(config, "projects", "*", sid + ".jsonl")):
            found = {m for r in lines(path) for m in members(r)}
            print("transcript %s: %s" % (sid[:8], sorted(found) or "no limit"))
    print("the figures: %s" % out)
    print("sessions:", sorted(ids))


if __name__ == "__main__":
    main()
