#!/usr/bin/env python3
"""Step 17 of Tally's plan: the live checks of the subscription's limits on the usage page (work item 546).

usage: live.py <output directory outside the repository> [model]

It builds this checkout's binary and copies the plugin into the output directory. The copy's launcher runs with a
HOME of the check's own, so that nothing is added to what the member's own Tally keeps. The sessions sign in as
always, but load no user settings, so no installed plugin runs. None of the outer session's CLAUDE* variables
goes to them but CLAUDE_CONFIG_DIR: one can turn hooks modules on. Needs Claude Code, signed in to a subscription,
Go and tmux.

Two sessions at the same time, each with a HOME of its own:

  terminal  a turn with a status line that stores what Claude Code hands it; then the /usage screen
  headless  a turn of `claude -p`

Then it compares limits.json and the page with the status line's figures and with the /usage screen.

It prints if things are the same, and by how many points a screen differs. The figures are the member's: they stay
in the output directory. It removes nothing: the last line names the sessions, whose transcripts whoever runs it
removes.
"""
import concurrent.futures, datetime, glob, html, json, os, re, shutil, subprocess, sys, time

REPO = os.path.dirname(os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__)))))
OK = "Reply with the single word: ok"
TMUX = ["tmux", "-L", "tally-17"]
NAMES = {"five_hour": "Current session (5 hours)", "seven_day": "Current week (all models)"}
failed = []


def check(what, ok):
    print("   %s: %s" % (what, "yes" if ok else "NO"), flush=True)
    if not ok:
        failed.append(what)


def clean_env():
    return {k: v for k, v in os.environ.items()
            if not (k.startswith("CLAUDE") and k != "CLAUDE_CONFIG_DIR") and not k.startswith("AI_AGENT")}


def when(text):
    return datetime.datetime.fromisoformat(text.replace("Z", "+00:00"))


class Session:
    def __init__(self, out, name, model, binary):
        self.name, self.dir, self.binary = name, os.path.join(out, name), binary
        self.home, self.work, self.plugin = (os.path.join(self.dir, d) for d in ("home", "work", "plugin"))
        self.state = os.path.join(self.home, ".local", "state", "tally")
        for d in (self.state, self.work):
            os.makedirs(d, mode=0o700)
        with open(os.path.join(self.state, "dev-binary"), "w") as f:
            f.write(binary + "\n")
        # The hooks and the module run the plugin's bin/tally: here a line that sets HOME and runs the launcher.
        shutil.copytree(os.path.join(REPO, "plugin"), self.plugin)
        launcher = os.path.join(self.plugin, "bin", "tally")
        shutil.copytree(os.path.join(self.plugin, "bin"), os.path.join(self.dir, "launcher", "bin"))
        with open(launcher, "w") as f:
            f.write("#!/bin/sh\nHOME='%s' exec '%s' \"$@\"\n" % (self.home, os.path.join(self.dir, "launcher", "bin", "tally")))
        self.lines = os.path.join(self.dir, "status.jsonl")
        line = {"type": "command", "command": "tee -a '%s' > /dev/null; echo >> '%s'; echo step 17" % (self.lines, self.lines)}
        self.options = ["--model", model, "--setting-sources", "project", "--strict-mcp-config", "--plugin-dir", self.plugin,
                        "--settings", json.dumps({"statusLine": line})]

    def headless(self):
        p = subprocess.run(["claude", "-p", OK, *self.options], cwd=self.work, env=clean_env(), capture_output=True, text=True,
                           timeout=120, stdin=subprocess.DEVNULL)
        if p.returncode:
            sys.exit("Claude Code did not answer: %s" % p.stdout)

    def tmux(self, *args):
        return subprocess.run(TMUX + list(args), capture_output=True, text=True).stdout

    def pane(self):
        return self.tmux("capture-pane", "-t", "c", "-p")

    def wait(self, what, ready):
        for _ in range(120):
            if ready():
                return
            time.sleep(0.5)
        sys.exit("the terminal session: %s did not come; look with: tmux -L tally-17 attach" % what)

    def type(self, text):
        time.sleep(2)
        self.tmux("send-keys", "-t", "c", "-l", text)
        time.sleep(1)
        self.tmux("send-keys", "-t", "c", "Enter")

    def files(self):
        return [json.load(open(p)) for p in glob.glob(os.path.join(self.state, "sessions", "*.json"))]

    def terminal(self):
        self.tmux("kill-server")
        subprocess.run(TMUX + ["new-session", "-d", "-s", "c", "-x", "150", "-y", "60", "-c", self.work, "claude", *self.options],
                       env=clean_env(), check=True)
        for _ in range(60):
            time.sleep(0.5)
            if self.files():
                break
            pane = self.pane()
            if "trust" in pane:
                self.tmux("send-keys", "-t", "c", "Enter" if any(
                    row.lstrip().startswith("❯") and "Yes" in row for row in pane.splitlines()) else "Down")
        self.wait("its start", self.files)
        self.type(OK)
        self.wait("the end of the turn", lambda: self.files()[0].get("stopped_at"))
        self.wait("a limit", self.limits)
        time.sleep(3)
        self.type("/usage")
        self.wait("the /usage screen", lambda: self.pane().count("% used") > 1)
        with open(os.path.join(self.dir, "usage-screen.txt"), "w") as f:
            f.write(self.pane())
        self.tmux("send-keys", "-t", "c", "Escape")
        self.type("/exit")
        self.wait("the end", lambda: self.files()[0].get("ended_at"))
        self.tmux("kill-server")

    def limits(self):
        try:
            with open(os.path.join(self.state, "limits.json")) as f:
                return json.load(f)["limits"]
        except OSError:
            return {}

    def status(self):
        """The limits of the newest status line that has them."""
        with open(self.lines) as f:
            found = [json.loads(l).get("rate_limits") for l in f if l.strip()]
        return [r for r in found if r][-1]

    def page(self):
        """The page's rows of the limits: name, percentage, the bar's cell, when it starts again, when it was read."""
        p = subprocess.run([self.binary, "report", "--page"], env={"HOME": self.home, "PATH": "/usr/bin:/bin"}, capture_output=True,
                           text=True, timeout=60, stdin=subprocess.DEVNULL)
        with open(p.stdout.strip()) as f:
            found = re.search(r'<table id="limits">.*?</table>', f.read(), re.S)
        rows = re.findall(r"<tr>(.*?)</tr>", found.group(0) if found else "", re.S)
        return [[html.unescape(re.sub(r"<[^>]*>", "", c)).strip() for c in re.findall(r"<t[hd][^>]*>(.*?)</t[hd]>", r, re.S)] for r in rows]

    def compare(self):
        limits = self.limits()
        check("limits.json has the two limits", sorted(limits) == sorted(NAMES))
        check("limits.json is private", os.stat(os.path.join(self.state, "limits.json")).st_mode & 0o777 == 0o600)
        rows = {r[0]: r for r in self.page()}
        for kind, l in limits.items():
            local = when(l["resets_at"]).astimezone().strftime("%Y-%m-%d %H:%M")
            row = rows.get(NAMES[kind], [""] * 5)
            check("%s: the page shows it" % kind, row[1] == "%g%%" % l["percent_used"] and row[3].startswith(local) and row[4])


