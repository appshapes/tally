# 0003. Tell the model about Tally in one line at the session's start

- **Status:** Accepted
- **Date:** 2026-11-27
- **Supersedes:** none

## Context

Tally counts for the work items a session is on, and the session says which those are: its model runs
`tally on <number>` when it takes a work item and `tally off <number>` when the work is landed. The plan's
way to make the model do so was a skill.

Frank's session built the skill and measured it on Claude Code 2.1.332: Fable 5.2 loads it and runs `tally on`
unasked, 2 of 2; Sonnet 5.5 and Opus 5.5 never load it, 0 of 8 sessions over three wordings of its
description. With the Brigade plugin on they load Brigade's skill for the request and no other. A member's
sessions often run on those two models.

## Decision

1. Tally's hook at a session's start hands the model one line of text, as the harness reads it from a hook
   (`hookSpecificOutput.additionalContext`), and a sentence that names the work items the session is on when
   it is on any. The words are in the plan, section 4, point 30, and in `cmd/tally/hook.go`.
2. The line says four things: run `tally on` first when work on a work item starts; leave it on from turn to
   turn; run `tally off` only when the work item is finished or the user moves the session to other work,
   the new one on before the old one off; and run each `tally` command as a call of its own.
3. No other hook of Tally prints anything.
4. The skill stays, for a member who asks for it by name and for what the line does not say. Its description
   tells no model to put it before another skill.

## Alternatives considered

- **The skill alone.** It lost on the numbers above.
- **A stronger description of the skill** ("use this skill first, before any other work"). Tried as the third
  wording: still 0 of 8, and such words pull a model away from the skills of other plugins.
- **Leave it to the member**, who types the skill's name. It lost: the counting would then depend on the
  member remembering it at each work item.
- **A line in Brigade's skill that names Tally.** Not allowed: Tally adds nothing to Brigade (ADR 0001).
- **A hint at each prompt that names a work item.** Not built: it reads the prompt for a pattern, and it costs
  its tokens at every such prompt.

## Evidence

[Experiment E3](../experiments/E3-what-makes-a-session-run-tally-on.md), 2026-11-27. With the line, on the
built plugin: six sessions of three turns on Sonnet 5.5, Opus 5.5 and Fable 5.2, twice (the builder's run
and the review's), each 18 of 18 turns right. The wording was measured too: a first line that said "or you
stop working on it" made the model turn the work item off at the end of each turn, 4 of 4 sessions; and
without the last sentence two of the three models joined `tally on` to the turn's other commands in one call,
which is allowed or refused as a whole.

## Consequences

- Every session of a member who installed Tally starts with about 115 tokens of it, and has them again after
  a resume, a `/clear` and a compaction. A session of a member who did not install it has nothing.
- The invariant holds as written: a hook's stdout is the harness's, and the line is what the harness reads.
- The words of the line are held by a test, and a change to them is measured first, with E3's driver.
- Not measured: whether a model still follows the line many turns into a long session. A reason to revisit:
  members' work items show time on "no work item" that the line should have caught.

## References

Work item 538. The plan, section 4, point 30, and steps 4 and 4b. Commits fa57463 and 4dd2915.
`docs/agent/repository/invariants.md`: "A hook's stdout is the harness's".
