#!/usr/bin/env python3
"""Step 5a of Tally's plan: how much time the launcher adds to a hook.

usage: time.py [calls, default 20]

It builds `bin/tally` (`make build`), and then runs `hook Stop` with a small input, in a home directory of
its own that it removes at its end, three ways:

  binary    `bin/tally hook Stop`, with no launcher
  pointer   the launcher of this checkout, with the developer's pointer to `bin/tally`
  warm      a copy of the launcher with the version 9.9.9, and `bin/tally` in that version's place

It prints the median and the largest time of each, in milliseconds, and how much longer the median of each
launcher's way is than the binary's. The step's limit is 50 milliseconds. It starts no session and fetches
nothing: the stand-in for a release is the checkout's own binary.
"""
import json, os, shutil, statistics, subprocess, sys, tempfile, time

REPO = os.path.dirname(os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__)))))


def main():
    calls = int(sys.argv[1]) if len(sys.argv) > 1 else 20
    subprocess.run(["make", "build"], cwd=REPO, check=True, stdout=subprocess.DEVNULL)
    binary = os.path.join(REPO, "bin", "tally")
    root = tempfile.mkdtemp(prefix="tally-step-5a-")
    try:
        ways = {}
        for way in ("binary", "pointer", "warm"):
            home = os.path.join(root, way, "home")
            state = os.path.join(home, ".local", "state", "tally")
            os.makedirs(state, mode=0o700)
            argv = [binary]
            if way == "pointer":
                with open(os.path.join(state, "dev-binary"), "w") as f:
                    f.write(binary + "\n")
                argv = [os.path.join(REPO, "plugin", "bin", "tally")]
            if way == "warm":
                bin_copy = os.path.join(root, way, "plugin", "bin")
                shutil.copytree(os.path.join(REPO, "plugin", "bin"), bin_copy)
                with open(os.path.join(bin_copy, "VERSION"), "w") as f:
                    f.write("9.9.9\n")
                place = os.path.join(state, "bin", "9.9.9")
                os.makedirs(place, mode=0o700)
                shutil.copy(binary, os.path.join(place, "tally"))
                os.chmod(os.path.join(place, "tally"), 0o700)
                argv = [os.path.join(bin_copy, "tally")]
            hook_input = json.dumps({"session_id": "timing", "transcript_path": os.path.join(home, "t.jsonl")}).encode()
            env = {"HOME": home, "PATH": os.environ["PATH"]}
            times = []
            for i in range(calls + 2):
                started = time.perf_counter()
                p = subprocess.run(argv + ["hook", "Stop"], input=hook_input, env=env, capture_output=True)
                took = (time.perf_counter() - started) * 1000
                if p.returncode != 0 or p.stdout or p.stderr:
                    sys.exit("%s: exit %d, stdout %r, stderr %r" % (way, p.returncode, p.stdout, p.stderr))
                if i >= 2:  # the first two calls warm the file cache
                    times.append(took)
            ways[way] = times
            # The hook ran the binary: the session's file is there.
            if not os.listdir(os.path.join(state, "sessions")):
                sys.exit("%s: the hook wrote no session file" % way)
        base = statistics.median(ways["binary"])
        for way, times in ways.items():
            print("%-8s %d calls: median %.1f ms, largest %.1f ms%s" % (
                way, len(times), statistics.median(times), max(times),
                "" if way == "binary" else ", median %.1f ms over the binary's" % (statistics.median(times) - base)))
    finally:
        shutil.rmtree(root, ignore_errors=True)


if __name__ == "__main__":
    main()
