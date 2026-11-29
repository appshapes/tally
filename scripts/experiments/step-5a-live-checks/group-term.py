#!/usr/bin/env python3
"""Step 5a.1 of Tally's plan: does a TERM to a process group come to each of its processes at one moment?

usage: group-term.py [runs for each worker, default 20] [workers, default 16] [seconds before the signal, default 0]

The smallest case, with nothing of Tally in it. A shell has an EXIT trap and no trap for a signal. It runs one
child, which is `sleep`, and then prints `child ended` and the child's exit code. The shell is the leader of a
process group of its own. When the child runs, the driver sends TERM to the group. It does that in each shell
of this machine: `/bin/sh`, and `/bin/dash` where it is another program. The workers run at the same time.

If the signal came to each process at one moment, the signal would end the shell in each run, before it
printed a thing of its own.

What it found on macOS (2026-11-29, work item 542), 320 runs for each shell, the signal at once, at a load
average of 12:
  - `/bin/sh` (bash 3.2): in 61 runs the shell printed `child ended 143`, ran its EXIT trap and ended with 0:
    no signal came to it. In 4 runs the signal ended it after it printed that line.
  - `/bin/dash`: 28 such runs, and 1 run with the signal after the line.
The first form of this driver, at a load average of 15 to 30: 50 and 1 runs with `/bin/dash`, 29 and 1 with
`/bin/sh`, and 16 with `/bin/dash` when the signal came 0.3 seconds after the child started.

So the signal comes to the child first in some runs, and the shell sees the child end, and can come to its own
end, before its own signal comes. That is how a signal comes in the middle of the launcher's `tidy` (the
plan's Step 5a.1, line 5). It is also why a launcher with no trap for a signal leaves nothing in some runs: the
tests `TestSignalInADownloadLeavesNothing` and `TestSignalInABackgroundDownloadLeavesNothing` send the signal
to the shell first for that reason.

It starts no session and fetches nothing. It removes its directories, and it stops what is left of each run.
"""
import os, shutil, signal, subprocess, sys, tempfile, time
from collections import Counter


def shells():
    found = ["/bin/sh"]
    if os.path.exists("/bin/dash") and os.path.realpath("/bin/dash") != os.path.realpath("/bin/sh"):
        found.append("/bin/dash")
    return found


def worker(shell, runs, delay):
    seen = Counter()
    for _ in range(runs):
        root = tempfile.mkdtemp(prefix="tally-step-5a1-group-")
        p = None
        try:
            child = root + "/child"
            with open(child, "w") as f:
                f.write("#!/bin/sh\n: > '%s/started'\nexec /bin/sleep 3600\n" % root)
            os.chmod(child, 0o755)
            script = "trap 'echo exit-trap' EXIT\n'%s'\necho \"child ended $?\"\n" % child
            p = subprocess.Popen([shell, "-c", script], stdin=subprocess.DEVNULL, stdout=subprocess.PIPE,
                                 stderr=subprocess.DEVNULL, start_new_session=True, text=True)
            end = time.time() + 30
            while not os.path.exists(root + "/started") and time.time() < end:
                time.sleep(0.005)
            if not os.path.exists(root + "/started"):
                seen["no run: the child did not start in 30 seconds"] += 1
                continue
            time.sleep(delay)
            os.killpg(p.pid, signal.SIGTERM)
            try:
                out, _ = p.communicate(timeout=20)
            except subprocess.TimeoutExpired:
                seen["the shell did not end in 20 seconds"] += 1
                continue
            if p.returncode == -signal.SIGTERM and "child ended" not in out:
                seen["the signal ended the shell at once"] += 1
            elif p.returncode == -signal.SIGTERM:
                seen["the signal ended the shell after it saw the child end"] += 1
            else:
                seen["no signal came to the shell: it printed %r and ended with %d" % (out, p.returncode)] += 1
        finally:
            try:
                if p is not None:
                    os.killpg(p.pid, signal.SIGKILL)
            except (ProcessLookupError, PermissionError):
                pass
            shutil.rmtree(root, ignore_errors=True)
    for what, count in seen.items():
        print("%d\t%s" % (count, what), flush=True)


def main():
    if len(sys.argv) > 1 and sys.argv[1] == "--worker":
        worker(sys.argv[2], int(sys.argv[3]), float(sys.argv[4]))
        return
    runs = int(sys.argv[1]) if len(sys.argv) > 1 else 20
    workers = int(sys.argv[2]) if len(sys.argv) > 2 else 16
    delay = float(sys.argv[3]) if len(sys.argv) > 3 else 0.0
    for shell in shells():
        started = [subprocess.Popen([sys.executable, os.path.abspath(__file__), "--worker", shell, str(runs), str(delay)],
                                    stdout=subprocess.PIPE, text=True) for _ in range(workers)]
        total = Counter()
        for process in started:
            out, _ = process.communicate()
            if process.returncode != 0:
                total["a worker did not end its runs"] += 1
            for line in out.splitlines():
                count, what = line.split("\t", 1)
                total[what] += int(count)
        print("%s, the signal %s seconds after the child started:" % (shell, delay))
        for what, count in sorted(total.items(), key=lambda item: -item[1]):
            print("  %4d  %s" % (count, what))


if __name__ == "__main__":
    main()
