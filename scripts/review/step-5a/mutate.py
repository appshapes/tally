"""Review of Step 5a: break one rule of the launcher at a time, in a copy of the tree, and run its tests.

usage: mutate.py <the review clone> <a new directory for the copy>
It writes only inside the copy. A mutation that the tests pass is one that no test holds.
"""
import os, subprocess, sys

repo, copy = sys.argv[1], sys.argv[2]
os.makedirs(copy)
tar = subprocess.run(["git", "-C", repo, "archive", "HEAD"], capture_output=True, check=True).stdout
subprocess.run(["tar", "-x", "-C", copy], input=tar, check=True)
path = os.path.join(copy, "plugin", "bin", "tally")
orig = open(path).read()

M = [
    ("curl without -q", "curl -q -fsSL", "curl -fsSL"),
    ("the background download keeps the hook's streams", ") </dev/null >/dev/null 2>&1 &", ") &"),
    ("a pointer that is a symbolic link is taken", ' && [ ! -L "$pointer" ]', ""),
    ("the new file has mode 0755", 'chmod 0700 "$tmp"', 'chmod 0755 "$tmp"'),
    ("a file a killed download left stays", '  rm -f "$place"/.tally.* 2>/dev/null\n', ""),
    ("no check of the checksum", '[ "$(sha256 "$tmp")" = "$expected" ] || return 2', ":"),
    ("a lock is taken over after 100 minutes", "-mmin +10 ", "-mmin +100 "),
    ("a lock is taken over after 1 minute", "-mmin +10 ", "-mmin +1 "),
    ("no start line when another download runs", '      # Another download runs.\n      printf \'%s\\n\' "$start_line"\n', "      :\n"),
    ("no signal trap in the background download", "        trap 'exit 1' HUP INT TERM\n", ""),
    ("no signal trap in a command", "trap 'tidy' EXIT\ntrap 'exit 1' HUP INT TERM\n", "trap 'tidy' EXIT\n"),
    ("a VERSION of two lines is taken", '[ -z "$more" ] || version=\n', ""),
    ("the binary that came in the moment is not run by the hook", '      exec "$target" "$@"\n    elif [ -d "$lock" ]', '      :\n    elif [ -d "$lock" ]'),
    ("a command waits 13 seconds", '"$waited" -lt 130', '"$waited" -lt 13'),
    ("a hook that cannot go on exits 1", '[ "$hook" = 1 ] && exit 0', '[ "$hook" = 1 ] && exit 1'),
    ("0.0.0 is a version", "|0.0.0) stop", ") stop"),
    ("a second cold command fetches again: no recheck under the lock", '    if [ -f "$target" ] && [ -x "$target" ]; then break; fi\n    fetch', "    fetch"),
    ("the lock is not given back after a download", '  [ "$held" = 1 ] && rmdir "$lock" 2>/dev/null\n', ""),
    ("a waiting command does not try the lock again", "  sleep 1\n  waited=$((waited + 1))\ndone",
     "  sleep 1\n  waited=$((waited + 1))\n  while [ ! -x \"$target\" ] && [ \"$waited\" -lt 130 ]; do sleep 1; waited=$((waited + 1)); done\ndone"),
]
run = "Launcher|Hook|Cold|Command|Signal|TwoCommands|PluginBin"
for name, old, new in M:
    assert orig.count(old) == 1, (name, orig.count(old))
    open(path, "w").write(orig.replace(old, new))
    p = subprocess.run(["go", "test", "./cmd/tally", "-run", run, "-count=1"], cwd=copy, capture_output=True, text=True)
    failed = [ln.split()[2] for ln in p.stdout.splitlines() if ln.startswith("--- FAIL")]
    print("%-68s %s" % (name, "caught by " + ", ".join(sorted(set(failed))) if p.returncode else "NOT CAUGHT"), flush=True)
open(path, "w").write(orig)
p = subprocess.run(["go", "test", "./cmd/tally", "-run", run, "-count=1"], cwd=copy, capture_output=True, text=True)
print("the launcher as it is:", "passes" if p.returncode == 0 else "FAILS")
