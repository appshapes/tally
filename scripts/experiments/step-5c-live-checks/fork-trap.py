"""Step 5c.2 of Tally's plan: does a fork of a shell run the shell's trap, when a signal comes to the group?

usage: python3 fork-trap.py <a shell> <HUP|INT|TERM> <runs> [guard]

Each run starts the shell in a group of its own, with a script that sets a trap and then makes `$(...)`
forks in a loop. After a random wait of up to 20 ms, it sends the signal to the group one time. The trap
prints one line with the process that runs it. So two lines in one run are two processes that ran the trap:
the shell, and a fork of it.

With `guard`, the trap's first line is `[ "${BASH_SUBSHELL:-0}" = 0 ] || exit 1`: a fork ends there.

Measured on 2026-11-29, macOS, 400 runs each:
  /bin/sh (bash 3.2.57), HUP:  137 runs with two lines.  TERM: 140.  With `guard`: 0 and 0.
  /bin/dash, HUP and TERM:     0.

It writes one script in a temporary directory of its own, and removes it.
"""
import collections
import os
import random
import signal
import subprocess
import sys
import tempfile
import time

LOOP = """on() {
  %s
  trap '' HUP INT TERM
  echo "the trap runs in $(sh -c 'echo $PPID')" >&2
  exit 1
}
trap 'on' HUP INT TERM
: > "$1"
while :; do x=$(/bin/echo hi); done
"""


def main():
    shell, name, runs = sys.argv[1], sys.argv[2], int(sys.argv[3])
    guard = '[ "${BASH_SUBSHELL:-0}" = 0 ] || exit 1' if sys.argv[4:] == ["guard"] else ":"
    sig = getattr(signal, "SIG" + name)
    counts = collections.Counter()
    with tempfile.TemporaryDirectory() as work:
        script, mark = os.path.join(work, "loop.sh"), os.path.join(work, "started")
        with open(script, "w") as f:
            f.write(LOOP % guard)
        for _ in range(runs):
            if os.path.exists(mark):
                os.remove(mark)
            p = subprocess.Popen([shell, script, mark], stderr=subprocess.PIPE, start_new_session=True, text=True)
            while not os.path.exists(mark):
                time.sleep(0.001)
            time.sleep(random.random() * 0.02)
            os.killpg(p.pid, sig)
            err = p.stderr.read()
            p.wait()
            lines = set(line for line in err.splitlines() if line.startswith("the trap runs in"))
            counts[len(lines)] += 1
    for processes, n in sorted(counts.items()):
        print("%d runs in which %d process(es) ran the trap" % (n, processes))


if __name__ == "__main__":
    main()
