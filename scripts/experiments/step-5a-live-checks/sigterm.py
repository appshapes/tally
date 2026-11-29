#!/usr/bin/env python3
"""Step 5a.1 of Tally's plan: a TERM to the background download of a cold `hook SessionStart`.

usage: sigterm.py [runs for each worker, default 40] [workers, default 8] [launcher, default this checkout's] [trace]

It runs a copy of the launcher as `<shell> <script> hook SessionStart`, on a cold cache, in a home directory of
its own that it removes. The PATH is one directory: stand-ins for `curl` and `uname`, and the few tools the
script needs. The stand-in for curl writes its call down and then is `sleep`, by `exec`: as the real curl, it is
no shell, and the signal ends it. When the hook is back and curl is called, the driver sends TERM to the hook's
process group, where the download runs. Then it waits until the last process of the hook is gone, and looks at
what the download left. It knows that moment with no clock: each process of the hook holds the write end of a
pipe, and the read end comes to its end when the last of them is gone. It does that in each shell of this
machine: `/bin/sh`, and `/bin/dash` where it is another program. The workers run at the same time: the load is
what makes the fault show.

A run is a fault when the lock or a new file (`.tally.` and six characters) is still there at that moment. A
run in which curl was not called in 30 seconds is no run. A run whose process group is gone at the signal is
counted apart: no signal went to it, so it is no clean run. A run whose hook does not come back in one minute,
or whose processes are not gone two minutes after the signal, is a hang. The driver counts each of the four
apart, and ends with 1 when one of them is not 0. It sends KILL to a group only when the pipe says that a
process of it is left.

Two limits of the driver itself. A small window stays at that KILL: the last process can end between the read
of the pipe and the signal, and the group's number can then be another group's. And the driver sends TERM
after it collected the hook's process, with no look at the pipe in that moment: when the download has ended by
then, the group's number is free, and the TERM can go to another group in the same way. The stand-in for curl
is a `sleep` of one hour, so the download does not end by itself in a run.

With `trace`, the background shell writes each command it runs to a file, and the driver prints the end of
that file for each fault. The trace changes the timing: it is how the second fault below was found.

It starts no session and fetches nothing.

What it found on macOS (2026-11-29, work item 542), 40 runs for each of 8 workers in each of the two shells,
with the driver as it is now, at a load average of 13 to 19:
  - the launcher of commit f32bec4: the lock stayed in 36 of 320 runs with `/bin/sh` and in 45 of 320 with
    `/bin/dash`. The trace: the download's shell ran `tidy` for its EXIT trap, removed the new file, and then
    ran the signal's trap, `exit 1`, before `rmdir` of the lock.
  - the launcher of Step 5a.1 (`trap '' HUP INT TERM` as the first line of `tidy`, and `tidy; exit 1` as the
    signal's trap): 0 of 640 runs, and 0 of 640 with the trace. These clean runs do not prove the second
    change by themselves: the plan's Step 5a.1, line 5, has the reason and the proof.
  - no run was a hang, a run with no group at the signal, or a run in which curl was not called.
Earlier forms of this driver gave, for the launcher of f32bec4: 9 and 14 of 320 runs at a load average of 10
(the first form, which waited five seconds for the lock to go); 27 of 640 at a load average of 35; 31 of 640
at a load average of 27; 87 of 640 at a load average of 10 to 14 (the form of Step 5a.2, with the pipe). With
the first line of `tidy` and no other change, the first form gave 0 of 480 runs; with a trace, the reviewing
session's driver (`scripts/review/step-5a/term-to-group.py`) found the lock and the new file in 3 of 650 runs:
the shell ran the signal's trap after the EXIT trap began and before the first line of `tidy`.
"""
import hashlib, os, select, shutil, signal, subprocess, sys, tempfile, time

REPO = os.path.dirname(os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__)))))
BINARY = "#!/bin/sh\necho ran\n"
CURL = '''#!/bin/sh
printf '%s\\n' "$*" >> "$HOME/curl-calls"
exec sleep 3600
'''
TOOLS = ("awk", "cat", "chmod", "find", "mkdir", "mktemp", "mv", "readlink", "rm", "rmdir", "sleep")


def shells():
    found = ["/bin/sh"]
    if os.path.exists("/bin/dash") and os.path.realpath("/bin/dash") != os.path.realpath("/bin/sh"):
        found.append("/bin/dash")
    return found


def traced(text):
    """The launcher, with a trace of the background shell in `$HOME/trace`."""
    for old, new in (
        ("      (\n        trap 'tidy' EXIT\n", "      (\n        exec 2>>\"$HOME/trace\"\n        set -x\n        trap 'tidy' EXIT\n"),
        ("      ) </dev/null >/dev/null 2>&1 &\n", "      ) </dev/null >/dev/null &\n"),
    ):
        if text.count(old) != 1:
            sys.exit("the launcher has no such lines for the trace: %r" % old)
        text = text.replace(old, new)
    return text


def at_end(pipe, seconds):
    """Whether the pipe comes to its end in that time: a read that gives nothing. `select` says only that a
    read does not wait, so the read itself decides."""
    limit = time.time() + seconds
    while True:
        if not select.select([pipe], [], [], max(0, limit - time.time()))[0]:
            return False
        if os.read(pipe, 4096) == b"":
            return True


