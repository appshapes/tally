# 0013. Write a usage page, with tokens by hour and Claude Code's own cost

- **Status:** Accepted
- **Date:** 2026-12-28
- **Supersedes:** 0006 in part (that no cost of Claude Code's record is kept, and that a report makes no
  directory)

## Context

Tally printed its counts as lines in a terminal only. T3 Code, a desktop application for coding agents, has a
panel that shows tokens and cost by model and by hour. Work item 545 asks for the parts of that panel that
Tally's rules permit, on one page.

Two parts needed the owner's word. The rule "It keeps numbers that are added to" says that no start time, no
stop time and no span is kept, and a chart over time needs to know when a call was made. And ADR 0006 kept
nothing of the cost that Claude Code states at a session's end. Frank, the owner, ruled on both on 2026-12-28.

## Decision

`tally report --page` writes one HTML file, `report.html` in Tally's directory, and prints its path.

- **What it shows.** This machine's tokens, a table by model with each model's share, Claude Code's own cost, and
  the tokens of the last 24 hours and of the last 30 days.
- **Tokens by hour.** A session's file keeps the tokens of its calls as sums by clock hour, in UTC. The hour is
  that of the call's record. Such a sum names no work item and has no time spent. The rule in `invariants.md` gets
  one sentence for it.
- **Claude Code's own cost.** The kept total of ADR 0006 gets the record's cost for the whole session, in US
  dollars. A record that says `hasUnknownModelCost` gives no cost: its figure can be too low. The page says that
  the figure is Claude Code's, that it is for no work item, and how many sessions have none.
- **A page that is safe to open.** The file is private to the member. It has no script and loads nothing. Names
  from a transcript are escaped.
- **Nothing else changes.** `tally`, the other reports and their JSON print what they printed.

Point 48 of the plan has each rule.

## Alternatives considered

- **A sum for each day only.** It says less about when a member worked. It gives no chart of the last 24 hours,
  which the work item asks for. Frank did not choose it.
- **No sum over time.** The rule would keep its words, and the page would have no chart. Frank did not choose it.
- **Tokens only, with no cost.** Frank did not choose it: the rule "No price table" permits a cost that the
  harness states.
- **A cost from a price table.** The rule "No price table" forbids it.
- **The cost of each model, beside Tally's counts of it.** The cost covers some sessions only, and calls that
  Tally does not count. In one line with Tally's tokens it would look like the cost of those tokens. It lost.
- **Add a cost that Claude Code marks as incomplete.** The sum would be too low, and the page would not say so.
  Frank did not choose it.
- **Open the browser from the command.** Tally would start one more program. Frank did not choose it.
- **A page from a local server.** Tally runs no background process but its one fetch. It lost.
- **Read the old transcripts again for their hours.** Many are gone, and the page would hold a part with no word
  on what is missing. The page says how many tokens are in no hour. It lost.

## Evidence

The live checks of 2026-12-28, `scripts/experiments/step-16-live-checks/live.py`, on Claude Code 2.1.358 with Haiku
5.5:

- A session of one turn had the cost 0.00181. Resumed for a second turn, its newest record had 0.00211: the
  record holds the session from its first start.
- A session that ended with `/clear` had the cost 0.00277, and the session after it 0.00221. A cost does not go
  over a `/clear`. So the costs of session files can be added.
- For those three sessions the hours of each file were those of the transcript's timestamps, counted by the
  script. The page had the totals of `tally report --json` and the cost of the three records.

No record with `hasUnknownModelCost` `true` was seen. That such a cost is too low is an assumption from the name.

## Consequences

- A member sees their usage on one page, and in which hours their sessions worked. That also stands in the
  session files, which only the member can read.
- The hours and the cost begin with the release that carries this. Tokens from before are in the totals and in no
  hour.
- A Tally from before this change drops the hours and the cost of a session's file when it writes it. The counts
  stay right.
- `tally report --page` makes Tally's directory when it is not there. The other reports make none, as before.
- Claude Code's record is not documented. When its cost member changes, sessions have no cost, and the counting
  is as before.

## References

- Work item 545 on the Brigade Board, with Frank's decisions b48ec4ad, 4320e68b, 24063c05, cd88a792 and 20efe7be.
- The plan, `.context/plans/tally-plan.md`: section 4, point 48; section 8, point 15; Step 16.
- `docs/agent/repository/invariants.md`, "It keeps numbers that are added to" and "No price table".
- `internal/reader/reader.go`, `internal/state/state.go`, `cmd/tally/page.go` and `cmd/tally/page.html`.
