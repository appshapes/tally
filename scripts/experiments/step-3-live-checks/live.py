#!/usr/bin/env python3
"""Step 3 of Tally's plan: the live checks, in headless sessions.

usage: live.py <output directory outside the repository> [model] [letters of the cases]

Each session runs in an empty working directory, with the outer session's CLAUDE variables stripped, with
Tally's plugin and E1's logging plugin. It writes field names, ids, counts and times: never a prompt's or a
reply's text.
"""
import glob, hashlib, json, os, subprocess, sys, time

REPO = os.path.dirname(os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__)))))
TALLY = os.path.join(REPO, "plugin")
E1 = os.path.join(REPO, "scripts", "experiments", "E1-what-a-hook-sees", "plugin")
BIN = os.path.join(TALLY, "bin", "tally")
STATE = os.path.join(os.path.expanduser("~"), ".local", "state", "tally", "sessions")
OK = "Reply with the single word: ok"


def clean_env(extra):
    env = {k: v for k, v in os.environ.items()
           if not (k.startswith("CLAUDE") and k != "CLAUDE_CONFIG_DIR") and not k.startswith("AI_AGENT")}
    env.update(extra)
    return env


def key(sid):
    return hashlib.sha256(sid.encode()).hexdigest()[:32]


def session_file(sid):
    try:
        with open(os.path.join(STATE, key(sid) + ".json"), encoding="utf-8") as f:
            return json.load(f)
    except (OSError, ValueError):
        return None


def by_hand(transcript):
    """A count made apart from Tally: each message id one time, by model."""
    files = [transcript] + sorted(glob.glob(os.path.join(transcript[:-len(".jsonl")], "subagents", "agent-*.jsonl")))
    out, cost = {}, None
    for path in files:
        seen = set()
        try:
            lines = open(path, "rb").read().split(b"\n")
        except OSError:
            continue
        for line in lines:
            try:
                rec = json.loads(line)
            except ValueError:
                continue
            if not isinstance(rec, dict):
                continue
            if rec.get("type") == "cost-state":
                cost = rec
            msg = rec.get("message") if isinstance(rec.get("message"), dict) else {}
            u = msg.get("usage")
            if rec.get("type") != "assistant" or not u or not msg.get("id") or msg.get("model") == "<synthetic>":
                continue
            if msg["id"] in seen:
                continue
            seen.add(msg["id"])
            m = out.setdefault(msg.get("model") or "", {"calls": 0, "input": 0, "output": 0, "cache_read": 0, "cache_write": 0})
            m["calls"] += 1
            m["input"] += u.get("input_tokens") or 0
            m["output"] += u.get("output_tokens") or 0
            m["cache_read"] += u.get("cache_read_input_tokens") or 0
            m["cache_write"] += u.get("cache_creation_input_tokens") or 0
    usage = None
    if cost:
        usage = {m: {"output": v.get("outputTokens"), "cache_read": v.get("cacheReadInputTokens"),
                     "cache_write": (v.get("cacheCreationEphemeral5mInputTokens") or 0) + (v.get("cacheCreationEphemeral1hInputTokens") or 0),
                     "input": v.get("inputTokens")}
                 for m, v in (cost.get("modelUsage") or {}).items()}
    return {"files": len(files), "models": out, "cost_state_model_usage": usage}


def tally_sums(sid):
    """Tally's counts for a session, added over its work items, by model."""
    s = session_file(sid)
    if not s:
        return None
    models, seconds, per_item = {}, 0, {}
    for item, total in (s.get("sums") or {}).items():
        seconds += total.get("seconds", 0)
        per_item[item or "(no work item)"] = {"seconds": total.get("seconds", 0),
                                             "calls": sum(c.get("calls", 0) for c in total.get("models", {}).values()),
                                             "output": sum(c.get("output", 0) for c in total.get("models", {}).values())}
        for model, c in (total.get("models") or {}).items():
            m = models.setdefault(model, {"calls": 0, "input": 0, "output": 0, "cache_read": 0, "cache_write": 0})
            m["calls"] += c.get("calls", 0)
            m["input"] += c.get("input", 0)
            m["output"] += c.get("output", 0)
            m["cache_read"] += c.get("cache_read", 0)
            m["cache_write"] += c.get("cache_write_5m", 0) + c.get("cache_write_1h", 0) + c.get("cache_write_unsplit", 0)
    return {"seconds": seconds, "models": models, "by_work_item": per_item, "on": [w["number"] for w in s.get("on", [])],
            "turn_open": s.get("turn") is not None, "transcript": s.get("transcript_path")}


