# 0011. Read the ended roadmap items too for a report in groups

- **Status:** Accepted
- **Date:** 2026-12-27
- **Supersedes:** 0004 in part (what Tally asks of Brigade for a report by roadmap item, and what it reads of the
  answers) and 0005 in part (that the board's counts take no further call)

## Context

`tally report --by roadmap` puts the time and the tokens of a member's work items in one block for each roadmap
item of the team's board, with the board's own counts. Tally makes three calls to Brigade for it, and ADR 0004
says what it reads of the answers, "and nothing else". Of the roadmap's answer it read the list `roadmap`, which
has only the roadmap items that did not end. Brigade gives the others in a second list of the same answer,
`ended`.

So a finished roadmap item printed with no title, and time that was counted on the roadmap item itself stood in
the block `not on this board`. A closed one had no block at all, because the two listings of work items leave out
the number of a closed roadmap item. Its work items stood in `under no roadmap item`. Brigade decided on purpose
that such work reads as under none (its ADR 0027). A release of Tally closes its finished roadmap items (ADR
0009), so the time spent on a goal left the goal's block at the moment the goal was reached.

The missing title was seen on 2026-12-27, before Tally's first release (row T-79 of the execution log). After the
release the four roadmap items of Tally were closed, and Frank, the owner of Tally, had a work item added for the
title (work item 672). The work on it showed the missing blocks.

## Decision

1. **Tally also reads the list `ended`** of the roadmap's answer: of each entry its `number`, `id` and `title`.
   An answer with no such list is a board where nothing ended.
2. **By roadmap item, Tally asks for the page of each ended roadmap item**, `brigade work-item show <number>
   --json`, one call after the other. It reads the `id` of each work item in `carries`, and nothing else. By tag
   it does not ask.
3. **An ended roadmap item has a block as every other one has**: its title, its own row, the work items under it
   and the board's counts. It stands after the blocks of the roadmap's order, by number. It is never counted as
   a work item.
4. **When one of these calls gives no answer, there is no board** for this report. The command prints the plain
   rows and says that the groups are missing.

## Alternatives considered

- **Read the titles alone, and ask Brigade's owner to name a closed roadmap item in the listings.** The report
  stays as fast as it was. The blocks of closed roadmap items wait for a change in another product. Frank turned
  it down.
- **Read the titles alone, and keep the missing blocks as a known limit.** Frank turned it down.
- **Ask `brigade work-item show` for each closed work item**, which names its roadmap item. That is 263 calls on
  the board of this day, and there are 13 ended roadmap items.
- **Go on when one page gives no answer.** The work under that roadmap item would stand in `under no roadmap
  item`, and nothing would say that this is wrong.

## Evidence

On 2026-12-27, with Brigade 0.67.0 on the board of team appshapes (263 closed work items, 15 roadmap items and 13
ended ones), on Frank's Mac:

- Tally 0.1.0 printed `roadmap 513` and `roadmap 514` with no title, and no block for the other 11 ended roadmap
  items, 655 to 658 of Tally among them. The new build printed all 13, each with its title and its counts. 40
  work items left `under no roadmap item`, which are the 40 under those 11.
- `scripts/review/counts-on-the-real-board.py` works the counts out a second time. A copy of it that writes no
  session file found the same counts as Tally for all 29 blocks that have counts.
- One page took between 0.21 and 0.25 seconds. The whole report took 3.9 seconds, and 0.7 seconds with 0.1.0. One
  run of each.

## Consequences

- The time spent on a goal stays readable under the goal's title after the goal is reached and closed.
- The report by roadmap item takes about 0.2 seconds more for each roadmap item that ends, and the number only
  grows. When that is too slow, ask Brigade's owner for the number of a closed roadmap item in the listings.
- Tally now needs two things more of Brigade to stay as they are: `ended` in `roadmap --json`, and `carries` in
  `work-item show <number> --json`.

## References

Work item 672, with Frank's decision cc46545c. The rules are in [the plan](../../.context/plans/tally-plan.md),
section 4, points 34, 43 and 45. The tests are `TestRoadmapItemThatEnded` and `TestReportByRoadmapItem` in
`cmd/tally/by_test.go`. ADR 0004, ADR 0005, ADR 0009. Brigade's ADR 0027, "Keep the roadmap as work items of
another kind, in one order".