def main():
    if len(sys.argv) < 2:
        sys.exit(__doc__)
    out = os.path.abspath(sys.argv[1])
    if out.startswith(REPO + os.sep) or os.path.exists(out):
        sys.exit("the output directory is outside the repository, and is not there yet")
    os.makedirs(out)
    binary, model = os.path.join(out, "tally"), sys.argv[2] if len(sys.argv) > 2 else "haiku"
    subprocess.run(["go", "build", "-o", binary, "./cmd/tally"], cwd=REPO, check=True)
    terminal, headless = (Session(out, name, model, binary) for name in ("terminal", "headless"))
    with concurrent.futures.ThreadPoolExecutor() as pool:
        for part in [pool.submit(terminal.terminal), pool.submit(headless.headless)]:
            part.result()

    print("== headless")
    headless.compare()
    print("== terminal")
    terminal.compare()
    with open(os.path.join(terminal.dir, "usage-screen.txt")) as f:
        screen = f.read()
    for kind, l in terminal.limits().items():
        line = terminal.status()[kind]
        check("%s: the percentage and the reset time are the status line's" % kind,
              abs(line["used_percentage"] - l["percent_used"]) < 0.1 and abs(line["resets_at"] - when(l["resets_at"]).timestamp()) < 1)
        part = screen[screen.index({"five_hour": "Current session", "seven_day": "Current week (all models)"}[kind]):]
        points = int(re.search(r"(\d+)% used", part).group(1)) - l["percent_used"]
        check("%s: the /usage screen shows it, at most two points off (%g)" % (kind, points), abs(points) <= 2)
        at = when(l["resets_at"]).astimezone()
        clock = at.strftime("%-I:%M%p").lower().replace(":00", "")
        check("%s: the /usage screen has its reset time" % kind, clock in part[part.index("Resets"):].splitlines()[0])
    print("sessions:", [f["session_id"] for s in (terminal, headless) for f in s.files()])
    if failed:
        sys.exit("NOT as the step says: " + "; ".join(failed))
    print("all as the step says")


if __name__ == "__main__":
    main()