class Runs:
    def __init__(self, out, model):
        self.out, self.model, self.log = out, model, os.path.join(out, "hooks.jsonl")
        self.work = os.path.join(out, "work")
        os.makedirs(self.work, exist_ok=True)
        self.results, self.sessions = [], set()

    def claude(self, case, prompt, *args, plugins=(TALLY, E1), timeout=420):
        with open(self.log, "a", encoding="utf-8") as f:
            f.write(json.dumps({"marker": case, "t": time.time()}) + "\n")
        argv = ["claude", "-p", prompt, "--model", self.model, "--output-format", "json"]
        for p in plugins:
            argv += ["--plugin-dir", p]
        argv += list(args)
        started = time.time()
        try:
            p = subprocess.run(argv, cwd=self.work, env=clean_env({"TALLY_E1_LOG": self.log}), capture_output=True,
                               text=True, timeout=timeout, stdin=subprocess.DEVNULL)
            code, stdout = p.returncode, p.stdout
        except subprocess.TimeoutExpired:
            code, stdout = "timeout", ""
        entry = {"case": case, "exit": code, "wall_s": round(time.time() - started, 1), "started": round(started, 1)}
        try:
            doc = json.loads(stdout)
            entry["session_id"] = doc.get("session_id")
            entry["duration_ms"] = doc.get("duration_ms")
            entry["num_turns"] = doc.get("num_turns")
        except ValueError:
            entry["session_id"] = None
        if entry["session_id"]:
            self.sessions.add(entry["session_id"])
            entry["tally"] = tally_sums(entry["session_id"])
        self.results.append(entry)
        print(case, entry["exit"], entry["wall_s"], flush=True)
        self.save()
        return entry

    def note(self, case, **facts):
        self.results.append({"case": case, **facts})
        self.save()

    def save(self):
        with open(os.path.join(self.out, "results.json"), "w", encoding="utf-8") as f:
            json.dump({"model": self.model, "sessions": sorted(self.sessions), "results": self.results}, f, indent=1)


def listing():
    root = os.path.join(os.path.expanduser("~"), ".local", "state", "tally")
    out = []
    for d, _, names in os.walk(root):
        for n in sorted(names):
            st = os.stat(os.path.join(d, n))
            out.append([n, st.st_size, st.st_mtime_ns])
    return sorted(out)


def main():
    out = os.path.abspath(sys.argv[1])
    model = sys.argv[2] if len(sys.argv) > 2 else "sonnet"
    only = sys.argv[3] if len(sys.argv) > 3 else "ABCDEG"
    os.makedirs(out, exist_ok=True)
    r = Runs(out, model)

    if "A" in only:  # two turns a few minutes apart
        a = r.claude("A turn 1", OK)
        if a.get("session_id"):
            time.sleep(150)
            r.claude("A turn 2, 150 s later", OK, "--resume", a["session_id"])
    if "B" in only:  # a subagent's calls, against a count by hand
        b = r.claude("B subagent",
                     "Start exactly one subagent with the Agent tool and ask it to reply with the single word ok. "
                     "When it has answered, reply with the single word: done", "--allowedTools", "Agent", "Task")
        if b.get("tally"):
            r.note("B by hand", **by_hand(b["tally"]["transcript"]))
    if "C" in only:  # on 346 349, a turn, off 346, a turn
        c = r.claude("C on 346 349", "Run the command `tally on 346 349` with the Bash tool. Then reply with the single word: done",
                     "--allowedTools", "Bash(tally on 346 349)")
        sid = c.get("session_id")
        if sid:
            r.claude("C a turn with both on", OK, "--resume", sid)
            r.claude("C off 346", "Run the command `tally off 346` with the Bash tool. Then reply with the single word: done",
                     "--resume", sid, "--allowedTools", "Bash(tally off 346)")
            r.claude("C a turn with 349 alone", OK, "--resume", sid)
    if "D" in only:  # a session of some size, against the cost-state record
        cmds = ["echo %d" % i for i in range(1, 23)]
        d = r.claude("D twenty-two commands and a subagent",
                     "Run these 22 commands with the Bash tool, one command in each tool call, one after the other, never two "
                     "in one call and never in parallel: " + "; ".join("`%s`" % c for c in cmds) + ". Then start exactly one "
                     "subagent with the Agent tool and ask it to reply with the single word ok. When it has answered, reply "
                     "with the single word: done",
                     "--allowedTools", "Agent", "Task", *["Bash(%s)" % c for c in cmds], timeout=900)
        if d.get("tally"):
            time.sleep(3)
            r.note("D by hand", **by_hand(d["tally"]["transcript"]))
            r.note("D tally after the end", tally=tally_sums(d["session_id"]))
    if "E" in only:  # a subagent that runs about fifteen seconds after its parent's Stop
        e = r.claude("E slow subagent",
                     "Start exactly one subagent with the Agent tool. Its whole task: run the command `sleep 15` with the "
                     "Bash tool, then reply with the single word ok. Do not wait for it: reply with the single word "
                     "started. When it has answered, reply with the single word: done",
                     "--allowedTools", "Agent", "Task", "Bash(sleep 15)")
        if e.get("tally"):
            r.note("E by hand", **by_hand(e["tally"]["transcript"]))
    if "G" in only:  # with the plugin not installed, nothing of Tally changes
        before = listing()
        g = r.claude("G no Tally plugin", OK, plugins=(E1,))
        r.note("G the directory", unchanged=before == listing(), files=len(before),
               session_has_a_file=session_file(g.get("session_id") or "") is not None)
    r.save()


if __name__ == "__main__":
    main()
