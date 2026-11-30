# The review's own checks

A review of a step is more than the builder's list run again. These are the checks that the owner's
reviewing session wrote for the steps 11 to 13 and 9a, on 2026-11-28, and that Frank's reviewing session
wrote for Step 5a that same day (the section at the end), kept here so that a later review can run them
again or copy from them. They are no part of the gate, and no step's "Done when" names them.

Each takes a built command: `go build -o <a file outside the repository> ./cmd/tally`. Never give them
`plugin/bin/tally`.

| Script | What it does | What it touches |
| --- | --- | --- |
| `two-boards.py <tally> <a work directory>` | Step 11. Drives the command through its hooks, in a `HOME` of its own, with stand-ins for `brigade` that give two ids for one number, a bad id, an empty id and "not found". Prints the rows, and whether the rows add up to the files. | Only the work directory. |
| `groups-on-the-real-board.py <tally>` | Step 12, and since 2026-11-28 by Step 13's blocks. Writes two session files of its own, asks the real `brigade` for the board, works the groups out a second time, and compares them with Tally's for `--by roadmap` and `--by tag`: the blocks that have rows, that every other block is the board's own roadmap item or tag, and the order. | **Tally's own directory, `~/.local/state/tally`.** It refuses to run when that directory holds a session file. At its end it removes the files it made, and the directory only when nothing else is in it: since Step 5a the developer's pointer and the release's binaries are there too. Run it inside a session of a team with a board. |
| `hostile-words-and-no-board.py <tally> <a work directory>` | Step 12. A stand-in board with a hostile title and hostile tags; five ways for a board not to be there, one of them a call that never ends (ten seconds); seven usage errors. | Only the work directory. |
| `counts-on-the-real-board.py <tally>` | Step 13. Works the board's counts out a second time from the real `brigade`'s three answers and compares them with Tally's for every roadmap item and every tag. | Tally's own directory, as the second script. |
| `readall/main.go` | Step 9a, and any step that touches `internal/reader`. Reads every transcript under a `projects` folder with this tree's reader, from nothing, and prints one line of counts for each, with a hash of the path and never the path. Run it in two trees (`git archive <commit> \| tar -x -C <a directory>`, with this file copied in) and compare the two outputs with `cmp`. | Reads the member's own transcripts. Prints counts alone. |

The live checks in a real terminal are E2's
[`terminal.py`](../experiments/E2-waits-forks-and-turned-back-stops/terminal.py). It removes nothing: after
it, remove its two sessions' files in Tally's directory and their transcripts, by their ids.

## Step 5a: the launcher

In `step-5a/`. They run the launcher of this checkout, `plugin/bin/tally`, as `<a shell> <the script>` in a copy
of `plugin/bin` that has a stand-in release, the version `9.9.9`, with a stand-in for `curl`. No request
leaves the machine, and nothing is written in Tally's own directory: each check has a `HOME` of its own
inside the work directory. They remove no file: give each run a new work directory, or new names.

