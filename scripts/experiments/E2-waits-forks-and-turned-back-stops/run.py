#!/usr/bin/env python3
"""Experiment E2 of appshapes/tally, the headless cases.

usage: run.py <output directory outside the repository> [model] [letters of the cases]

  K  a session, then the same session resumed with --fork-session: what the new session's transcript holds
  L  the same session resumed from another working directory
  M  a Stop that another plugin's Stop hook turns back
  N  a compaction that Claude Code starts by itself in the middle of a turn
  O  a subagent of the type fork: what its file holds of its parent

Each session runs in an empty working directory, with the outer session's CLAUDE variables stripped, with
Tally's plugin and this experiment's logging plugin. It writes field names, ids, counts and times: never a
prompt's or a reply's text. Run `make dev-on` first: the plugin's launcher then runs the binary of this
checkout. Run `make dev-off` afterwards.
"""
import glob, hashlib, json, os, subprocess, sys, time

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.dirname(os.path.dirname(os.path.dirname(HERE)))
TALLY = os.path.join(REPO, "plugin")
LOGGER = os.path.join(HERE, "plugin")
TURN_BACK = os.path.join(HERE, "plugin-turn-back")
STATE = os.path.join(os.path.expanduser("~"), ".local", "state", "tally", "sessions")
OK = "Reply with the single word: ok"


def clean_env(extra):
    env = {k: v for k, v in os.environ.items()
           if not (k.startswith("CLAUDE") and k != "CLAUDE_CONFIG_DIR") and not k.startswith("AI_AGENT")}
    env.update(extra)
    return env


def session_file(sid):
    try:
        with open(os.path.join(STATE, hashlib.sha256(sid.encode()).hexdigest()[:32] + ".json"), encoding="utf-8") as f:
            return json.load(f)
    except (OSError, ValueError):
        return None


def records(path):
    try:
        lines = open(path, "rb").read().split(b"\n")
    except OSError:
        return
    for n, line in enumerate(lines):
        try:
            rec = json.loads(line)
        except ValueError:
            continue
        if isinstance(rec, dict):
            yield n, rec


def by_hand(transcript, since=None):
    """Counts made apart from Tally. `per_file` counts a message id once in each file, as Tally's reader does;
    `per_session` counts it once in the session. `since` leaves out the records dated before it."""
    files = [transcript] + sorted(glob.glob(os.path.join(transcript[:-len(".jsonl")], "subagents", "agent-*.jsonl")))
    per_file, per_session, seen_all, cost = {}, {}, set(), None
    first_types = {}
    for path in files:
        seen = set()
        first_types[os.path.basename(path)] = [rec.get("type") for _, rec in list(records(path))[:3]]
        for _, rec in records(path):
            if rec.get("type") == "cost-state":
                cost = rec
            msg = rec.get("message") if isinstance(rec.get("message"), dict) else {}
            u = msg.get("usage")
            if rec.get("type") != "assistant" or not isinstance(u, dict) or not msg.get("id") or msg.get("model") == "<synthetic>":
                continue
            if since and (rec.get("timestamp") or "") < since:
                continue
            row = (u.get("input_tokens") or 0, u.get("output_tokens") or 0, u.get("cache_read_input_tokens") or 0,
                   u.get("cache_creation_input_tokens") or 0)
            # The last record of an id in a file has the message's final usage; Tally counts the first.
            for table, known in ((per_file, seen), (per_session, seen_all)):
                if msg["id"] in known:
                    continue
                m = table.setdefault(msg.get("model") or "", {"calls": 0, "input": 0, "output": 0, "cache_read": 0, "cache_write": 0})
                m["calls"] += 1
                m["input"] += row[0]; m["output"] += row[1]; m["cache_read"] += row[2]; m["cache_write"] += row[3]
            seen.add(msg["id"]); seen_all.add(msg["id"])
    usage = None
    if cost:
        usage = {m: {"output": v.get("outputTokens"), "cache_read": v.get("cacheReadInputTokens"),
                     "cache_write": (v.get("cacheCreationEphemeral5mInputTokens") or 0) + (v.get("cacheCreationEphemeral1hInputTokens") or 0)
                     or v.get("cacheCreationInputTokens"), "input": v.get("inputTokens")}
                 for m, v in (cost.get("modelUsage") or {}).items()}
    return {"files": len(files), "first_record_types": first_types, "per_file": per_file, "per_session": per_session,
            "cost_state_model_usage": usage}


def tally_sums(sid):
    s = session_file(sid)
    if not s:
        return None
    models, seconds = {}, 0
    for total in (s.get("sums") or {}).values():
        seconds += total.get("seconds", 0)
        for model, c in (total.get("models") or {}).items():
            m = models.setdefault(model, {"calls": 0, "input": 0, "output": 0, "cache_read": 0, "cache_write": 0})
            m["calls"] += c.get("calls", 0); m["input"] += c.get("input", 0); m["output"] += c.get("output", 0)
            m["cache_read"] += c.get("cache_read", 0)
            m["cache_write"] += c.get("cache_write_5m", 0) + c.get("cache_write_1h", 0) + c.get("cache_write_unsplit", 0)
    return {"seconds": seconds, "models": models, "turn_open": s.get("turn") is not None,
            "transcript": s.get("transcript_path"), "files": len(s.get("files") or {})}