def worker(launcher, shell, runs, name, trace):
    faults = no_runs = hangs = gone = 0
    text = open(launcher).read()
    if trace:
        text = traced(text)
    for run in range(runs):
        root = tempfile.mkdtemp(prefix="tally-step-5a1-")
        hook = None
        ended = None
        try:
            home, bindir, tools = root + "/home", root + "/plugin/bin", root + "/tools"
            for directory in (home, bindir, tools):
                os.makedirs(directory)
            script = bindir + "/tally"
            with open(script, "w") as f:
                f.write(text)
            with open(bindir + "/VERSION", "w") as f:
                f.write("1.2.3\n")
            with open(bindir + "/checksums.txt", "w") as f:
                f.write(hashlib.sha256(BINARY.encode()).hexdigest() + "  tally_1.2.3_darwin_arm64\n")
            for tool in TOOLS + (("shasum",) if shutil.which("shasum") else ("sha256sum",)):
                os.symlink(shutil.which(tool), tools + "/" + tool)
            for tool, body in (("curl", CURL), ("uname", "#!/bin/sh\necho Darwin arm64\n")):
                with open(tools + "/" + tool, "w") as f:
                    f.write(body)
                os.chmod(tools + "/" + tool, 0o755)
            # Each process of the hook holds the write end of this pipe, and no process writes to it.
            ended, held = os.pipe()
            try:
                hook = subprocess.Popen([shell, script, "hook", "SessionStart"], env={"HOME": home, "PATH": tools}, cwd=home,
                                        stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
                                        start_new_session=True, pass_fds=(held,))
            finally:
                os.close(held)
            try:
                hook.wait(timeout=60)
            except subprocess.TimeoutExpired:
                hangs += 1
                print("%s run %d: HANG: the hook did not come back in one minute" % (name, run), flush=True)
                continue
            lock = home + "/.local/state/tally/bin/1.2.3.lock"
            place = home + "/.local/state/tally/bin/1.2.3"
            end = time.time() + 30
            while not os.path.exists(home + "/curl-calls") and time.time() < end:
                time.sleep(0.01)
            if not os.path.exists(home + "/curl-calls"):
                no_runs += 1
                print("%s run %d: NO RUN: curl was not called in 30 seconds" % (name, run), flush=True)
                continue

            def new_files():
                return [n for n in (os.listdir(place) if os.path.isdir(place) else []) if n.startswith(".tally.")]

            try:
                os.killpg(hook.pid, signal.SIGTERM)
            except ProcessLookupError:
                gone += 1
                print("%s run %d: GONE: no process group at the signal, so no signal went to the download" % (name, run), flush=True)
                continue
            # The end of the pipe is the end of the last process. Two minutes only catch a hang.
            if not at_end(ended, 120):
                hangs += 1
                print("%s run %d: HANG: a process of the hook is left two minutes after the signal" % (name, run), flush=True)
                continue
            if os.path.isdir(lock) or new_files():
                faults += 1
                end_of_trace = ""
                if os.path.exists(home + "/trace"):
                    with open(home + "/trace") as f:
                        end_of_trace = f.read()[-1200:]
                print("%s run %d: FAULT: the new files %s, the lock %s\n%s" % (name, run, new_files(), os.path.isdir(lock), end_of_trace), flush=True)
        finally:
            # What is left of the hook, when the pipe says that a process is left: the stand-in for curl is a
            # long `sleep`. A group that the pipe shows as ended gets no KILL. A small window stays: the last
            # process can end between this read and the signal, and its group's number can be another group's.
            if hook is not None and not at_end(ended, 0):
                try:
                    os.killpg(hook.pid, signal.SIGKILL)
                except (ProcessLookupError, PermissionError):
                    pass
                at_end(ended, 60)
            if hook is not None:
                try:
                    hook.wait(timeout=60)
                except subprocess.TimeoutExpired:
                    pass
            if ended is not None:
                os.close(ended)
            shutil.rmtree(root, ignore_errors=True)
    print("RESULT %s %d %d %d %d %d" % (shell, runs, faults, no_runs, hangs, gone), flush=True)


def main():
    if len(sys.argv) > 1 and sys.argv[1] == "--worker":
        worker(sys.argv[2], sys.argv[3], int(sys.argv[4]), sys.argv[5], sys.argv[6] == "trace")
        return
    args = sys.argv[1:]
    trace = "trace" in args
    args = [a for a in args if a != "trace"]
    runs = int(args[0]) if len(args) > 0 else 40
    workers = int(args[1]) if len(args) > 1 else 8
    launcher = os.path.abspath(args[2]) if len(args) > 2 else os.path.join(REPO, "plugin", "bin", "tally")
    started = []
    for n in range(workers):
        for shell in shells():
            started.append(subprocess.Popen([sys.executable, os.path.abspath(__file__), "--worker", launcher, shell, str(runs),
                                             "%s-%d" % (os.path.basename(shell), n), "trace" if trace else "plain"],
                                            stdout=subprocess.PIPE, text=True))
    totals = {}
    broken = 0
    for process in started:
        out, _ = process.communicate()
        if process.returncode != 0 or "RESULT " not in out:
            broken += 1
        for line in out.splitlines():
            if line.startswith("RESULT "):
                total = totals.setdefault(line.split()[1], [0, 0, 0, 0, 0])
                for i, count in enumerate(line.split()[2:]):
                    total[i] += int(count)
            else:
                print(line)
    for shell, (ran, faults, no_runs, hangs, gone) in sorted(totals.items()):
        print("%s: %d runs, a fault in %d%s%s%s%s" % (shell, ran - no_runs - hangs - gone, faults, ", with the trace" if trace else "",
                                                     "; %d more were no runs" % no_runs if no_runs else "",
                                                     "; %d more were hangs" % hangs if hangs else "",
                                                     "; %d more had no group at the signal" % gone if gone else ""))
    if broken:
        print("%d of the %d workers did not end their runs: the counts are not whole" % (broken, len(started)))
    sys.exit(1 if broken or any(any(total[1:]) for total in totals.values()) else 0)


if __name__ == "__main__":
    main()
