"""Review of Step 5a.1: does a TERM to the background download of a cold `hook SessionStart` leave the lock?

usage: term-to-group.py <the work directory that setup.sh made> <shell> <plugin bin directory> <runs> <tag> [load]
Each run starts the launcher in a process group of its own, waits for the stand-in for curl, sends TERM to the
group, waits until no process of the group is alive, and looks at what stays. With `load`, it keeps two busy
processes for each processor while it runs. It writes only inside the work directory and removes nothing: each
run gets a home directory of its own, named by the tag.
Its name is not `signal.py`: Python puts a script's directory first on its path, and a file of that name
there takes the place of Python's own `signal` module for every script beside it.
For a trace of the background shell, give it a copy of the launcher whose background shell starts with
`exec 2>>"$HOME/trace"; set -x`: each run's trace is then in its home directory.
"""
import glob, os, signal, subprocess, sys, time

W, shl, bindir, runs, tag = sys.argv[1], sys.argv[2], sys.argv[3], int(sys.argv[4]), sys.argv[5]
W = os.path.realpath(W)
load = len(sys.argv) > 6 and sys.argv[6] == "load"
busy = []
if load:
    for _ in range(2 * os.cpu_count()):
        busy.append(subprocess.Popen([sys.executable, "-I", "-c", "while True: pass"]))
    time.sleep(2)
payload = b'{"session_id":"s1","hook_event_name":"SessionStart","source":"startup"}'
lock_left = file_left = binary = alive = no_curl = refused = 0
try:
    for i in range(runs):
        home = os.path.join(W, "sig-%s-%d" % (tag, i))
        os.mkdir(home)
        log = home + ".curl.log"
        open(log, "w").close()
        env = {"HOME": home, "PATH": os.environ.get("REVIEW_STANDINS", W + "/standins") + ":/usr/bin:/bin","STANDIN_LOG": log, "CURL_SLEEP": "5",
               "CURL_FILE": W + "/real-tally"}
        p = subprocess.Popen([shl, os.path.join(bindir, "tally"), "hook", "SessionStart"], stdin=subprocess.PIPE,
                             stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, env=env, start_new_session=True)
        p.stdin.write(payload)
        p.stdin.close()
        end = time.time() + 10
        while os.path.getsize(log) == 0 and time.time() < end:
            time.sleep(0.005)
        if os.path.getsize(log) == 0:
            no_curl += 1
        try:
            os.killpg(p.pid, signal.SIGTERM)
        except ProcessLookupError:
            refused += 1
        p.wait()
        end = time.time() + 10
        gone = False
        while time.time() < end:
            # `pgrep -g` and not a signal 0: macOS refuses a signal to a group that holds only ended processes.
            if subprocess.run(["pgrep", "-g", str(p.pid)], capture_output=True).returncode == 1:
                gone = True
                break
            time.sleep(0.01)
        if not gone:
            alive += 1
        b = os.path.join(home, ".local", "state", "tally", "bin")
        if os.path.isdir(os.path.join(b, "9.9.9.lock")):
            lock_left += 1
        if glob.glob(os.path.join(b, "9.9.9", ".tally.*")):
            file_left += 1
        if os.path.exists(os.path.join(b, "9.9.9", "tally")):
            binary += 1
finally:
    for b in busy:
        b.kill()
print("%s %s: %d runs%s: the lock stayed in %d, a new file stayed in %d, the whole binary went into its place in %d, "
      "a process was alive after 10 s in %d, curl did not start in %d, the group took no signal in %d; "
      "load average %.1f"
      % (tag, shl, runs, " under load" if load else "", lock_left, file_left, binary, alive, no_curl, refused,
         os.getloadavg()[0]))
