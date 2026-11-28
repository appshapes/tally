# E2. Waits, forks and turned-back Stops

Work item 538, the review of step 3 of [the plan](../../.context/plans/tally-plan.md). Run on 2026-11-27 by the
owner's session `reviewer-session-usage-rjae`, on appshapes/tally commit 89f51b0 (step 3 as built).

- **On:** Claude Code 2.1.332, macOS, the model alias `sonnet`. Headless sessions (`claude -p`), and a session
  in a real terminal that a script drives through `tmux`. Each in an empty working directory, with the outer
  session's `CLAUDE*` variables stripped, with Tally's plugin and a logging plugin.
- **With:** the driver scripts and the two throwaway plugins in
  [`scripts/experiments/E2-waits-forks-and-turned-back-stops/`](../../scripts/experiments/E2-waits-forks-and-turned-back-stops/).
  The logger records member names, ids, sizes, counts and times, and never a prompt, a reply, a command or a
  file's content. `run.py` has the headless cases, `terminal.py` the terminal ones (it needs `tmux`).
- **Also:** counts made over this machine's own transcripts: 97 sessions, 2,296 turns of terminal sessions.
  Counts and times only.
- **Runs:** 5 headless runs (cases K, L, M, O), 1 more (N), and 2 terminal runs of 2 session ids each: the first
  typed by this session through `tmux`, the second by `terminal.py`.
  Their session files and transcripts were removed afterwards, by their ids.

## The answers

| # | Question | Answer | What showed it |
| --- | --- | --- | --- |
| 1 | Does a turn that waits for the member add the wait? | **Yes, as built.** A turn that sat at a permission dialog for 20 seconds added 22 seconds; Claude Code itself gave that turn 1.8. The same for a question the session asked: 22 against 2.0. A first run by hand: 92 against 1.8. | The terminal cases `permission` and `question`. |
| 2 | Can Tally see the wait? | Yes, in the transcript. The tool's result says who allowed the call. A person's answer has `permissionDecision.source` `user_temporary`; a rule's has `config`. The time from the call's record to the result's was the wait: 90.3 and 34.1 seconds in the run by hand. | The transcripts of the terminal sessions. |
| 3 | Is the wait real on real work? | Yes. In this machine's 2,296 turns the clock from each prompt to the turn's end adds up to 137.4 hours, and 23.1 hours of it are waits for a person: 112 results, 110 of them answers to a question. In the 50 turns that have one, the clock less the wait is Claude Code's own figure for the turn within 0.05 seconds (median). | Counts over this machine's transcripts. |
| 4 | Can Tally use Claude Code's own turn duration instead? | No. A headless session writes none (0 of 24 sessions; 69 of 70 terminal sessions do). An interrupted turn has none. And for a turn that a task's notice started it is wrong: 15,375 seconds for a turn of 135, and 81 such turns over by five minutes or more. For a turn that a typed prompt started it is right, and it is what the member sees. | The same counts; the terminal cases. |
| 5 | What does the Esc key fire? | Nothing. The next event is the next prompt's `UserPromptSubmit`. The transcript gets a record dated at the Esc. Tally as built closed the turn there: 7 seconds for 6 of work, a wait of 25 and a short turn. | The terminal case `esc`; the same as Frank's finding in step 3. |
| 6 | What does a dialog that the member closes with Esc leave? | No hook. A result with `toolDenialBeforeRun` `true` and no `permissionDecision`, dated at the Esc. As built, the session's end then closed the turn at now: 38 seconds for a turn that worked one. | The terminal case `reject`. |
| 7 | What does `/clear` do? | `SessionEnd` with the `reason` `clear`, and 0.03 seconds later `SessionStart` with the `source` `clear`, a new session id and a new transcript. Both hooks have the same parent process. The new session has nothing on. | The terminal case `clear`. |
| 8 | Is the turn's last call in the transcript at `Stop`? | In a terminal session, no: in 11 of 11 turns it arrived after the `Stop` hook had read, and the next hook counted it. Headless it is there (E1). | The logger's count of calls at each `Stop` and at the event after it. |
| 9 | What does a `Stop` that another plugin turns back do to the time? | **It loses the rest of the turn.** `Stop` at 0.7 seconds, then the model went on with no prompt, then `Stop` at 11.4 seconds with `stop_hook_active` `true`. Tally added 1 second of 11.4. | Case M, with `plugin-turn-back`. |
| 10 | What does a subagent of the type `fork` put in its file? | A record `fork-context-ref`, then a copy of the parent's message that started it, with the same `message.id`. **Tally counted that call twice**: 5 calls and 274 output tokens, where Claude Code's own record had 164 (and 109,569 cache reads against 97,733). Counting each id once in the session gives 4 calls and the record's numbers. | Case O. One such file among 190 subagent files on this machine. |
| 11 | What does `--fork-session` give? | `SessionStart` with the `source` `fork` and a new session id. Its transcript does not exist at that hook, nor at the first prompt's. At `Stop` it held the old session's four calls, with their old times, and the new one. **Tally counted five calls for a session that made one.** Claude Code's own record for the forked session carries the old session's sums too. | Case K. |
| 12 | What does a resume from another directory give? | The same session id. Its `SessionStart` names a `transcript_path` in the new directory's folder, which does not exist; every later hook names the real file. Tally counted right here, because it had a file for the session. A session it has no file for would be read from its start. | Case L. |
| 13 | What does a compaction in the middle of a turn fire? | `PreCompact`, about 14 seconds later `SubagentStop` with an empty `agent_type`, `SessionStart` with the `source` `compact`, and `PostCompact`. The session id and the transcript stay, and no `Stop` comes. Four in one turn of 68.2 seconds: Tally added 68. | Case N, with `CLAUDE_CODE_AUTO_COMPACT_WINDOW=90000`. |
| 14 | Are a compaction's calls in the transcript? | No. In case N the transcript's calls had 794 of the 8,722 output tokens that Claude Code's own record has, and 519,753 of its 732,017 cache reads. | Case N. |

