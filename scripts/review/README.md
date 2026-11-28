# The review's own checks

A review of a step is more than the builder's list run again. These are the checks that the owner's
reviewing session wrote for the steps 11 to 13 and 9a, on 2026-11-28, kept here so that a later review can run
them again or copy from them. They are no part of the gate, and no step's "Done when" names them.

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
