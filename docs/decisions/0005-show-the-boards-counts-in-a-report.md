# 0005. Show the board's counts in a report, marked as the board's

- **Status:** Accepted; superseded in part by 0011
- **Date:** 2026-11-28
- **Supersedes:** 0004 in part: Tally now also reads a work item's `created_at`, and a block needs no row

## Context

Tally keeps, for each work item, the time and the tokens that a member's sessions added to it on one
machine. Since ADR 0004 the report puts those rows in groups, by roadmap item and by tag. The groups come
from the board of the session's team.

Frank asked on 2026-11-28 for more than a member's own numbers: how much work a roadmap item and a project
have. The board knows that, and the three answers that ADR 0004 already reads hold it. Those numbers are of
another kind: they are the board's, for all members, and no session of this machine measured them.

Two things were the owner's to decide, and he ruled on both on work item 540 on 2026-11-28.

- **If the report shows them.** The proposal was "A: the report by roadmap item, tag and model; then C: the
  board's counts in the same report". His words, in a Slack direct message that the team's Slack gateway
  passed on: "A then C, but if there are Brigade changes then pause and discuss, otherwise continue." This
  record is for "C".
- **One sentence of the rules.** `docs/agent/repository/invariants.md` said: "Every count comes from the
  harness's own records." A count of the board's work items comes from Brigade's listing. He was asked what
  happens to the sentence, and he chose "Amend the sentence". It becomes, word for word: "Every count of time
  and tokens comes from the harness's own records. A report may also show how many work items the board has,
  taken from `brigade` as released and marked as the board's." The comment of 2026-11-28, 15:04 UTC, on work
  item 540 has the question and his choice.

## Decision

`tally report --by roadmap` and `tally report --by tag` show the board's counts, each on a line of its own
that begins `on the board`. The sentence of the rules is amended as the owner ruled, in the same change.

- **What is counted**, for a set of the board's work items: how many there are, how many are open, how many
  are closed, and how many were created in the last 30 days. The number 30 is fixed.
- **From which answers.** The three answers of ADR 0004 and no call more. A work item of
  `brigade work-item list --all --json` is open, and one of `brigade work-item list --closed --json` is
  closed. One member more is read of each work item: `created_at`, a time as RFC 3339 text. A work item
  counts as created in the last 30 days when that time is not more than 30 times 24 hours before the
  command's clock. A `created_at` that is no such time, or is not there, counts as a work item, open or
  closed, and not as created.
- **For which sets.** A roadmap item: the work items under it, and never the roadmap item itself. A tag: the
  work items that have it. `under no roadmap item` and `no tag`: the work items that have none. The blocks
  `roadmap items`, `not on this board` and `no work item` have no counts.
- **Every roadmap item and every tag of the board has a block**, also when this machine counted nothing for
  it. Such a block says `nothing counted` and has the board's counts. A roadmap item whose number is not
  over 0 has no block.
- **The two kinds of number stay apart.** The second line of the report says:
  `time and tokens are this machine's; the lines "on the board" count the board's work items, for all members`.
  No line adds a count of the board to a number of this machine. In the JSON a group that has counts has the
  member `on_board`, and no other member holds a number of the board.
- **A tag's name stands in double quotes** in a block's header, as a roadmap item's title does. A tag that a
  teammate named like the end of a header then cannot be read as a count.
- **Nothing is kept, and nothing of Brigade changes.** The counts are worked out for the one report and are
  written nowhere. With no board the command prints the plain report and one line on stderr, as ADR 0004
  says.

## Alternatives considered

- **Leave the sentence and show the counts.** The rule file would then say a thing that the report does not
  hold. The owner chose to amend the sentence. It lost.
- **A command of its own for the board's counts.** It keeps the two kinds of number in two places. But a
  member who asks "where did my time go for this roadmap item" also wants to see how large that roadmap item
  is, and Brigade already shows the board. The proposal that the owner ruled on puts them in one report. It
  lost.
- **Take the open and the closed number from `brigade roadmap --json`.** It gives a `total` and a `finished`
  for a roadmap item, and nothing for a tag. Its `finished` is not the number of closed work items: on 7 of
  the 18 roadmap items of the measured board the two differ. One rule for a roadmap item and a tag is
  simpler. It lost; the live check compares Tally's number with that `total`.
- **The days a work item was in each list, and the date it was closed.** Brigade gives a work item's history
  only as sentences, and Tally reads no fact out of a sentence. They are not in it.
- **An option for the number of days.** Nobody asked for another number. A fixed number needs no option and
  no rule for a wrong one. It lost.

## Evidence

Measured on 2026-11-28 with Brigade 0.62.0 on the board of team appshapes, by Frank's session
`frank-brigade-board-collab` (`scripts/experiments/step-13-live-checks/live.py`):

- For each of the 18 roadmap items, Tally's "work items" is the `total` that `brigade roadmap --json` gives:
  18 of 18. The first three are 11, 6 and 3. The blocks are in the roadmap's order.
- For the tags `brigade` and `server`, Tally's counts are those of
  `brigade work-item list --tag <tag> --all --json` and of the same with `--closed`: 30 open and 96 closed,
  and 12 open and 22 closed. The driver worked out "created in the last 30 days" a second time from the
  `created_at` of those items: 124 of 126 and 33 of 34, as Tally says. An earlier run compared the open
  and the closed numbers of the tags `tally` and `cavalry`: the same.
- Each of the 288 work items of the two listings has a `created_at`, a text such as
  `2026-11-15T15:57:37.232987Z`. The oldest is of 2026-10-06. No id is in both listings.
- The exact limit of the 30 days (a work item of exactly 30 times 24 hours counts, one second earlier does
  not) is held by a test with a clock that the test sets, `TestCreatedInTheLast30Days`, and not by the live
  check.

## Consequences

- Tally now needs one member more of Brigade's listing to stay as it is: `created_at`. When it changes, the
  count of created work items goes to 0, and the other counts stay right.
- A member sees the size of a roadmap item and of a project beside the member's own time and tokens.
- The report is longer: a board with 18 roadmap items prints 18 blocks, also on a machine that counted
  nothing.
- The counts are today's, as the groups are: what the board says when the report runs.
- The open work items are read first. A work item that is closed between the two listing calls is in both
  answers, and the report counts it two times. One that is opened again between them is in neither, and the
  report does not count it. The next report is right.
- A `created_at` is read with Go's `time.Parse`, which takes some texts that RFC 3339 does not allow, such as
  an hour of one digit. Brigade writes no such text.
- One sentence of `invariants.md` is the owner's amended one. A report must mark every number of the board as
  the board's.

## References

- Work item 540 on the Brigade Board: the proposal, the owner's two rulings (the comments of 2026-11-28) and
  the landing comments.
- The plan, `.context/plans/tally-plan.md`: section 4, point 43; section 8, point 6; and Step 13.
- `docs/agent/repository/invariants.md`, "It measures; the model does not estimate."
- `cmd/tally/by.go`.
- ADR 0004, which says how Tally reads the board and what it does with no board.
