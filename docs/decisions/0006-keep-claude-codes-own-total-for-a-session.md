# 0006. Keep Claude Code's own total for a session, and show it beside the counts

- **Status:** Accepted; superseded in part by 0013
- **Date:** 2026-11-28
- **Supersedes:** none
- **Corrected:** 2026-11-28: the line above said "none", and that was wrong. This record supersedes ADR 0004
  in part. ADR 0004 says that with no board a report in groups "prints what `tally report` prints". Since
  this record `tally report` also prints Claude Code's own total, and a report in groups prints nothing of
  it: with no board it prints the rows of `tally report` and its last line.

## Context

Tally counts the model calls that a session's transcript shows. Claude Code also makes calls that leave no
record there: its own calls on a small model, a compaction's call, and a request whose answer was not kept.
Measured on 2026-11-27 on nine sessions, the transcripts held 95.1 percent of the output tokens that Claude
Code itself reports at a session's end, and 9 percent in one session that was compacted four times in one
turn. A report ends with a line that says such calls are left out. It does not say how much they are.

Claude Code appends a record of the type `cost-state` to a session's transcript at the session's end, with
its own token counts for the session, by model. Experiment E4 measured what that record holds over a
resume, a fork and a clear.

Two things were the owner's to decide, and he ruled on both on work item 541 on 2026-11-28.

- **What Tally does about the calls it cannot see.** The recommended way was "Show Claude Code's total too":
  Tally keeps the total that Claude Code writes, where it wrote one, and a report shows it beside the
  counts, with the difference on no work item. His words: "Does "Show Claude Code's total too" mean only
  changes to Tally? If so then I agree with your recommendation." It does mean only changes to Tally.
- **The rule on what Tally reads.** `docs/agent/repository/invariants.md` said that Tally reads "the
  transcript a hook is handed" and "never another session's files". This decision has `tally report` read
  an ended session's own transcript one time more, and a report can run from another session. The builder
  stopped before its push, because the rule is the owner's alone. He was asked what he rules, and he chose
  "Amend the words". The comment of 2026-11-28, 20:00 UTC, on work item 541 has the question, his choice
  and the new words.

## Decision

Tally keeps Claude Code's own total for a session in the session's file, and `tally report` shows it
beside what Tally counted. Step 9a of the plan keeps the total, and Step 9b prints it. The rule on what
Tally reads is amended as the owner ruled, in Step 9a's change.

- **What is kept.** A session's file gets a member `claude_code` with, for each model of the record, four
  counts: input, output, cache read and cache write. Nothing else of the record is kept: no cost, no
  duration, no line count.
- **Which record.** A line of the transcript itself, with the type `cost-state`, the session's own id and a
  `modelUsage` that is an object. A record in which one count is not there, or is no whole number of 0 or
  more, is passed over whole. The newest record wins.
- **Only for a session that Tally counted from its start.** A file gets `from_start` when the hook
  `SessionStart` with the source `startup` or `clear` makes it, with its baseline, and at no other time.
  Only such a file keeps a total. A forked session's record holds the tokens of the session it was forked
  from, and nothing in its transcript says how many. The same holds for a session that Tally first saw at
  a resume, at a prompt or at a command.
- **When the kept total goes.** When a reading counts a model call after the record, the session went on,
  and the total is older than the counts. Claude Code writes a new record at the next end.
- **Why a report reads an ended session one time more.** At `/exit` the record is in the transcript when
  the `SessionEnd` hook runs. At `/clear` Claude Code appends it after that hook, and the session has no
  later hook. So the hook `SessionEnd` marks the file with `ended_at`, and every form of `tally report`
  first reads each ended session whose transcript has grown. That reading is the session's own: under its
  lock, for its own counts, with no turn rule. It does not wait for a lock and it prints no line.
- **What the report prints** (Step 9b). `tally report`, with no number and no `--by`, gets three blocks for
  the sessions that have a total: Claude Code's own total, what Tally counted in those sessions'
  transcripts, and the difference as `not in the transcripts, on no work item`. One line says how many
  sessions have no total. `tally report --json` gets a member `claude_code`. The numbers of the first
  block are Claude Code's and not Tally's, and the report says so.
- **The rule.** The bullet "What it reads" of `invariants.md` now says that a transcript is read only when
  a hook of its own session was handed it, only for that session's own counts, and that `tally report`
  reads an ended session's one time more when it has grown.

