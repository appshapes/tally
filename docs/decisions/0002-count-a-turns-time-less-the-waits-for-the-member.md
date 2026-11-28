# 0002. Count a turn's time by Tally's own clock, less the time it waited for the member

- **Status:** Accepted
- **Date:** 2026-11-27
- **Supersedes:** none

## Context

ADR 0001 says that only the time of a turn counts. A turn runs from a prompt to the `Stop` that ends it, and
the plan's first rule was that clock and nothing else. The review of step 3 measured what that clock counts
on Claude Code 2.1.332:

- A turn that sat at a permission dialog for 20 seconds added 22 seconds, where Claude Code itself gave the
  turn 1.8. A question the session asks the member (`AskUserQuestion`) did the same.
- In 2,296 turns of the owner's own sessions the clock from prompt to end adds up to 137.4 hours, and 23.1
  hours of it are such waits: 112 tool results that a person decided, 110 of them answers to a question.
- The Esc key fires no hook, so an interrupted turn has no end. A `Stop` that another plugin's hook turns back
  is followed by work with no prompt. Claude Code writes dated records while nobody works.

The owner's rule is that a session's idle time is not work.

## Decision

1. A turn's time is Tally's own clock, from the prompt's hook to the `Stop` hook, less the time its tool calls
   waited for the member.
2. Tally takes that wait from the transcript: a tool's result says who allowed the call, and the wait is the
   time from the call's record to the result's, for a result that a person decided or that was refused before
   the tool ran. No hook is added for it.
3. Only a `Stop` closes a turn at the present time. A prompt, a session's start, a session's end and a
   change of the work items close or cut it at the newest record of the model's work: a call, or a tool's
   result.
4. A `Stop` that follows a turn-back by another hook adds the time since the `Stop` before it.
5. Where two ways of counting differ, Tally takes the one that counts less.

## Alternatives considered

- **Claude Code's own turn duration**, the `turn_duration` record. It leaves out the waits, and it is what the
  member sees. It lost: a headless session writes none, an interrupted turn has none, and for a turn that a
  task's notice started it is wrong (15,375 seconds for a turn of 135; 81 such turns over by five minutes or
  more). Tally's checks compare with it for turns that a typed prompt started.
- **A hook when a dialog is shown** (`PermissionRequest`) **and one after every tool** (`PostToolUse`, whose
  `duration_ms` is the tool's own time). It would tell the wait from the time the tool then ran. It lost:
  Tally would run at every tool call, and the first hook's input has no id to match the second's with.
- **The clock alone**, as first built. It lost on the numbers above.
- **No silence longer than some minutes counts.** It lost: a threshold is a guess, and a long command is work.

## Evidence

[Experiment E2](../experiments/E2-waits-forks-and-turned-back-stops.md), 2026-11-27. The replay in it fed the
owner's transcripts to the built hook with the records' times as the clock: in 331 turns that a typed prompt
started, what Tally adds is Claude Code's own figure within 1.3 seconds in 99 of 100, and in none more than 3
seconds over it. In a terminal session a dialog left open for 20 seconds adds 2 seconds.

## Consequences

- The time a tool ran after the member allowed it at a dialog goes with the wait, because nothing in the
  transcript tells the two apart. A member who allows such commands by a rule loses nothing.
- Work-item changes inside a part that a `Stop` hook turned back are not cut, and such a part that ends with
  no `Stop` adds nothing (the plan, section 4, point 28, and section 7, step 10).
- Tally depends on members of the transcript that Claude Code does not document: `permissionDecision`,
  `toolDenialBeforeRun` and `sourceToolAssistantUUID`. Without them the wait is counted again, as the clock
  alone did. The replay is the check to run on a new Claude Code.
- A reason to revisit: Claude Code states a turn's working time in a hook's input or documents the record.

## References

Work item 538. The plan, `.context/plans/tally-plan.md`, section 4, points 18 to 21 and 26 to 28. Commits
5d20251 and d762733. `docs/agent/repository/invariants.md`: "Idle time is not work".