class Runs:
    def __init__(self, out, model):
        self.out, self.model, self.log = out, model, os.path.join(out, "hooks.jsonl")
        self.results, self.sessions = [], set()

    def claude(self, case, prompt, *args, plugins=(TALLY, LOGGER), cwd="work", env=None, timeout=600):
        work = os.path.join(self.out, cwd)
        os.makedirs(work, exist_ok=True)
        with open(self.log, "a", encoding="utf-8") as f:
            f.write(json.dumps({"marker": case, "t": time.time()}) + "\n")
        argv = ["claude", "-p", prompt, "--model", self.model, "--output-format", "json"]
        for p in plugins:
            argv += ["--plugin-dir", p]
        argv += list(args)
        started = time.time()
        try:
            p = subprocess.run(argv, cwd=work, env=clean_env({"TALLY_E2_LOG": self.log, **(env or {})}),
                               capture_output=True, text=True, timeout=timeout, stdin=subprocess.DEVNULL)
            code, stdout = p.returncode, p.stdout
        except subprocess.TimeoutExpired:
            code, stdout = "timeout", ""
        entry = {"case": case, "exit": code, "wall_s": round(time.time() - started, 1),
                 "started": time.strftime("%Y-%m-%dT%H:%M:%S", time.gmtime(started))}
        try:
            doc = json.loads(stdout)
            for k in ("session_id", "duration_ms", "duration_api_ms", "num_turns", "is_error", "subtype"):
                entry[k] = doc.get(k)
        except ValueError:
            entry["session_id"] = None
        if entry.get("session_id"):
            self.sessions.add(entry["session_id"])
            entry["tally"] = tally_sums(entry["session_id"])
            if entry["tally"] and entry["tally"]["transcript"]:
                time.sleep(2)
                entry["by_hand"] = by_hand(entry["tally"]["transcript"])
                entry["by_hand_since_start"] = by_hand(entry["tally"]["transcript"], since=entry["started"])
        self.results.append(entry)
        print(case, entry["exit"], entry["wall_s"], flush=True)
        self.save()
        return entry

    def save(self):
        with open(os.path.join(self.out, "results.json"), "w", encoding="utf-8") as f:
            json.dump({"model": self.model, "sessions": sorted(self.sessions), "results": self.results}, f, indent=1)


def main():
    out = os.path.abspath(sys.argv[1])
    model = sys.argv[2] if len(sys.argv) > 2 else "sonnet"
    only = sys.argv[3] if len(sys.argv) > 3 else "KLMNO"
    os.makedirs(out, exist_ok=True)
    r = Runs(out, model)

    if "K" in only or "L" in only:
        cmds = ["echo %d" % i for i in (1, 2, 3)]
        k = r.claude("K a session of some calls",
                     "Run these 3 commands with the Bash tool, one command in each tool call, one after the other: "
                     + "; ".join("`%s`" % c for c in cmds) + ". Then reply with the single word: done",
                     "--allowedTools", *["Bash(%s)" % c for c in cmds])
        sid = k.get("session_id")
        if sid and "K" in only:
            r.claude("K the same session, resumed with --fork-session", OK, "--resume", sid, "--fork-session")
        if sid and "L" in only:
            r.claude("L the same session, resumed from another directory", OK, "--resume", sid, cwd="work-elsewhere")
    if "M" in only:
        r.claude("M a Stop that is turned back", OK, "--allowedTools", "Bash(sleep 8)", plugins=(TALLY, LOGGER, TURN_BACK))
    if "N" in only:
        cmds = ["seq %d %d" % (i, 3500 + i) for i in range(1, 15)]
        r.claude("N a compaction in the middle of a turn",
                 "Run these 14 commands with the Bash tool, one command in each tool call, one after the other, never "
                 "two in one call and never in parallel: " + "; ".join("`%s`" % c for c in cmds)
                 + ". Then reply with the single word: done",
                 "--allowedTools", *["Bash(%s)" % c for c in cmds],
                 env={"CLAUDE_CODE_AUTO_COMPACT_WINDOW": os.environ.get("E2_COMPACT_WINDOW", "90000")}, timeout=900)
    if "O" in only:
        r.claude("O a subagent of the type fork",
                 "Start exactly one subagent with the Agent tool, with its subagent_type set to the word fork, and ask "
                 "it to reply with the single word ok. When it has answered, reply with the single word: done",
                 "--allowedTools", "Agent", "Task")
    r.save()


if __name__ == "__main__":
    main()