The limits, which the report cannot remove:

- A session that a signal ends, and a session that still runs, has no record, and so no total.
- A session whose file was written before this decision has no `from_start`, and so no total.
- The record is Claude Code's own and is not documented. One that is not as this decision says is passed
  over, and that session then has no total.
- A transcript that is removed before the late reading takes its record with it.
- The total is by model and for the whole session. It says nothing of a work item, and no part of it is
  given to one.

## Alternatives considered

- **Say that calls are left out, and leave it.** A report already says so. A member still does not see how
  much is left out, and it can be most of a session. The owner did not choose it.
- **Spread the difference over the session's work items by their share.** That is an allotment and no
  measurement, and Tally measures. The owner did not choose it.
- **Take the difference from the record before, over a resume.** The plan said so before E4. E4 measured
  that the newest record holds the session from its first start, as Tally's file does. It lost.
- **Keep a total for every session, a forked one too.** A fork's record holds its parent's tokens, so the
  difference would be wrong by an amount that nothing states. It lost.
- **Read the record only in the `SessionEnd` hook.** A session that ends with `/clear` would then never
  have a total. It lost.
- **Make the `SessionEnd` hook wait for the record.** Tally runs only when a hook runs, and a hook must be
  quick: it has ten seconds in all, and nothing says when the record comes. It lost.
- **Leave the rule's words as they were.** The late reading holds the rule's intent, but the words "never
  another session's files" could be read as a rule that forbids it. The owner chose to amend them.
- **Keep, in the session's file, the size that the late reading saw**, so that a transcript whose last line
  has no line feed is not read again at each report. One small reading at each report costs less than one
  more member in the file. It lost.

## Evidence

- Experiment E4 (`docs/experiments/E4-what-claude-codes-own-total-holds.md`), run on 2026-11-28 by the
  owner's session on Claude Code 2.1.332: what a record holds, that it names its own session, that a
  resumed session's record holds the session from its first start, that a fork's record holds its parent's
  tokens, and that at `/clear` the record comes after the `SessionEnd` hook.
- Step 9a's live checks, run on 2026-11-28 by Frank's session `frank-brigade-board-collab` on Claude Code
  2.1.332 with Sonnet 5.5 (`scripts/experiments/step-9a-live-checks/live.py`):
  - Headless. A new session of one turn: the file's total is the record's, output 4, cache read 12,526. The
    same session resumed for one turn: output 8, cache read 27,473, again the newest record's. The same
    session resumed with `--fork-session`: the fork's transcript has a record, and its file has no
    `from_start` and no total.
  - In a terminal, with E2's `terminal.py`. The session that ended with `/clear` had `ended_at` and no
    total. After one `tally report` it had the record's total: 896 output tokens, where Tally counted 304.
    The session after the clear, which ended with `/exit`, had its total with no report.
  - Step 3's live cases A, B, C, D, E and G gave what step 3 asks: the counting did not change. In B, D and
    E Tally's counts were the count by hand and the record's, to the token (D: 25 calls, 1,346 output
    tokens).

## Consequences

- A member sees how much of a session's tokens the transcripts do not hold, as a number and not as a line
  of words.
- Tally now needs one more record of Claude Code's transcript to stay as it is. When it changes, sessions
  have no total, and the counting is as before.
- `tally report` now writes: it brings ended sessions up to date before it prints. It makes no session
  file and no directory, and it never waits for a session's lock.
- A transcript whose last line has no line feed is read again at each report, by one small reading.
- A session's file has three members more, each left out when it is empty: `from_start`, `ended_at` and
  `claude_code`.
- The rule on what Tally reads names the report's reading. A later reading of any other file needs the
  owner's word again.

## References

- Work item 541 on the Brigade Board: the owner's two rulings (the comments of 2026-11-28) and the landing
  comments.
- The plan, `.context/plans/tally-plan.md`: section 4, point 46; section 8, points 0 and 7; Steps 9a and 9b.
- `docs/agent/repository/invariants.md`, "What it reads".
- `internal/reader/reader.go` (`ReadSession`), `internal/state/turn.go` (`Add`), `cmd/tally/hook.go` and
  `cmd/tally/main.go` (`readEnded`).
- Experiments E1, E2 and E4 in `docs/experiments/`.
