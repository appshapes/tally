# E4. What Claude Code's own total for a session holds

Work item 541, step 9a of [the plan](../../.context/plans/tally-plan.md). Run on 2026-11-28 by the owner's
session `reviewer-session-usage-rjae`, before the step's text was written. The owner ruled that day that a
report shows Claude Code's own total for a session beside what Tally counted. The total is in the record of
type `cost-state` that Claude Code appends to a session's transcript at its end (E1). This asks what the
record holds when a session is resumed, forked or cleared, and whether a hook of Tally sees it.

- **On:** Claude Code 2.1.332, macOS, Sonnet 5.5.
- **Headless:** four sessions in one empty working directory, with the outer session's `CLAUDE*` variables
  stripped and no plugin of this repository: a new session, the same session resumed, resumed again, and
  resumed with `--fork-session`. One turn each. The driver is
  [`run.py`](../../scripts/experiments/E4-what-claude-codes-own-total-holds/run.py).
- **In a terminal:** E2's [`terminal.py`](../../scripts/experiments/E2-waits-forks-and-turned-back-stops/terminal.py),
  with Tally's plugin of commit 9a6dbbb: one session of four turns that ends with `/clear`, and the session
  after it, of one turn, that ends with `/exit`. Their records were read with
  [`read.py`](../../scripts/experiments/E4-what-claude-codes-own-total-holds/read.py).
- **By hand** below means: the model calls that the transcript itself shows, a message id one time, added
  apart from Tally.
- The sessions' transcripts and Tally's files for them were removed afterwards, by their ids.

## The answers

| # | Question | Answer | What showed it |
| --- | --- | --- | --- |
| 1 | What does a record hold? | `type`, `sessionId`, `startTime`, `modelUsage`, `totalCostUSD`, `hasUnknownModelCost`, `totalAPIDuration`, `totalAPIDurationWithoutRetries`, `totalToolDuration`, `totalDuration`, `totalLinesAdded`, `totalLinesRemoved`. It has **no `timestamp`**. For each model, `modelUsage` has `inputTokens`, `outputTokens`, `cacheReadInputTokens`, `cacheCreationInputTokens`, `cacheCreationEphemeral5mInputTokens`, `cacheCreationEphemeral1hInputTokens`, `thinkingTokens`, `webSearchRequests`, `costUSD`. | Seven records of four sessions. |
| 2 | Is `cacheCreationInputTokens` one more number? | No: it is the two ephemeral members added. | 14,469 in the transcript's one call, and 14,469 in the record, with 14,469 again in the ephemeral members. |
| 3 | Whose session does a record name? | Its own, always. A forked session's record names the fork, and has the `startTime` of the session it was forked from. | `sessionId` of all seven. |
| 4 | Over a resume: this run's tokens, or the session's? | **The session's, from its first start.** Each end appends one more record, and each holds all before it. | Three records after three runs: output 4, 8, 12; cache read 11,836, 38,141, 64,462. By hand, over all calls before each: the same numbers. |
| 5 | A forked session? | **Its record holds the tokens of the session it was forked from, and its own.** The records of that session are not copied into the fork's transcript; its messages are. | The fork's one record: output 16, cache read 90,801, which is the three runs before and its own turn. |
| 6 | After `/clear`? | **The new session's record starts at nothing.** | The session after the clear: output 18 and cache read 26,952, of its one turn; the session before it had 1,078 and 456,277. |
| 7 | Is the record there when the `SessionEnd` hook runs? | **At `/exit`, yes. At `/clear`, no:** it is appended after the hook has run. | Tally's hook at the clear had read up to byte 459,863 of the transcript; the record stands at bytes 460,165 to 461,027, on the last line. At `/exit` the hook had read the whole file, both records in it. |
| 8 | One record at an end? | At a headless end, one. At `/exit` in a terminal, two, with the same tokens and a record of type `file-history-snapshot` between them. | Lines 49 and 51 of that transcript. |
| 9 | How much is not in a transcript? | In the four headless turns, nothing: the record and the count by hand are equal in all four kinds. In the terminal session with an interrupted reply and a dialog closed with Esc: the transcript has 328 of the record's 1,078 output tokens, 312,183 of its 456,277 cache reads, 22 of its 3,920 input tokens and 23,693 of its 23,730 cache writes. | The two counts side by side. Tally's own counts for that session were the count by hand, to the token. |
| 10 | Under which model are Claude Code's own calls? | Under the small model's own name, `claude-haiku-5-5`, beside the session's model. No record of the transcript names it. | The `modelUsage` of both terminal sessions. |

## What follows for Tally

- The newest record of a session's transcript is the session's total, also after a resume: no difference
  from a record before is to be taken. (The plan said until now that it had to be.)
- A forked session's record cannot be set beside what Tally counted for it: it holds another session's
  tokens too, and nothing in the fork's transcript says how many. The same holds for every session that
  Tally did not count from its start.
- A session that ends with `/clear` gets its record after the last hook that Tally has for it. So Tally has
  to read such a transcript once more, later.
- Two records at one end are no fault: the newest one is taken.

## Not measured

A session that a signal ends (E1: no record). A compaction (E2, case N: its calls are in the record and not
in the transcript). Whether `thinkingTokens` are part of `outputTokens`. A session in the desktop app or in
an editor. Another version of Claude Code: the record is not documented and can change with any release.
