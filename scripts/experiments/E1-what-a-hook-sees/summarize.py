#!/usr/bin/env python3
"""Experiment E1: print what hooks.jsonl and runs.json of one run say. usage: summarize.py <output directory>"""
import collections
import json
import os
import sys


def main():
    out = sys.argv[1]
    lines = [json.loads(x) for x in open(os.path.join(out, "hooks.jsonl"), encoding="utf-8") if x.strip()]
    runs = json.load(open(os.path.join(out, "runs.json"), encoding="utf-8"))
    cases, case = collections.OrderedDict(), None
    for entry in lines:
        if "marker" in entry:
            case = entry["marker"]
            cases[case] = []
        elif case is not None:
            cases[case].append(entry)

    print("== events of each case, in the order they were logged")
    for name, events in cases.items():
        if name.startswith("B resumed turn") and not name.endswith("01"):
            continue
        print("%-34s %s" % (name, " ".join(e["event"] or "?" for e in events)))

    print("\n== keys of each hook's input")
    seen = collections.OrderedDict()
    for events in cases.values():
        for e in events:
            seen.setdefault(e["event"], set()).update(e["keys"])
    for event, keys in seen.items():
        print("%-18s %s" % (event, ", ".join(sorted(keys))))

    print("\n== facts a hook was given (source, reason, ...)")
    facts = collections.OrderedDict()
    for name, events in cases.items():
        for e in events:
            for k, v in (e.get("facts") or {}).items():
                facts.setdefault((e["event"], k), collections.Counter())[str(v)] += 1
    for (event, k), counts in facts.items():
        print("%-18s %-18s %s" % (event, k, dict(counts)))

    print("\n== what a hook's environment has (true in how many calls of how many)")
    env = collections.Counter()
    total = 0
    for events in cases.values():
        for e in events:
            total += 1
            for k, v in e["env"].items():
                env[k] += bool(v)
    for k, v in env.items():
        print("%-40s %d of %d" % (k, v, total))

    print("\n== session ids: one conversation, resumed twenty times")
    ids = [e["session_id"] for n, ev in cases.items() if n.startswith(("A ", "B ")) for e in ev if e["event"] == "Stop"]
    names = [e["transcript_name"] for n, ev in cases.items() if n.startswith(("A ", "B ")) for e in ev if e["event"] == "Stop"]
    print("distinct session ids at Stop: %d of %d turns; distinct transcript files: %d" % (len(set(ids)), len(ids), len(set(names))))

    print("\n== at Stop: is the turn's last model call in the transcript? (calls now, calls one second later, size now, size later)")
    lag = 0
    stops = [(n, e) for n, ev in cases.items() for e in ev if e["event"] == "Stop" and n.startswith(("A ", "B "))]
    for name, e in stops:
        now, later = e["now"]["transcript"], e["after_1s"]["transcript"]
        grew = later.get("size", 0) != now.get("size", 0)
        lag += grew
        if grew or name.endswith(("turn", "01", "20")):
            print("%-22s calls %s -> %s, size %s -> %s, last record %s -> %s" % (
                name, now.get("model_calls"), later.get("model_calls"), now.get("size"), later.get("size"),
                now.get("last_record_type"), later.get("last_record_type")))
    print("turns whose transcript still grew in the second after Stop: %d of %d" % (lag, len(stops)))
    calls = [e["now"]["transcript"].get("model_calls") for _, e in stops]
    print("model calls in the transcript at each Stop:", calls)

    print("\n== the subagent case")
    for e in cases.get("C subagent", []):
        subs = [(s["name"][:14], s.get("size"), s.get("model_calls")) for s in e["now"]["subagents"]]
        later = [(s["name"][:14], s.get("size"), s.get("model_calls")) for s in e.get("after_1s", {}).get("subagents", [])]
        print("%-16s transcript calls %s; subagent files now %s; one second later %s" % (
            e["event"], e["now"]["transcript"].get("model_calls"), subs, later))

    print("\n== session end: was the last turn complete in the transcript?")
    for name in ("A one turn",):
        for e in cases.get(name, []):
            if e["event"] in ("Stop", "SessionEnd"):
                print("%-12s calls now %s, later %s, took %s s" % (e["event"], e["now"]["transcript"].get("model_calls"),
                                                                  e.get("after_1s", {}).get("transcript", {}).get("model_calls"), e.get("took_s")))

    print("\n== runs")
    for r in runs:
        if r["case"].startswith("B resumed turn") and not r["case"].endswith(("01", "20")):
            continue
        extra = ""
        if r["case"].startswith("D "):
            extra = " | the reply is the session id: %s" % r.get("result_is_session_id")
        print("%-34s exit %s, %s s%s" % (r["case"], r["exit"], r["wall_s"], extra))
    walls = [r["wall_s"] for r in runs if r["case"].startswith("B ")]
    if walls:
        print("resumed turns: %d, median wall %.1f s" % (len(walls), sorted(walls)[len(walls) // 2]))


if __name__ == "__main__":
    main()