## The terminal session, as the script ran it

Seconds from the session's start. `terminal.py` left each dialog open for 20 seconds.

| At | Event | What it shows |
| --- | --- | --- |
| 4.0 | `UserPromptSubmit` | the `permission` case |
| 5.2 | `PermissionRequest`, tool `Bash` | the dialog is shown |
| 25.6 | `PostToolUse`, `duration_ms` 76 | the member said yes 0.1 seconds before |
| 26.2 | `Stop` | one call in the transcript; the reply's call is not there yet |
| 26.6 | `SubagentStop`, empty `agent_type` | two calls |
| 29.1 | `UserPromptSubmit` | the `question` case |
| 30.4 | `PermissionRequest`, tool `AskUserQuestion` | the question is shown |
| 50.7 | `PostToolUse`, `duration_ms` 1 | answered |
| 51.3 | `Stop` | |
| 54.2 | `UserPromptSubmit` | the `esc` case; the Esc key at 60 fires nothing |
| 85.8 | `UserPromptSubmit` | the next prompt, 25 seconds after the Esc |
| 86.5 | `Stop` | |
| 89.3 | `UserPromptSubmit` | the `reject` case |
| 90.3 | `PermissionRequest`, tool `Bash` | the dialog is shown; the Esc key at 110 fires nothing |
| 127.9 | `SessionEnd`, reason `clear` | `/clear` |
| 127.9 | `SessionStart`, source `clear`, a new session id | the same parent process |

Tally as built gave the first session 89 seconds. Claude Code's own durations for its three whole turns add up
to 4.6 seconds, and the two interrupted turns worked about 7.

`Notification` with the type `permission_prompt` came six seconds after each `PermissionRequest`, and one with
the type `idle_prompt` a minute after a `Stop`.

## What a transcript holds, beside what E1 found

- A tool's result is a record of type `user`. Its `permissionDecision` is an object: `decision` (`accept` or
  `reject`) and `source`. On this machine: `accept` with `config` 23,103 times, `accept` with `user_temporary`
  103, `reject` with `config` 27, `reject` with `user_reject` 9. The tools whose result a person decided:
  `AskUserQuestion` 110 times, `Bash` twice.