| Script | What it does | What it touches |
| --- | --- | --- |
| `setup.sh <a new work directory>` | Builds the command two times (with the version `9.9.9`, and a developer's build), copies `plugin/bin` with a `VERSION` and a `checksums.txt` of its own, and writes the stand-in for `curl`. Run it first. | Only the work directory. |
| `cold.sh <work directory> <shell> <a new name>` | A cold `hook SessionStart` with its stdout through a pipe, while the stand-in for `curl` takes three seconds: the time, the bytes, what is in the binary's directory at once and four seconds later, the modes, the call to `curl`, and what still runs. macOS (`stat -f`). | Only the work directory. |
| `more.sh <work directory> <shell> <a new tag>` | The start line against the binary's own; TERM and KILL to a download, and what a hook and a command do after; a file that does not match; a `curl` that fails; no `HOME`; a `HOME` with a space; symbolic links; the developer's pointer. Run one shell at a time. | The work directory. It ends the processes that it started. |
| `linux-host.sh <work directory>` with `linux.sh` | The same cases in a Debian container (dash, the GNU tools) and in an Alpine container (busybox). Needs Docker. | The work directory and each container's `/tmp`. |
| `time20.py <work directory>` | 20 calls of `hook Stop` of the binary alone, through the launcher on a warm cache, and with the pointer; two runs. Run `cold.sh <work directory> /bin/sh home-sh` first: it uses that warm cache. | Only the work directory. |
| `mutate.py <this checkout> <a new directory> [<words>]` | Breaks one rule of the launcher at a time in a copy of the tree, and runs the launcher's tests on each. A line that says `NOT CAUGHT` is a rule that no test holds. With one string of words, it breaks only the rules whose names have that string, for example `"only TERM"`. It copies the commit at HEAD, so commit a change first. About fifteen minutes for all rules. A test that fails can leave a launcher and a `sleep 3600` (Step 5a.2's line 1). After a run, look with `pgrep -fl "sleep 3600"`. End such a pair by their ids. | Only the new directory. |
| `term-to-group.py <work directory> <shell> <a plugin bin directory> <runs> <a new tag> [load]` | Step 5a.1's line 5. Each run starts a cold `hook SessionStart` in a process group of its own, waits for the stand-in for `curl`, sends TERM to the group, and counts what stays: the lock, a new file, the whole binary, a process. With `load` it keeps two busy processes for each processor. The plugin bin directory is the work directory's `plugin/bin`, or a copy with a change. For a trace, the copy's background shell starts with `exec 2>>"$HOME/trace"; set -x`. The whole binary in its place is a correct end: a stand-in for `curl` that is a shell script does not always end at the signal. | Only the work directory: one home directory for each run. |
| `signal-in-tidy.sh <work directory> <shell> <a plugin bin directory> <a new tag> rm\|rmdir` | Step 5a.1's line 5, with no load and no chance: a stand-in sends TERM to the shell that called it, in the middle of `tidy`. With `rm` the signal comes before the lock is removed: the launcher of f32bec4 leaves the lock in each run. With `rmdir` it comes after: a launcher with change 2 alone calls `rmdir` more than one time, and with dash it can go on until it is stopped by hand. | Only the work directory. |
| `live.sh background\|limit <a new work directory>` | Two facts of Claude Code itself, with a plugin and a command of the script's own, and no Tally: that it does not wait for a `SessionStart` hook's background process, and what the Bash tool's time limit does to a command. One headless session on a small model each. | The work directory, and one transcript in Claude Code's own directory: remove it afterwards, by the id that the script prints. |

The age at which a lock is taken over is checked by hand: `mkdir` a directory, set its time with `touch`, and
run `find <it> -prune -mmin +10`, on macOS and in a Debian container.

## Steps 5c.1 and 5c.2: the release's scripts

In `step-5c/`. They run in copies of the tree, with the stand-ins of `cmd/tally/release_test.go` or with a
bare origin on the disk. No request leaves the machine, no tag is pushed to GitHub, and no workflow starts.
They remove no file: give each run a new work directory.

| Script | What it does | What it touches |
| --- | --- | --- |
| `break-rules.py <this checkout> <a new work directory> [<name> ...]` | Breaks one rule of the release's scripts at a time in a copy of the tree, and runs the tests of `cmd/tally` on each: 42 rules at the commit of Step 5c.2, four copies at a time. A line `NOT APPLIED` is a rule whose text the scripts no longer have: bring the rule up to the script. A line that says `EVERY TEST PASSES` is a rule that no test holds. With names, it breaks those rules alone. About thirty minutes for all rules. | Only the work directory. |
| `pin-with-no-tag.sh <a new work directory> <this checkout>` | `scripts/release-pin.sh` by itself, in a clone that does not have the release's tag, against a bare origin on the disk. Its `make push` is a stand-in with the chain of the real one, without `go vet` and the tests: the pull, `scripts/checksums-check.sh`, the commit and the push. | Only the work directory. |
| `second-signal.go.txt` | A test for a copy of the tree: a second signal in the middle of the trap's work of a release that is no dry run. A stand-in for git sends INT and HUP to the script's shell before `git checkout HEAD`. Its first lines say how to run it. | The tests' own temporary directories. |
| `dry-run-under-load.sh <a copy of the tree> <a new work directory> <processes> <count>` | Runs the dry run's signal test many times, in many processes at a time, and counts the cases that failed and what each left. | Only the work directory. |
| `signal-in-the-wait-for-ci.go.txt` | A test for a copy of the tree: a signal to the group alone, as Ctrl-C sends it, in the release's wait for `ci.yml`, 15 runs for each of two shells and two signals. It counts the STOPPED lines of each run. Its first lines say how to run it. | The tests' own temporary directories. |
