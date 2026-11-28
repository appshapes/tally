# E1. What a hook sees

Work item 538, step 0 of [the plan](../../.context/plans/tally-plan.md). Run on 2026-11-27 by the owner's
session `reviewer-session-usage-rjae`.

- **On:** Claude Code 2.1.332, macOS, headless sessions (`claude -p`) on the model alias `haiku`, each started
  in an empty working directory with the outer session's `CLAUDE*` variables stripped.
- **With:** the throwaway plugin and the driver in
  [`scripts/experiments/E1-what-a-hook-sees/`](../../scripts/experiments/E1-what-a-hook-sees/). Every hook runs
  one logger, which records member names, ids, sizes, counts and times, and never a prompt, a reply or a
  file's content.
- **Runs:** 27 sessions (cases A to G), then 4 (C, D, H, I), then 2 (I, J). 33 sessions in all.

## The answers

| # | Question | Answer | What showed it |
| --- | --- | --- | --- |
| 1 | Do the hooks fire, each with `session_id` and `transcript_path`? | Yes. A one-turn session gives `SessionStart`, `UserPromptSubmit`, `Stop`, `SessionEnd`, in that order. | Case A; the same in each of 20 resumed turns. |
| 2 | Does `Stop` fire when a turn is interrupted? | Not for a headless session that gets SIGINT in a turn: no `Stop`, then `SessionEnd` with the reason `other`. The Esc key of a terminal session was not measured. | Case G. |
| 3 | At `Stop`, is the turn's last model call in the transcript? | Yes, in 21 of 21 turns. The file did not grow in the second after the hook, and the number of model calls in it was the number of turns so far. | Cases A and B. |
| 4 | When is a subagent's file there, and complete? | At `SubagentStop`, whose input names it in `agent_transcript_path`. It did not change in the second after. A parent's `Stop` can come first: see "Background tasks". | Cases C and I. |
| 5 | Is the session's id in the environment? | Yes. `CLAUDE_CODE_SESSION_ID` was set and equal to the input's `session_id` in 99 of 99 hook calls, and a command the model ran printed the same id. | All cases; case D, by a `PostToolUse` hook that compared the command's output. |
| 6 | Is `"async": true` accepted on `Stop`? | Yes, and the turn does not wait: 1.8 seconds against 5.7 with the same three-second hook in the foreground. But the headless session ended before the hook did, and the hook's work was lost: it logged nothing. | Cases E and F. |
| 7 | What happens at a resume? | `claude -p --resume <id>` keeps the session id and appends to the same transcript: one id and one file over 21 turns. `SessionStart` has `source` `resume`, and `startup` for a new session. `/clear` was not measured. | Case B. |
| 8 | How long does reading take? | 100 MB of made-up transcript, decoded line by line in Go 1.27.0: under 0.1 seconds, three times. | `readbench.go`. |

## What a hook is handed

| Hook | Members of its input |
| --- | --- |
| `SessionStart` | `cwd`, `hook_event_name`, `session_id`, `source`, `transcript_path`; at a resume also `context_tokens`, `estimated_cache_write_usd`, `prompt_cache_likely_expired`, `seconds_since_last_response` |
| `UserPromptSubmit` | `cwd`, `hook_event_name`, `permission_mode`, `prompt`, `prompt_id`, `session_id`, `transcript_path` |
| `Stop` | `background_tasks`, `cwd`, `effort`, `hook_event_name`, `last_assistant_message`, `permission_mode`, `prompt_id`, `session_crons`, `session_id`, `stop_hook_active`, `transcript_path` |
| `SubagentStop` | what `Stop` has, and `agent_id`, `agent_transcript_path`, `agent_type` |
| `SessionEnd` | `cwd`, `hook_event_name`, `prompt_id`, `reason`, `session_id`, `transcript_path` |

A hook's environment had `CLAUDE_CODE_SESSION_ID`, `CLAUDE_PID`, `CLAUDE_PLUGIN_ROOT`, `CLAUDE_PLUGIN_DATA` and
`CLAUDE_PROJECT_DIR` in every call.

**A plugin's `bin/` is not on a hook's PATH.** With the plugins' entries taken out of the PATH that Claude Code
was started with, a hook did not find `brigade` (case H). In the other cases it found it only because the
PATH was inherited from a session whose Bash tool had it.

## Background tasks

Two cases showed what the plan had not foreseen.

**A slow subagent (case I).** Seconds from the start:

