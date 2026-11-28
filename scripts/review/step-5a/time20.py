"""Review of Step 5a: 20 calls of `hook Stop` through the launcher and of the binary alone.

usage: time20.py <work directory>
It uses two home directories that the earlier checks made: one with a warm cache, one with the pointer.
"""
import os, subprocess, sys, time, statistics

W = os.path.abspath(sys.argv[1])
launcher = os.path.join(W, "plugin", "bin", "tally")
warm_home = os.path.join(W, "home-sh")
ptr_home = os.path.join(W, "time-pointer-home")
os.makedirs(os.path.join(ptr_home, ".local", "state", "tally"), exist_ok=True)
with open(os.path.join(ptr_home, ".local", "state", "tally", "dev-binary"), "w") as f:
    f.write(os.path.join(W, "dev-tally") + "\n")
stdin = b'{"session_id":"review-5a-time","hook_event_name":"Stop"}'


def run(argv, home):
    env = {"HOME": home, "PATH": "/usr/bin:/bin"}
    out = []
    for _ in range(20):
        t = time.perf_counter()
        p = subprocess.run(argv, input=stdin, env=env, capture_output=True)
        out.append((time.perf_counter() - t) * 1000)
        assert p.returncode == 0, p.stderr
    return statistics.median(out), max(out)


for round_ in (1, 2):
    b = run([os.path.join(W, "real-tally"), "hook", "Stop"], warm_home)
    w = run(["/bin/sh", launcher, "hook", "Stop"], warm_home)
    d = run([launcher, "hook", "Stop"], warm_home)
    p = run(["/bin/sh", launcher, "hook", "Stop"], ptr_home)
    print("run %d, milliseconds (median, worst of 20): binary alone %.1f %.1f | launcher warm, sh %.1f %.1f | "
          "launcher warm, by its own first line %.1f %.1f | launcher with the pointer %.1f %.1f"
          % (round_, *b, *w, *d, *p))
    print("   the launcher adds, by the medians: warm %.1f ms, with the pointer %.1f ms" % (w[0] - b[0], p[0] - b[0]))
