# 0004. Read the board's listing and roadmap for a report in groups

- **Status:** Accepted; superseded in part by 0005, 0006 and 0011
- **Date:** 2026-11-28
- **Supersedes:** none

## Context

Tally keeps, for each work item, the time and the tokens that a member's sessions added to it. Until this
decision it asked Brigade one thing: `brigade work-item show <number> --json`, when the model runs `tally on`,
to learn that the number is a work item of the board and to keep its id (ADR 0001, and the plan's point 32).

Frank asked on 2026-11-28 for the same numbers by roadmap item, by project and by model. A team of the
Brigade Board marks a project with a tag. Tally has every number that such a report needs: what is missing is
which roadmap item a work item is under, and which tags it has. Only the board knows that, and the board is
Brigade's.

What Tally asks of Brigade is the owner's to decide (`docs/agent/repository/conventions.md`). The owner
ruled on work item 540 on 2026-11-28, on the proposal "A: the report by roadmap item, tag and model; then C:
the board's counts in the same report". His words: "A then C, but if there are Brigade changes then pause
and discuss, otherwise continue." This record is for "A". The released command line of Brigade gives what it
needs, so nothing in Brigade changes.

## Decision

`tally report --by roadmap` and `tally report --by tag` read the board, and `tally report --by model` does
not. The counting and the session files do not change: a report in groups puts the rows of `tally report`
into blocks.

- **What Tally asks**, one call after the other: `brigade work-item list --all --json` (the open work
  items), `brigade work-item list --closed --json` (the closed ones) and `brigade roadmap --json` (the
  roadmap items, in the roadmap's order). Each call is made as the call of `tally on` is: an argument array
  and no shell, the variables `HOME`, `PATH`, `CLAUDE_PID` and `CLAUDE_CONFIG_DIR` and no other, ten seconds,
  a process group of its own that is killed when the wait is over, and at most 8 MiB of the answer. One
  function makes every call to `brigade`.
- **What Tally reads of the answers**, and nothing else: of a work item its `number`, `id`, `tags` and
  `roadmap`; of a roadmap item its `number`, `id` and `title`. A work item's title is never read.
- **A title and a tag are a teammate's words, and a model reads the report.** They are printed only cleaned:
  white space made one space, control and format characters taken out, a `"` made `'`, and cut at 80 and at
  40 characters.
- **No board, no failure.** When `brigade` is not on PATH, or one answer is not JSON with `"ok": true` and its
  list, the command prints what `tally report` prints, says on stderr
  `tally: brigade gave no board; the groups are missing`, and exits 0.
- **Nothing is kept.** What the board says is used for the one report and is written nowhere.

The limits, which the report cannot remove:

- **The board is the one of the session's team.** `brigade` gives the board of the session that runs the
  command, which is the team of the directory the session started in, whatever the directory of the command.
  Outside a session there is no board, so the groups need a session.
- **A row with no id is matched by its number.** A row with an id is of this board when a work item or a
  roadmap item of the board has that id. A row with no id is of this board when one of them has its number,
  so on a machine with the boards of two teams such a row can be in the wrong block. Every other row is in
  the block `not on this board`.
- **The groups are today's.** A title, a tag and a roadmap item are what the board says when the report
  runs, not what it said when the work was done.

## Alternatives considered

- **Keep the tags and the roadmap item in the session's file, at `tally on`.** The file would then hold a
  copy of the board that goes out of date, and every sum from before this decision would have none. It also
  changes what Tally keeps, which the owner's ruling did not ask for. It lost.
- **Ask `brigade work-item show` one time for each row.** It gives a work item's roadmap item as an id, so a
  fourth call for the roadmap is still needed, and a member with 200 rows would start 200 processes. Three
  calls give the whole board in under two seconds. It lost.
- **Read the board's folder directly.** The folder's form is Brigade's own and can change with any release.
  Tally uses what the released command line gives (ADR 0001). It lost.
- **Fail when there is no board.** A report that prints nothing is worse than the plain report with one
  line that says why the groups are missing. It lost.

## Evidence

Measured on 2026-11-28 with Brigade 0.62.0 on the board of team appshapes, by Frank's session
`frank-brigade-board-collab` (`scripts/experiments/step-12-live-checks/live.py`):

- The three answers are 56, 41 and 23 KB for 168 open work items, 116 closed ones and 18 roadmap items.
  The three calls took 0.77 and 1.01 seconds together in two runs. A roadmap item is in neither listing.
- Ten rows of different kinds (open and closed, with and with no roadmap item, with no tag and with three
  tags, one roadmap item) were checked against `brigade work-item show`: 10 of 10 are in the block of the
  board's roadmap item and in the blocks of the board's tags.
- From an empty directory inside a session of team appshapes, `brigade` gave the appshapes board. A session
  that started in a directory with no team got no board. With every `CLAUDE` variable taken out, as a
  member's terminal has it, `brigade work-item list` answered `"ok": false` with the code `config`: it finds
  its session through `CLAUDE_PID`. The owner's reviewing session saw the same on its machine.

## Consequences

- Tally now needs three more commands of Brigade to stay as they are: `work-item list --all --json`,
  `work-item list --closed --json` and `roadmap --json`, with the members named above. When one of them
  changes, the report by roadmap item and by tag falls back to the plain report, and says so.
- A member sees where the time and the tokens went for a roadmap item and for a tag, with no new number
  kept and nothing sent anywhere.
- A work item with two tags is in two blocks, so the tag blocks do not add up to the total. The report says
  so when it happens.
- The board's counts in the same report (the owner's "C") are a later step with a decision of its own,
  because those numbers are not a session's.

## References

- Work item 540 on the Brigade Board: the proposal, the owner's ruling and the landing comments.
- The plan, `.context/plans/tally-plan.md`: section 4, point 34, and Step 12.
- `cmd/tally/by.go`, and `cmd/tally/main.go` for the one function that calls `brigade`.
- ADR 0001, which says that Tally uses what Brigade's released command line gives.