| At | Event | Model calls in the transcript | In the subagent's file | `background_tasks` |
| --- | --- | --- | --- | --- |
| 0.2 | `UserPromptSubmit` | none yet | no file | |
| 4.4 | `Stop` | 2 | 0 | one task: `type` `subagent`, `status` `running` |
| 17.5 | `SubagentStop` | 2 | 2 | the same task |
| 18.6 | `UserPromptSubmit`, not typed by the user: its prompt begins with a tag | 2 | 2 | |
| 19.6 | `Stop` | 3 | 2 | none |
| 20.6 | `SessionEnd` | 3 | 2 | |

So a turn's `Stop` can come while a subagent still works, the subagent's calls are written after that `Stop`,
and when it ends Claude Code starts another turn by itself.

**A command in the background (case J).** The same shape: `Stop` at 2.0 seconds with one task of `type`
`shell` and `status` `running`; at 16.3 seconds, when the command ended, a `UserPromptSubmit` that the user did
not type; `Stop` at 17.2.

A task in `background_tasks` has the members `id`, `type`, `status` and `description`, and `agent_type` or
`command`.

## What it changes in the plan

1. **Tokens are read at every hook, not only when a turn closes.** Otherwise a subagent's calls that arrive
   after its parent's `Stop` are lost when the session ends there.
2. **A `Stop` with a running subagent does not stop the turn's clock.** The session is still working. A
   running `shell` task does not keep the clock going: a server left running is not work.
3. **`SubagentStop` is a fifth hook**, for reading alone.
4. **The hooks stay in the foreground.** Reading takes milliseconds, and an async hook can be cut off at the
   session's end.
5. **A hook takes the session's id from its input; a command takes it from `CLAUDE_CODE_SESSION_ID`.**
6. **A hook never calls `brigade`**: it is not on a hook's PATH.

## Measured in step 3, in a terminal session

Added on 2026-11-27 with step 3 of the plan: one terminal session of Claude Code 2.1.332 on macOS, started by
`scripts/experiments/step-3-live-checks/manual.sh` with Tally's plugin and this experiment's logging plugin,
and driven by a person. The same session shows all three points.

| Point | What was seen |
| --- | --- |
| The Esc key in a turn | Two turns were interrupted with Esc. No `Stop` fired for either, and no other hook of the turn: the next event of the session was the `UserPromptSubmit` of the next prompt. Tally closed each of the two turns at that prompt, at the newest record read. |
| `/clear` | `SessionEnd` with `reason` `clear` for the session's id, and one second later `SessionStart` with `source` `clear`, a **new** `session_id` and a new transcript. In each hook after it, `CLAUDE_CODE_SESSION_ID` equals the new id. The input of that `SessionStart` has `cwd`, `hook_event_name`, `scratchpad_dir`, `session_id`, `source` and `transcript_path`: no member names the session before. So Tally's file for the old id is closed by its `SessionEnd`, and the new id starts with nothing on. |
| `/compact` between two turns | No `SessionEnd` and no `Stop`. `SessionStart` with `source` `compact`, the same `session_id` and the same transcript. A compaction that Claude Code starts by itself in the middle of a turn was not made. |
| `SubagentStop` with no subagent | Four `SubagentStop` events came with an empty `agent_type` and an `agent_transcript_path` that names no file: about one second after two of the three `Stop` events, six seconds after an interrupted prompt, and one second before the compaction's `SessionStart`. They are Claude Code's own calls. A reading at one of them finds what is new in the transcript and nothing else. |
| A session's end | The records Claude Code appends when a session ends (`last-prompt`, `mode`, `file-history-snapshot`, `cost-state`) carry no `timestamp`, in three of three transcripts. So `last_record_at` is not moved by a session's end. |

## Not measured

- A compaction in the middle of a turn. The hook rule for it is from the documentation and from the
  `/compact` above: a `SessionStart` whose source is not `startup` or `resume` only reads.
- A long turn with many tools in a terminal session: the lag at `Stop` was measured on short headless turns.
- Linux, and any Claude Code but 2.1.332.

## Run it again

```sh
python3 scripts/experiments/E1-what-a-hook-sees/run.py /tmp/e1 haiku        # every case, about five minutes
python3 scripts/experiments/E1-what-a-hook-sees/run.py /tmp/e1 haiku IJ     # some cases, by their letters
python3 scripts/experiments/E1-what-a-hook-sees/summarize.py /tmp/e1
go run scripts/experiments/E1-what-a-hook-sees/readbench.go 100 /tmp/e1-bench.jsonl
```

The output directory must be outside the repository. Each session spends a few thousand tokens of the
smallest model.
