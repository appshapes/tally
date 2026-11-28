#!/usr/bin/env python3
"""Experiment E4 of appshapes/tally: read the `cost-state` records of sessions' transcripts.

usage: read.py <session id>...

For each session it finds the transcript under Claude Code's configuration directory and prints what run.py
prints: every `cost-state` record with its line, its time and the tokens of its `modelUsage`, and beside them
the tokens of the model calls that the transcript itself shows, counted by hand. It prints ids, counts, times
and the names of members: never a prompt's or a reply's text.
"""
import glob, json, os, sys

KINDS = ("input", "output", "cache_read", "cache_write")


def config_dir():
    return os.environ.get("CLAUDE_CONFIG_DIR") or os.path.join(os.path.expanduser("~"), ".claude")


def record_tokens(usage):
    """One model's entry of a record's `modelUsage`, as the four kinds this experiment compares."""
    return {
        "input": usage.get("inputTokens", 0),
        "output": usage.get("outputTokens", 0),
        "cache_read": usage.get("cacheReadInputTokens", 0),
        # cacheCreationInputTokens is the two ephemeral members added (measured: 14,469 = 14,469 + 0).
        "cache_write": usage.get("cacheCreationInputTokens", 0),
    }


def call_tokens(usage):
    """One model call's `message.usage`, as the same four kinds."""
    return {
        "input": usage.get("input_tokens", 0),
        "output": usage.get("output_tokens", 0),
        "cache_read": usage.get("cache_read_input_tokens", 0),
        "cache_write": usage.get("cache_creation_input_tokens", 0),
    }


def add(total, part):
    for kind in KINDS:
        total[kind] = total.get(kind, 0) + part.get(kind, 0)
    return total


def read_transcript(path):
    """The records of one transcript and of its subagent files: the `cost-state` records in their order, and
    the model calls counted by hand, a message id one time, in all and before each record."""
    files = [path] + sorted(glob.glob(os.path.join(path[:-len(".jsonl")], "subagents", "agent-*.jsonl")))
    seen, calls, records, kinds_of_record = set(), [], [], {}
    for file in files:
        try:
            lines = open(file, "rb").read().split(b"\n")
        except OSError:
            continue
        for n, line in enumerate(lines):
            try:
                rec = json.loads(line)
            except ValueError:
                continue
            if not isinstance(rec, dict):
                continue
            kinds_of_record[rec.get("type")] = kinds_of_record.get(rec.get("type"), 0) + 1
            if rec.get("type") == "cost-state" and file == path:
                usage = rec.get("modelUsage") or {}
                records.append({
                    "line": n + 1, "timestamp": rec.get("timestamp"), "members": sorted(rec.keys()),
                    "members_of_a_model": sorted({k for u in usage.values() if isinstance(u, dict) for k in u}),
                    "models": {m: record_tokens(u) for m, u in usage.items() if isinstance(u, dict)},
                    "thinking_tokens": sum(u.get("thinkingTokens", 0) for u in usage.values() if isinstance(u, dict)),
                    "has_cost": "totalCostUSD" in rec,
                    "durations_ms": {k: rec.get(k) for k in ("totalAPIDuration", "totalToolDuration", "totalDuration") if k in rec},
                })
            message = rec.get("message") if isinstance(rec.get("message"), dict) else {}
            usage = message.get("usage")
            if rec.get("type") == "assistant" and isinstance(usage, dict) and message.get("id") and message.get("model") != "<synthetic>":
                if message["id"] in seen:
                    continue
                seen.add(message["id"])
                calls.append({"file": os.path.basename(file), "line": n + 1 if file == path else None,
                              "timestamp": rec.get("timestamp"), "model": message.get("model"), "tokens": call_tokens(usage)})
    return {"transcript_lines": sum(1 for _ in open(path, "rb")), "kinds_of_record": kinds_of_record,
            "cost_state": records, "calls": calls}


def show(entry):
    calls = entry["calls"]
    print("   transcript: %d lines, %d model calls counted by hand, %d cost-state records" % (
        entry["transcript_lines"], len(calls), len(entry["cost_state"])))
    before = None
    for rec in entry["cost_state"]:
        total = {}
        for tokens in rec["models"].values():
            add(total, tokens)
        # the calls of the transcript itself that stand before this record, by their line
        upto = [c for c in calls if c["line"] is None or c["line"] < rec["line"]]
        since = [c for c in upto if before is None or (c["line"] is not None and c["line"] > before)]
        hand_all, hand_since = {}, {}
        for c in upto:
            add(hand_all, c["tokens"])
        for c in since:
            add(hand_since, c["tokens"])
        print("   record on line %d at %s: models %s" % (rec["line"], rec["timestamp"], sorted(rec["models"])))
        print("      the record:                   " + ", ".join("%s %d" % (k, total.get(k, 0)) for k in KINDS)
              + ", thinking %d" % rec["thinking_tokens"])
        print("      by hand, all calls before it: " + ", ".join("%s %d" % (k, hand_all.get(k, 0)) for k in KINDS)
              + " (%d calls)" % len(upto))
        print("      by hand, since the record before: " + ", ".join("%s %d" % (k, hand_since.get(k, 0)) for k in KINDS)
              + " (%d calls)" % len(since))
        print("      durations (ms): %s; a cost is there: %s" % (rec["durations_ms"], rec["has_cost"]))
        before = rec["line"]
    if entry["cost_state"]:
        print("   members of a record: %s" % entry["cost_state"][-1]["members"])
        print("   members of a model's entry: %s" % entry["cost_state"][-1]["members_of_a_model"])


def main():
    for sid in sys.argv[1:]:
        found = glob.glob(os.path.join(config_dir(), "projects", "*", sid + ".jsonl"))
        print("== session %s" % sid[:8])
        if not found:
            print("   no transcript")
            continue
        show(read_transcript(found[0]))


if __name__ == "__main__":
    main()