- A turn of a terminal session ends with a record of type `system` and subtype `turn_duration`, with
  `durationMs`. The record before it, `stop_hook_summary`, names each Stop hook and how long it took.
- An interrupted reply's last record has `isAbortedMidStream` `true`, and a record of type `user` follows,
  dated at the interrupt.
- `cost-state` has, beside `modelUsage`: `totalAPIDuration`, `totalToolDuration`, `totalDuration` and
  `startTime`. After a resume or a fork they go on from the session before.

## What it changes in the plan

The plan's section 4 has them as points 18 to 25.

1. **The time a tool call waits for the member is taken out of the turn**, from the tool's result in the
   transcript. No hook is added for it.
2. **Only a `Stop` closes a turn at now.** A session's end closes it at the newest record read, as a prompt
   does. `on` and `off` cut the turn there too.
3. **A `Stop` with `stop_hook_active` that finds no turn** adds the time since the `Stop` before it.
4. **A call is counted once in a session**, not once in each file.
5. **A record older than the session's first reading is passed over**, wherever it turns up.
6. **`/clear` starts with nothing on.** Tally could carry `on` over by the parent process; it does not.

## The replay

Added at the review of step 3b, on commit 5d20251 (the corrections as built). `replay_test.go.txt` is a test of
`cmd/tally` that is compiled in through an overlay; its first lines say how. It feeds each of this machine's
transcripts to the built hook, record by record, in a scratch home, with the records' own times as the
clock: a `UserPromptSubmit` before each prompt's record and a `Stop` at each `turn_duration` record. Then it
sets what Tally added for the turn beside Claude Code's own figure. 83 sessions, counts and times only. It
does not feed the subagent files.

| Turns | Tally | Claude Code | The difference |
| --- | --- | --- | --- |
| 331 that a typed prompt started | 18.9 h | 20.1 h | Median 0.28 seconds; 99 in 100 within 1.3 seconds. **None over by more than 3 seconds.** One under, by 1.25 hours: a turn with a second prompt typed into it, which the replay sets beside the whole turn's figure. |
| 1,447 that a notice, a command or another session's message started | 64.9 h | 100.8 h | Median 0.34 seconds. Under by more than 3 seconds in 108 turns, 36.3 hours: there Claude Code's figure is the wrong one (answer 4). Over by more than 3 seconds in 7 turns, 19 minutes. |

The seven: four are over by 120 seconds each, in turns with a command that ran for 120 seconds; Claude Code's
figure leaves those seconds out, and Tally counts a running command as work. Two are the replay's own: it
took a record for a prompt that was none. One is over by 25 seconds, in a turn with two answers by a person.

36 turns of the replay had no `Stop`. In 11 of them, where the model did no work at all, a record that is no
work moved the newest time, and they added 9 minutes: a summary that Claude Code writes when the member is
away, a local command. The plan's point 26 ends that: only a call and a tool's result move that time. A
tool's result is a record of type `user` with a `sourceToolAssistantUUID`: 27,786 of the 27,788 results in
this machine's transcripts and subagent files have it, and none of the 2,949 other records of type `user`.

The live cases on the same commit, on this machine: case K, the forked session has its one call; case M, 11
seconds for a session of 11.2; case O, 199 output tokens, 98,925 cache reads and 21,096 cache writes, each the
`cost-state` record's; `terminal.py`, a dialog left open 20 seconds added 2 seconds where Claude Code has 1.9,
a question 1 where it has 1.8, an interrupted reply and the turn after it 7, a dialog closed with Esc and the
`/clear` after it 0.

An Esc that comes before the reply has begun puts the prompt back into the input line. `terminal.py` empties
the line after its Esc since then; before, the next prompt was typed after the old one.

## Not measured

- A tool that runs for minutes after the member allowed it. Tally will take that time out with the wait;
  whether Claude Code's own figure keeps it was not measured.
- A session in the desktop app or in an editor's extension: whether its transcript has the same members.
- Linux, and any Claude Code but 2.1.332.
