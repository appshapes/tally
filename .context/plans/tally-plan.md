# The plan for Tally (work item 538)

Written on 2026-11-27 by the owner's session `reviewer-session-usage-rjae`. It is the whole brief for the
session that builds Tally. The rules it must keep are in
[`docs/agent/repository/invariants.md`](../../docs/agent/repository/invariants.md), and the decision behind
them is [ADR 0001](../../docs/decisions/0001-keep-time-and-tokens-per-work-item-in-a-plugin-beside-brigade.md).

## 1. How to work this plan

1. Work the steps of section 5 in their order, one at a time. Do not start a step before the one before it is
   reviewed.
2. Each step has **Do**, **Done when** and **Stop and ask if**. A step is done when every "Done when" line was
   shown on the running thing, and its output is in a comment on the step's work item: 538 for the first
   version, and for a later step the one that section 7 names.
3. Where this plan is silent, unclear or wrong, stop and ask. Do not design around it. Write to the
   reviewing session with `brigade send`, or ask the owner, and wait. The reviewing session was the
   owner's `reviewer-session-usage-rjae` until 2026-11-28, and on that day his
   `reviewer-session-usage-2-rjae`. Since the owner's word of that same day it is **Frank's session
   `reviewer-session-usage-frank`**: before the first message to it, see on the roster that the session of
   that name is Frank's. Every "the owner's session", "the owner's reviewing session" and "the reviewing
   session" below means the one that reviews at the time. **What is the owner's alone did not move with
   the review**: a sentence of `invariants.md`, a change in Brigade, a release, making the repository
   public, closing a work item and adding one to the board. The reviewing session does not rule on any of
   them: it asks him, with `brigade decision --to <his roster label> --card <work item>`, and his answer
   is a comment on the work item. (On 2026-11-30 he answered in Slack, and the reviewing session wrote
   his words into the comments: section 8, points 9 to 11.) Two things he handed to Frank's side later that day (section 8, point
   8): the one question on a bullet of `invariants.md`, which the reviewing session decided that same day,
   and the reading of the repository before it is public. Since 2026-12-27 a release closes the finished
   work (section 8, point 12; ADR 0009): outside a release, closing a work item stays the owner's.
   **Since Rjae's word of 2026-12-27, 18:08 UTC, the owner is Frank** (section 8, point 13; ADR 0010). What
   this point calls the owner's alone is Frank's, but for a change in Brigade, which needs the word of
   Brigade's owner, Rjae. Where this point or a step says to ask the owner, or to ask "him", a session asks
   Frank, and it writes the answer down, as the conventions rule file says. Where this plan tells what the
   owner ruled, said, did or was asked before that word, "the owner", "he", "him" and "his" are Rjae: those
   texts keep their words, and what Rjae ruled stands until Frank changes it.
4. Build only what the step names. No option, flag, file or command that this plan does not name.
5. The reviewing session's own checks are in `scripts/review/`, with a page that says what each does. A
   review tries what a step's list does not name, on the built command.
6. A fact in section 3 is marked **seen** (measured on 2026-11-27, Claude Code 2.1.332; most of them in
   [experiment E1](../../docs/experiments/E1-what-a-hook-sees.md)), **documented** (Claude Code's
   documentation, read that day) or **not known**.

## 2. What Tally does

A member's session works on work items. At the end of each turn, Tally adds the turn's time and the turn's
tokens to every work item the session is on. Nothing else.

```text
tally on 346 349        this session works on 346 and 349 from now on
tally off 346           it no longer works on 346
tally                   what this session works on, and what it has added to each
tally report            every work item this machine has added to: time and tokens
```

A turn of four minutes that used 1,000,000 tokens, in a session that is on 346 and 349, adds two minutes and
500,000 tokens to each. An hour of waiting between two turns adds nothing. Neither does the time a turn waits
for the member: at a permission dialog, or at a question the session asks.

## 3. The facts to build on

### What Claude Code gives a plugin

| Fact | Status |
| --- | --- |
| Every hook gets JSON on stdin with `session_id`, `transcript_path`, `cwd` and `hook_event_name`. | documented |
| The transcript "is written asynchronously and may lag the in-memory conversation". | documented |
| A subagent's calls are not in the transcript. They are in `agent-<id>.jsonl` files, in the folder `<transcript path without .jsonl>/subagents/`. | seen: 15 such files with 228 model calls beside six transcripts with 1,714, and no sidechain record inside a transcript |
| A hook command's `timeout` is in seconds. A SessionEnd hook has 1.5 seconds unless its `timeout` raises it. | documented |
| At `Stop` of a headless session the turn's last model call is in the transcript: 21 of 21 turns, and the file did not grow in the second after. A terminal session differs: see below. | seen (E1) |
| `SubagentStop` names the subagent's file in `agent_transcript_path`, and the file is complete then. | seen (E1) |
| The input of `Stop` has `background_tasks`: a list of tasks, each with a `type` (`subagent` or `shell`) and a `status` (`running`). A turn's `Stop` can come while a subagent still works; its calls are written after that `Stop`. | seen (E1) |
| When a background task ends, Claude Code starts a turn by itself: a `UserPromptSubmit` the user did not type, then a `Stop`. | seen (E1) |
| `"async": true` is accepted on `Stop` and the turn does not wait, but a hook that outlives a headless session is cut off. | seen (E1) |
| A plugin's hooks get `CLAUDE_PLUGIN_ROOT` and each option as `CLAUDE_PLUGIN_OPTION_<KEY>`. | documented |
| A plugin's `bin/` is on the Bash tool's PATH while the plugin is enabled. It is not on a hook's PATH. | documented; seen (E1) |
| `CLAUDE_CODE_SESSION_ID` holds the session's id, in a hook and in a command the model runs, and equals the input's `session_id`. | seen (E1); not documented |
| A resume (`--resume <id>`) keeps the session id and appends to the same transcript. `SessionStart` says `source` `resume`. | seen (E1) |
| A headless session that gets SIGINT in a turn fires no `Stop`, then `SessionEnd`. | seen (E1) |
| The Esc key in a turn fires no hook. The next event is the `UserPromptSubmit` of the next prompt. The transcript gets a record dated at the Esc. | seen (step 3; E2) |
| `/clear` fires `SessionEnd` with the `reason` `clear`, then `SessionStart` with the `source` `clear`, a new `session_id` and a new transcript. Both hooks have the same parent process, the two are under a second apart, and no member names the session before. | seen (step 3; E2) |
| A compaction, asked for with `/compact` or started by Claude Code in the middle of a turn, fires `PreCompact`, then `SubagentStop` with an empty `agent_type`, `SessionStart` with the `source` `compact`, and `PostCompact`. The session id and the transcript stay. No `Stop` comes with it. | seen (step 3; E2, four in one turn) |
| `claude --resume <id> --fork-session` fires `SessionStart` with the `source` `fork` and a new `session_id`. The new transcript does not exist then, nor at the first prompt's hook. Afterwards it holds a copy of the old session's records, each with its old `timestamp`, and the new ones. | seen (E2) |
| A resume from another working directory keeps the session id. Its `SessionStart` names a `transcript_path` in the new directory's folder, which does not exist; every later hook names the session's real file. | seen (E2) |
| A `Stop` that another plugin's `Stop` hook turns back: the model goes on with no prompt and no `UserPromptSubmit`, and the `Stop` that ends it has `stop_hook_active` `true`. | seen (E2) |
| When a permission dialog or a question (the tool `AskUserQuestion`) is shown, `PermissionRequest` fires, and `Notification` six seconds later. `PostToolUse` has the tool's own `duration_ms`. Tally uses none of the three. | seen (E2) |
| In a terminal session the turn's last model call is not yet in the transcript when the `Stop` hook runs (11 of 11 turns); in a headless session it is (21 of 21). The next hook reads it. | seen (E2; E1) |
| A `SubagentStop` with an empty `agent_type` is a call Claude Code makes for itself. It names no file. In a terminal session one follows most `Stop`s by half a second. | seen (step 3; E2) |
| No hook input and no variable carries tokens or cost. | documented |
| Claude Code does not wait for a process that a `SessionStart` hook leaves in the background with its three streams on `/dev/null`. In a headless session the hook came back at once, the session ended 7 seconds later, and the background process ended by itself 13 seconds after that, with no signal. | seen (the review of Step 5a, two runs, `scripts/review/step-5a/live.sh background`) |
| A command that reaches the Bash tool's time limit is not ended: Claude Code moves it to the background, tells the model so, and the command gets no signal and runs to its end. | seen (the review of Step 5a, two runs with a limit of 5 seconds, `live.sh limit`) |

### What a transcript holds

Seen on 2.1.332. One line is one JSON record.

- A model call is a record with `"type": "assistant"`. Its `message.id` names the call, `message.model` the
  model (a bare id such as `claude-fable-5-2`), and `message.usage` the counts.
- Claude Code writes one record for each content block of a message. Every one of them carries the same
  `message.id` and the same `message.usage` (1,714 messages checked, 1,201 of them with several records). So a
  call is counted once, at the first record with its id.
- `message.usage` has `input_tokens`, `output_tokens`, `cache_read_input_tokens` and
  `cache_creation_input_tokens`. Its member `cache_creation` splits the last one into
  `ephemeral_5m_input_tokens` and `ephemeral_1h_input_tokens`. It also has `speed` (`standard` or `fast`).
- A record whose `message.model` is `<synthetic>` is an error text, not a call. It is not counted.
- Every record has a `timestamp`.
- `cache_creation` was in every usage seen (1,714 of 1,714). Another Claude Code may leave it out; the kind of
  a cache write is then not known.
- The transcript does not exist at a session's first `SessionStart` and first `UserPromptSubmit`: Claude Code
  creates it after the prompt hook. And a new prompt is not yet in the transcript when its `UserPromptSubmit`
  hook runs (20 of 20 resumed turns in E1).
- At a session's end Claude Code appends a record of type `cost-state`: `totalCostUSD`, and under `modelUsage`,
  for each model, `inputTokens`, `outputTokens`, `cacheReadInputTokens`, `cacheCreationEphemeral5mInputTokens`,
  `cacheCreationEphemeral1hInputTokens`, `thinkingTokens`, `webSearchRequests` and `costUSD`. Not documented.
  The record is there when the `SessionEnd` hook starts (23 of 24 sessions in E1; not after a SIGINT).
- **The transcript's calls are fewer than the calls Claude Code made.** Measured on 2026-11-27 on nine sessions
  that had a `cost-state` record, with the reader of step 1: the calls in the transcript and its subagent
  files add up to 95.1 percent of the record's output tokens, 94.3 percent of its cache reads, 99.2 percent of
  its cache writes and 1.7 percent of its uncached input (93.6 to 99.2 percent of the output in eight of the
  nine sessions). The record counts calls that leave no `assistant` record: Claude Code's own calls on a small
  model, which appear under a model no record names, and requests whose answer was not kept. So what Tally
  counts for a work item is what the transcript shows, and it is a little less than what was spent. Tally
  does not read `cost-state` in the first version; section 8 has the choice.
- **A compaction's own call is one of those.** In a session that Claude Code compacted four times in one
  turn, the transcript's calls were 794 of the record's 8,722 output tokens and 519,753 of its 732,017 cache
  reads (E2). In a short session without one they were all of it: 1,339 of 1,339, and 798,067 of 798,067
  (step 3).
- **A tool's result says who allowed it.** The result is a record of type `user`. Its member
  `permissionDecision` has a `decision` and a `source`: `config` when a rule allowed the call, and a word that
  begins with `user` when a person decided (`user_temporary`, `user_reject`). An answer to a question the
  session asked (`AskUserQuestion`) is such a result too. A dialog that the member closes with the Esc key
  gives a result with `toolDenialBeforeRun` `true` and no `permissionDecision`. In this machine's transcripts
  112 of 23,242 results were a person's, 110 of them answers to a question (E2).
- **The file of a subagent of the type `fork`** begins with a record of type `fork-context-ref`, and then a
  copy of the parent's message that started it: an `assistant` record with the same `message.id` and the same
  `timestamp` as in the transcript (E2; one such file among 190 on this machine).
- **Claude Code's own turn duration.** In a terminal session Claude Code ends a turn with a record
  `"type": "system"`, `"subtype": "turn_duration"`, whose `durationMs` is what it shows the member as the
  turn's time. It leaves out the time a tool call waited for a person. A headless session writes none, and
  neither does a turn that was interrupted. For a turn that a task's notice started it is wrong: 15,375
  seconds for a turn of 135 (81 such turns over by five minutes or more on this machine). Tally does not
  read it. The live checks of step 3b compare with it, for turns that a typed prompt started.
- `cost-state` also has `totalAPIDuration`, `totalToolDuration` and `totalDuration`. A resume and a fork carry
  the record's sums over from the session before.
- **What the record holds over a session's life** (seen on 2026-11-28,
  [experiment E4](../../docs/experiments/E4-what-claude-codes-own-total-holds.md)). It has a `sessionId`, which
  is always its own session's, and no `timestamp`. `cacheCreationInputTokens` of a model is its two ephemeral
  members added. After a resume the newest record holds the session's tokens from its first start: three
  runs gave three records, each with all before it. A forked session's record holds the tokens of the
  session it was forked from, and its own; that session's records are not copied into the fork's transcript.
  After `/clear` the new session's record starts at nothing. At `/exit` in a terminal there are two records
  with the same tokens. **At `/exit` the record is there when the `SessionEnd` hook runs; at `/clear` it is
  appended after the hook has run.** Claude Code's own calls stand under the small model's name
  (`claude-haiku-5-5`), which no record of the transcript names. In a terminal session with an interrupted
  reply the transcript had 328 of the record's 1,078 output tokens.

### What Brigade gives

Seen with the released 0.61.0. Tally uses these as they are and asks Brigade for nothing more.

- `brigade work-item show <number> --json` prints one JSON document with `ok`, `protocol_version` and
  `result`. `result.item` has `id`, `number`, `title`, `list`, `tags` and `closed`.
- In a Claude Code session, Brigade's `bin/` is on the Bash tool's PATH, so a command the model runs can call
  `brigade` by name. Whether a hook of another plugin can is not known. Tally's hooks never call `brigade`.

## 4. The design

### One binary, written in Go

`tally`, built from `cmd/tally`. It is the command the model runs and the program the hooks run. Go, so that
the readers and tests of Brigade's removed build carry over (section 6). macOS and Linux first.

### Where Tally keeps its files

`$HOME/.local/state/tally/`, mode 0700. One file for each session, `sessions/<key>.json`, mode 0600, where the
key is the first 32 hex digits of the SHA-256 of the session id. A file is written whole and atomically (a
temporary file in the same directory, then a rename), under a lock file for that session, because a hook and
a command can run at once. No symlink is followed and no session file over 8 MiB is read.

```json
{
  "v": 1,
  "session_id": "…",
  "transcript_path": "<the path a hook was handed>",
  "counted_from": "2026-11-27T11:58:00Z",
  "files": { "<path>": { "offset": 0, "last_ids": ["msg_…"], "call_at": "2026-11-27T12:03:09.512Z" } },
  "on": [ { "number": 346, "id": "<the work item's id, or empty>" } ],
  "turn": { "started_at": "2026-11-27T12:00:00Z", "waited_ms": 0 },
  "stopped_at": "2026-11-27T11:59:40Z",
  "last_record_at": "2026-11-27T12:03:10Z",
  "sums": {
    "346": { "seconds": 120, "models": { "claude-fable-5-2": { "calls": 3, "input": 10, "output": 200,
             "cache_read": 4000, "cache_write_5m": 0, "cache_write_1h": 50, "cache_write_unsplit": 0,
             "fast_calls": 0 } } },
    "": { "seconds": 0, "models": {} }
  }
}
```

The key `""` of `sums` is "no work item": what a session spent with no work item on. The key `""` of `models`
is "model not given". `last_record_at` is the newest `timestamp` read so far of a record that is the model's
work: a call, or a tool's result (point 26 below). A session's file is never removed for its age. `counted_from`, `call_at`, `waited_ms` and `stopped_at` are the review of step 3's
(points 18 to 23 below); each is left out of the file when it is empty, and a file without them is read as it
is.

### The hooks

The plugin's `hooks/hooks.json` names five, in the exec form (`command` and `args`), each with a `timeout` of
10 seconds and none of them `async`. Each runs `tally hook <event>` and reads the hook's JSON from stdin. The
session's id is the input's `session_id`. A hook never calls `brigade`.

| Hook | What `tally hook` does |
| --- | --- |
| `SessionStart` | Creates the session's file if there is none. For a file it creates, each offset is the file's size now: what was spent before Tally's first reading is no work item's. For a file that is there and has a reading: reads, and, when the input's `source` is `resume` or `startup`, closes an open turn at `last_record_at`. Such a turn was left by a process that ended with no `SessionEnd`, and it is never closed at now. With any other `source` it only reads: Claude Code documents `compact`, which can come in the middle of a turn that goes on, and `clear`. |
| `UserPromptSubmit` | Reads. Then closes an open turn at `last_record_at` as it is after this reading, and opens a new one at now. A turn is open at a prompt when no `Stop` closed it: the user interrupted it, or a subagent still worked at its `Stop`. |
| `Stop` | Reads. Then: if the input's `background_tasks` has a task whose `type` is `subagent` and whose `status` is `running`, leaves the turn open. Otherwise closes the turn at now, and keeps that time as `stopped_at`. With no turn open, a `Stop` whose `stop_hook_active` is `true` adds the seconds since `stopped_at` (point 21 below). |
| `SubagentStop` | Reads. |
| `SessionEnd` | Reads. Then closes an open turn at `last_record_at` as it is after this reading. |

A running task of `type` `shell` does not keep a turn open: a server left running in the background is not
work. When such a task ends, Claude Code starts a turn by itself, and that turn counts like any other.

**An open turn is closed at now only by a `Stop`.** A prompt, a session's start and a session's end close it
at `last_record_at`, the newest record that was read, and never after now, because nothing else says how long
the session went on working. So a turn that waits for a subagent counts up to the subagent's last record, and
a session that was killed, or left alone after an interrupt, never has the hours until someone came back
added to it. (The rule of 2026-11-27 before this one kept such a turn open over the next prompt with a
`waiting` mark; a session killed while it waited, and resumed a day later, would have counted the day. The
review of step 2 found it. Until the review of step 3 a `SessionEnd` closed at now too: the Esc key in a turn,
an hour of nothing and `/exit` would have added the hour, which the builder found. The records a session's
end appends carry no `timestamp`, so `last_record_at` is not moved by the end itself.)

**The time a turn waits for the member is taken out of it** (point 18 below). Without that rule a turn that
sat at a permission dialog for 90 seconds added 92 seconds, where Claude Code itself gave the turn 1.8 (E2).

Any hook that finds no file for its session creates it as `SessionStart` does. A subagent file that appears
later has no saved offset and is read from 0.

A hook prints nothing on stdout and always exits 0. On any error it writes one line to stderr and changes
nothing, so the next event counts what this one could not. One hook prints: `SessionStart` hands the model
one line about Tally (point 30 below), also when its reading failed.

A resume keeps the session id, so the session's file and its `on` are the same after it. `/clear` ends the
session and starts one with a new id (section 3). **A new session id starts with nothing on**, after `/clear`
too: decided at the review of step 3 (point 24 below). Tally does not carry `on` over, and the skill says so.

### Reading, and closing a turn

Every hook but `SessionStart` takes the session's lock, reads, then opens or closes a turn as its row above
says, then writes the file once.

**Reading** is the tokens. It happens at every hook, whether a turn is open or not, because a subagent's
calls can arrive after its parent's `Stop`.

1. For the transcript and for each `agent-*.jsonl` file in its `subagents` folder: read from the file's saved
   offset to its end, whole lines only (a last line with no newline is left for the next time). A file that
   is shorter than its offset is read from 0. A line over 64 MiB is skipped. For each record with
   `"type": "assistant"`, a `message.id`, a `message.usage` and a model that is not `<synthetic>`: if the id is
   among the file's `last_ids`, skip it; else count it once and remember the id (keep the newest 8 ids for
   each file: in 4,104 calls of 58 real files, the records of one message were never apart). A count that is missing or negative makes the record skipped.
   A record that is older than the session's first reading is passed over (point 23 below), and a call is
   counted once in a session, not once in each file (point 22).
2. Add the counts to each work item in `on`, in equal shares. A share is the whole number division; the
   remainder goes to the first work item in `on`, so that the shares add up to the total. With nothing in
   `on`, add all of it to `""`.
3. Save the new offsets, and `last_record_at` when a newer time was read.
4. Add the time that tool calls waited for the member, as the records read show it, to the open turn's
   `waited_ms` (point 18).

The rules of one record, settled on 2026-11-27 at the builder's questions:

- **The counts.** `calls` is 1 for each record counted, and `fast_calls` is 1 when `usage.speed` is `fast`.
  `input`, `output` and `cache_read` are `input_tokens`, `output_tokens` and `cache_read_input_tokens`; one that
  is absent or `null` counts 0, and one that is negative, a text or no whole number makes the record skipped.
- **The two kinds of cache write.** With a `cache_creation` object whose two members are whole numbers that
  are not negative, they are `cache_write_5m` and `cache_write_1h`, and `cache_creation_input_tokens` is not
  used. Without such an object, `cache_creation_input_tokens` goes to `cache_write_unsplit`. No token is
  dropped and no kind is guessed.
- **The model.** A record whose `message.model` is absent or empty is counted under the model `""`.
- **The time.** The reader returns the newest `timestamp` it read in this call of a record that is the model's
  work, in the transcript or a subagent file, and no time when it read none: a record of type `assistant`, or
  a record of type `user` that has a `sourceToolAssistantUUID`, which is a tool's result (point 26 below; until
  the review of step 3b it was a record of any type). A record with no timestamp, or one that does not parse,
  changes nothing.
- **A file that shrank.** It is read from 0 and its `last_ids` are emptied.
- **A line over the cap.** It is skipped once its newline is there. Until then the offset stays at its start,
  and the reader never holds more than the cap in memory: a long line is measured first, and read whole only
  when it is within the cap.
- **A member of the wrong type** does not lose its record. A timestamp that is no text gives no time; a model
  that is no text is `""`; an id that is no text is no id, so the record is no call. A line whose `message` is
  no object is skipped whole. A member the reader keeps that is over 64 KiB is taken as absent.
- **What is no error.** A transcript that does not exist is an empty reading: nothing read, nothing changed.
  That is every session's first prompt. A `subagents` folder that does not exist is no error either.
- **What is an error.** A transcript that is no regular file or cannot be read: the reader returns the error
  and no reading, and the caller changes nothing.
- **A subagent file that cannot be used** is left out, and the rest is counted: one that is a symbolic link or
  no regular file, and one that cannot be opened or read. Nothing of that file is taken in this call and its
  saved offset is kept, so it is read when it can be. The reader says which files it left out, and the hook
  writes one line for each to stderr, with the file's name and no path. A symbolic link in the place of the
  `subagents` folder, or of the folder it is in, is not followed. The saved offset of a file that is gone is
  kept as it is.

**Closing a turn** is the time. `seconds` is the closing time minus `turn.started_at`, less the turn's
`waited_ms`, in whole seconds, and never less than 0. Add it to each work item in `on` by the same rule of
shares, then clear `turn`.

### Rules settled for step 2

Settled on 2026-11-27 at the builder's questions. Where one of them differs from a sentence elsewhere in this
section, this one holds.

1. **A file that a command creates is marked `"unread": true`.** A command has no transcript path, so it cannot
   set the offsets. The first hook that sees the mark sets each file's offset to its size, as `SessionStart`
   does, and removes the mark. Without it the whole of a running session would land on the work item.
2. **A hook saves the input's `transcript_path` in the session file.** `on` and `off` need it.
3. **`on` and `off` settle before they change the set.** With a `transcript_path` and no `unread` mark, the
   command first reads, adds the tokens to the old set, and, when a turn is open, adds the turn's seconds so
   far to the old set and starts the turn's count again. Then it changes `on`. So a
   session that goes from 346 to 349 in the third minute of a turn gives three minutes to 346. (Until the
   review of step 3 "so far" was up to now; point 20 below makes it up to `last_record_at`.)
   **The side of the one model call that asks for `on` or `off` is not fixed.** It goes to the old set when the
   transcript has the call's first record at that read, and to the new set when it does not have it yet. No
   call is lost and none is counted twice. The turn's seconds are cut at `last_record_at` (point 20), so a
   part of the call's seconds can be on the other side than its tokens. The owner ruled on 2026-12-27 to keep
   it so (work item 664; row T-81 of the execution log has what was seen).
4. **`tally on` and `brigade`.** The child gets `HOME`, `PATH`, `CLAUDE_PID` and `CLAUDE_CONFIG_DIR`, and ten
   seconds. `ok`: the id is kept. `not_found`: exit 2, and no number of that command is added. Any other
   outcome (no team, no board, a timeout, an answer that is no JSON): the number is taken with an empty id and
   one line on stderr. A closed work item is taken. With no `brigade` on PATH, the number is taken.
5. **What the commands print.** `on` and `off` print the set after the command: `on: 346, 349` or
   `on: nothing`. `tally` prints that line, then for each key of the session's sums:

   ```text
   346 (on): 1 h 5 min
     claude-fable-5-2: 3 calls, input 10, output 200, cache read 4,000, cache write 50
   ```

   The key `""` prints as `no work item` and the model `""` as `model not given`. The cache write is the three
   kinds added. Under a minute is `0 min`. `fast calls 2` follows the calls when it is not 0. There is no one
   total of tokens: the kinds do not add up to a meaning. `tally report` prints the same lines without
   `(on)`; `tally report 346` prints that one, and `346: nothing counted` when there is none. The last line of
   `tally` and of `tally report` is always
   `counted from the transcripts; the calls Claude Code makes for itself are not in them`.
   `--json` prints `{"session_id", "on", "sums"}` for `tally` and `{"sums"}` for `tally report`, with the
   members of the file, and not that last line.
6. **`tally report` leaves out a session file** it cannot read or of another `"v"`, with one line on stderr
   (the file's name, no path), and exits 0.
7. **A session file that is no JSON, of another `"v"`, or of another `session_id` than its name** is an error:
   nothing is changed and the file is never written over. A command exits 1.
8. **Exit codes.** 2 for a usage error, a refused number and "not inside a session"; 1 for another failure;
   else 0.
9. **The lock** is `sessions/<key>.lock`, taken with `flock`, waited for at most five seconds, then an error.
   The lock file stays.
10. **The directories** `tally` and `sessions` are made with mode 0700. A symbolic link or a file in the place
    of either is refused, and one with another mode is set to 0700. A parent that Tally has to make is made
    0700; one that is there is left as it is. `HOME` unset is an error.
11. **Times** are RFC 3339 in UTC, in whole seconds. `calls` and `fast_calls` are shared like the tokens: one
    call over two work items is 1 and 0.
12. **`make build`** writes `bin/tally`, and `make check` runs `go test -race ./...`.
13. **The turn rules are functions of `internal/state`**, given the time and the reading. `tally hook` and the
    shape of a hook's input are step 3.

Settled for step 3 on 2026-11-27, at the builder's questions:

- **The hook's input.** At most 8 MiB is read from stdin. An input that is longer, is no JSON, or has no
  `session_id` or no `transcript_path` that is a text: one line on stderr, exit 0, nothing changed. The line
  is `tally: hook <event>: <what>`, and it names no path.
- **The event** is the argument of `tally hook`, in Claude Code's own spelling (`SessionStart`,
  `UserPromptSubmit`, `Stop`, `SubagentStop`, `SessionEnd`). The input's `hook_event_name` is not used. An
  argument that is none of the five: one line on stderr, exit 0.
- **The plugin.** `plugin/.claude-plugin/plugin.json` has the name `tally`, the version `0.0.0` and one line of
  description. `plugin/hooks/hooks.json` has the five hooks in the exec form:
  `"command": "${CLAUDE_PLUGIN_ROOT}/bin/tally"`, `"args": ["hook", "<event>"]`, `"timeout": 10`, no `async`.
  `plugin/bin/tally` is built by `make plugin-dev` and stays out of git.
- **A hook that makes the session's file** when the `subagents` folder cannot be listed writes it with the
  `unread` mark (point 14 below).
- **The live checks** run as E1's did: headless sessions with `--plugin-dir plugin`, in an empty working
  directory, with the outer session's `CLAUDE*` variables stripped. To see which hooks fired, E1's logging
  plugin is loaded beside Tally's with a second `--plugin-dir`; no log is built into Tally. The sessions write
  to the real `~/.local/state/tally`. When the evidence is taken, the session files of those test sessions are
  removed, by their session ids and no others, and so are the throwaway transcripts.
- **The comparison with `cost-state`** is made after a session has ended, from the last record of that type in
  its transcript. It needs a session of some size, on a model that is not the small one Claude Code uses for
  its own calls: at least twenty model calls, one subagent among them. Compare the output, the cache reads
  and the cache writes of that model.

Settled at the review of step 2, for the first commit of step 3:

14. **The baseline needs the listing.** When the `subagents` folder cannot be listed, the `unread` mark stays,
    nothing is counted, and the next hook tries again. Otherwise the files of that folder would be read from 0
    later.
15. **A session file with a negative number** in its sums or its seconds is no session file of this version:
    an error, never written over.
16. **No command that goes from one work item to another.** The skill of step 4 says: `tally on <the new one>`
    first, then `tally off <the old one>`. The moment between the two is then shared by both, and is on none
    the other way round.
17. **A path that is no valid UTF-8.** A subagent file with such a name is left out and named, as one that
    cannot be read. A transcript with such a path is an error of the reading. Nothing that cannot be written
    back is ever put in the session file.

Settled at the review of step 3 on 2026-11-27, for step 3b. The evidence is
[experiment E2](../../docs/experiments/E2-waits-forks-and-turned-back-stops.md). Where one of them differs
from a sentence above, this one holds.

18. **The time a tool call waits for the member is taken out of the turn.** A tool call waits for the member
    at a permission dialog, and at a question the session asks (`AskUserQuestion`). The turn is open all that
    time, and it is not work. The transcript shows it, in the record of the tool's result.
    - **In the reader.** Each file has a `call_at`: the `timestamp` of the newest record of type `assistant`
      read in that file. It is kept in the file's state with the record's own precision, because the result
      can be read in a later reading than its call.
    - A record of type `user` is **a person's answer** when its `permissionDecision` is an object whose `source`
      is a text that begins with `user`, or when its `toolDenialBeforeRun` is `true`. Nothing else makes one:
      a `source` of `config` is a rule's, and it takes no time out.
    - For a person's answer whose `timestamp` parses, in a file that has a `call_at` that is not after it: add
      the time from `call_at` to that `timestamp` to the reading's `waited`, and set the file's `call_at` to
      that `timestamp`. So two answers to one message never take the same seconds out twice.
    - **In the state.** A reading's `waited` is added to the open turn's `waited_ms`. With no turn open it is
      dropped (but for point 21). A turn that is closed or cut subtracts its `waited_ms`, and its seconds are
      never less than 0.
    - **What it leaves.** The time the tool itself ran after the member allowed it goes with the wait: nothing
      in the transcript tells the two apart. A question has no such time. And two subagents that each wait
      for the member at once take the seconds they share out twice. Both make the time a little less, never
      more.
19. **`SessionEnd` closes an open turn at `last_record_at`**, as it is after its reading, and never after now:
    the same as a prompt and a session's start. Only a `Stop` closes a turn at now.
20. **`on` and `off` cut the open turn at `last_record_at`**, as it is after the command's own reading: never
    after now, and never before `started_at`. The seconds before the cut, less `waited_ms`, go to the old set.
    Then `started_at` is the cut and `waited_ms` is 0. So a `tally` command that waits at its own permission
    dialog gives that wait to neither set: the wait is after the cut, and the command's result takes it out
    when it is read. The few seconds of the model call that asked for the command go to the old set up to
    the cut, and to the new set after it. How many go to each is not fixed (point 3).
21. **A `Stop` that another plugin's hook turns back.** The model then goes on with no prompt, and the `Stop`
    that ends it finds no turn. So: when a `Stop` closes a turn at now, the session keeps that time as
    `stopped_at`. A prompt, a session's start with the `source` `startup` or `resume`, and a session's end
    remove it. A `Stop` whose input has `stop_hook_active` `true` (any other shape of that member is `false`),
    and that finds no turn open and a `stopped_at`: adds the seconds from `stopped_at` to now, less this
    reading's `waited`, never less than 0, to the work items that are on, and sets `stopped_at` to now. Every
    other `Stop` with no turn open adds nothing. (Without it a turn of 11.4 seconds added 1: E2, case M.)
    Point 27 changes two things here: where the wait is taken out, and what such another `Stop` does.
22. **A call is counted once in a session.** In one reading the transcript is read first, then the subagent
    files in the order of their names. A message id that this reading has already counted from another file,
    or that is among the saved `last_ids` of another file, is not counted; it is remembered among this file's
    `last_ids` as a counted one is. (The file of a subagent of the type `fork` begins with a copy of its
    parent's message. Without this rule a session had 274 output tokens where Claude Code's own record had
    164: E2, case O.)
23. **A record older than the session's first reading is passed over.** The session file has `counted_from`:
    the time, in whole seconds, at which a hook made the file, or gave a file that a command made its
    baseline. The reader is handed it, and a record whose `timestamp` parses and is before it is passed over
    whole: no count, no `call_at`, no wait, no `last_record_at`. A record with no `timestamp` that parses is
    read as before. A session file without `counted_from` has no such limit. (A session made with
    `--fork-session` gets a transcript that does not exist at its first hooks and then holds the old
    session's records; so does a session that is resumed from another directory before Tally has a file for
    it. Without this rule a forked session that made one call had five: E2, case K.) The offsets of the
    baseline stay: they spare the reading of a long file.
24. **`/clear` starts a session with nothing on.** Tally does not carry `on` from the session that ended. It
    could: the two hooks have the same parent process and come within a second (section 3). But a member
    clears to go on with the same work as often as to start other work, the model that would run `tally off`
    no longer knows what is on, and time on the wrong work item is worse than time on none. The skill tells
    the model to run `tally on` again. Section 8 has the choice for the owner.
25. **What Tally still does not use.** No hook is added: not `PermissionRequest`, and not `PostToolUse`, which
    would run Tally at every tool call. Claude Code's own `turn_duration` is not read (section 3).

Settled at the review of step 3b on 2026-11-27, at the builder's five points, for step 3c:

26. **`last_record_at` is moved only by the model's work.** That is a record of type `assistant`, and a record
    of type `user` that has a `sourceToolAssistantUUID`: a tool's result (27,786 of the 27,788 results in this
    machine's files have it, and none of the 2,949 other records of type `user`). No other record moves it.
    Claude Code writes dated records while nobody works: a summary when the member is away, a local command,
    a queued prompt, a hook's attachment. After an Esc such a record would add its seconds at the next prompt,
    at a session's end and at a cut. (The builder found it: 209 of 838 session ends on Frank's machine have
    such a record a minute or more after the last call. In the replay of this machine's transcripts 11 turns in
    which the model did no work added 9 minutes that way.)
27. **Between a `Stop` and the `Stop` that follows a turn-back.** With no turn open and a `stopped_at`, a
    reading's `waited` moves `stopped_at` forward by that time; `stopped_at` can then carry a part of a second.
    So the `Stop` of point 21 takes no wait of its own: it adds the seconds from `stopped_at` to now. (Before,
    a reading between the two, such as a `SubagentStop`, dropped the wait, and an hour at a question in the
    turned-back part would have been added. The builder found it.) And a `Stop` that finds no turn open and
    whose `stop_hook_active` is not `true` sets `stopped_at` to now and adds nothing: it is a `Stop` like any
    other, and the time before it is no turned-back part. (Without that, a prompt whose hook was lost would
    leave an old `stopped_at`, and a turn-back after the next `Stop` would add everything since.)
28. **What points 21 and 27 leave**, named and not built. `tally on` and `tally off` between a `Stop` and the
    `Stop` that follows a turn-back cut nothing: the whole of that part goes to the set that is on at its end.
    And a turned-back part that ends with no `Stop` (the Esc key, the session's end) adds nothing. At those
    moments Tally cannot tell whether the model went on after the `Stop` or a prompt's hook was lost, and
    adding on that guess would add a wait whenever it was the second. The right way keeps the parts and their
    sets until a `Stop` with `stop_hook_active` confirms them. It is a later step (section 7, step 10), for
    when Tally is used with a plugin that keeps a session going through its `Stop` hook.
29. **The newest 8 ids of a file stay.** Point 22 has the window in its words: a copy that is read one reading
    later than its message, after nine more calls, in a reading that fell between the message and the fork's
    file.

Settled at the review of step 3c on 2026-11-27, for step 4. The evidence is
[experiment E3](../../docs/experiments/E3-what-makes-a-session-run-tally-on.md).

30. **The `SessionStart` hook hands the model one line.** A skill's description does not make every model run
    `tally on`: Frank's session measured that Fable 5.2 loads the skill and Sonnet 5.5 and Opus 5.5 never do,
    0 of 8. One line at the session's start does, on all three: 8 of 8 sessions, 24 of 24 turns (E3).
    - `tally hook SessionStart` prints one JSON object and a newline on stdout, with every `source`:
      `{"hookSpecificOutput":{"hookEventName":"SessionStart","additionalContext":"<the text>"}}`. No other
      hook prints anything.
    - The text is these words and no others:

      ```text
      Tally is installed in this session: it counts the time and the tokens of each work item. When you start work on a work item, first run `tally on <number>` with the Bash tool. Leave it on from turn to turn while the work on it goes on. Run `tally off <number>` only when that work item is finished or landed, or the user moves this session to other work. When you go from one work item to another, run `tally on` for the new one before `tally off` for the old one. Run each `tally` command as a Bash call of its own, never joined to another command.
      ```

    - The last sentence of the text is the review of step 4's. Without it Sonnet and Opus joined
      `tally on 346` to the turn's other commands in one call (`tally on 346 && touch … && ls`), which the
      builder saw. Such a call is allowed or refused as a whole, so a refusal of the other commands leaves the
      work item off: it happened in E3's first run. With the sentence every `tally` command was a call of its
      own, in 6 of 6 sessions on the three models.
    - When the session is on one or more work items, one sentence follows it, after a space:
      `It is on now: 346, 349.` After a compaction or a resume the model may no longer know what it turned
      on. With nothing on, nothing follows.
    - It is printed after the hook's reading and turn rule, and also when they failed: then with no
      sentence about what is on.
    - It costs about 115 tokens at each session start, in the sessions of a member who installed Tally and in
      no other. The invariant holds as it is written: a hook's stdout is the harness's, and this is what the
      harness reads.
31. **A `Stop` with `stop_hook_active` that finds no turn and no `stopped_at`** adds nothing and sets
    `stopped_at` to now, as every other `Stop` with no turn does. (In step 3c it returned with nothing set,
    so a session that Tally first saw in the middle of such a loop would count none of the loop's parts.)

Settled on 2026-11-28 for the steps 11 and 12, at the builder's eight questions on work item 540 and with the
owner's ruling on it ("A then C, but if there are Brigade changes then pause and discuss, otherwise
continue."). Where one of them differs from a sentence elsewhere in this section, this one holds.

32. **A sum keeps its work item's id.** In the first version a sum was kept under its number alone, and
    `tally report` added the sums of every session of the machine by number. But a machine can hold the
    boards of two teams, and both can have a work item 346: the two were added to one line, with no sign.
    The reviewing session found it on 2026-11-28, when the builder asked which board a report groups by.
    - `Sum` gets a member `"id"`, left out of the file when it is empty. In a session's file `sums` stays
      keyed by the number: one session is of one team, and so on one board.
    - When Tally adds seconds or counts to the sum of a work item that is on, and the sum has no id, the sum
      takes the id that the work item has in `on`, when that one is not empty.
    - When `tally on` gives a work item an id (a new entry of `on`, or an entry that had none), the session's
      sum of that number takes it too, when there is such a sum and it has no id.
    - A sum that has an id keeps it, whatever `on` says later. The sum of "no work item" never has one.
    - **What an id is.** 1 to 64 characters, each one a digit, a letter `a` to `z` or `A` to `Z`, `-` or
      `_`. Brigade's ids are 16 hex digits; the rule is wider so that another form does not break Tally,
      and narrow enough that an id can be printed. An id that `brigade` gives and that is anything else is
      taken as no id, with the line that an answer with no id has today
      (`tally: brigade gave no answer for work item <number>; it is taken without its id`). An id in a
      session's file that is anything else, in `on` or in `sums`, is read as no id; the file is no error.
    - A file that was written before Step 11 has sums with no id. It is read as it is, and `"v"` stays 1.
33. **`tally report` adds by number and by id.** A row is what all the sessions of the machine added to one
    work item. For each number:
    - when no sum of that number has an id, or all the ids are the same one: one row, with all the sums
      of that number added, the ones with no id too. Its id is that one id, or empty;
    - when the sums have two or more ids: one row for each id, in the order of the ids, and after them one
      row for the sums with no id, when there are any.

    "No work item" is one row. The rows are in the order of today's lines: by number, "no work item" last.
    - A number with one row prints as before: `346: 1 h 5 min`, then its model lines.
    - A number with several rows prints each with the first 8 characters of its id,
      `346 (id 9f3c1a20): 1 h 5 min`, and the row with no id as `346 (id not known): 12 min`. When two ids of
      one number begin with the same 8 characters, both print whole.
    - `tally report 346` prints every row of 346, and `346: nothing counted` when there is none.
    - `tally report --json` prints `{"rows": [...]}`, in the order of the printed rows. An entry is
      `{"number": 346, "id": "<the id, or empty>", "seconds": 3900, "models": {...}}`, with `models` as in
      a session's file, and `"number": null` for "no work item". With nothing counted: `{"rows": []}`.
      Until Step 11 it printed `{"sums": {...}}` by number; nothing was released with it.
    - `tally` and `tally --json` print a session's own sums as before; a sum that has an id shows it in
      `--json`.
    - **A limit that stays.** A sum with no id is added to the one id of its number, or stands as "id not
      known". Such sums come from a session that ran before Step 11, or from a `tally on` that got no
      answer from `brigade`. On a machine with two boards a sum like that can be on the wrong line.
34. **`tally report --by roadmap`, `--by tag` and `--by model`** (the owner's "A"). The counting and the
    session files do not change: the report groups the rows of point 33.
    - **The form.** `--by` takes the next argument as its word, and the word is `roadmap`, `tag` or `model`.
      `--json` goes with it. These are usage errors, with the usage text on stderr and exit 2: no word;
      another word; `--by=<word>`; `--by` twice; `--by` with a number (`tally report 346 --by tag`); `--by`
      with a command other than `report`. The usage text gets the line
      `tally report --by roadmap|tag|model [--json]   the same, in groups`.
    - **What Tally asks of Brigade**, for `roadmap` and for `tag`, one call after the other:
      `brigade work-item list --all --json` (the open work items), `brigade work-item list --closed --json`
      (the closed ones) and `brigade roadmap --json` (the roadmap items, in the roadmap's order). From work
      item 672 on, for `roadmap` alone, also `brigade work-item show <number> --json` for each roadmap item
      that ended, in the order of the third answer (ADR 0011). Each call
      is made as `tally on` makes its own (point 4 of "Rules settled for step 2"): the same four variables
      and no other, ten seconds, a process group of its own that is killed when the wait is over, at most
      8 MiB of the answer. One function makes every call to `brigade`, the one of `tally on` too.
      `--by model` asks Brigade nothing.
    - **What it reads of the answers**, and nothing else. Of each entry of `result.items` in the first
      two: `number`, `id`, `tags` (a list of texts) and `roadmap` (the number of the roadmap item the work
      item is under; the member is not there when it is under none). Of each entry of `result.roadmap` in
      the third, in the list's order: `number`, `id` and `title`. From work item 672 on, the same three of
      each entry of `result.ended`, the roadmap items that ended; the member is not there when none did. A
      roadmap item is in neither listing: it is known from the third answer alone. Read on 2026-11-28 on Brigade 0.61.0,
      team appshapes: 170 open, 116 closed, 18 roadmap items; 56, 41 and 23 KB. Of the page of a roadmap
      item that ended: the `id` of each entry of `result.carries`, the work items under it. A work item that
      is there, and whose entry in a listing has no `roadmap`, gets that roadmap item's number.
    - **The board is there** when all three answers are JSON with `"ok": true` and the list named above, and
      by roadmap item also when the page of each roadmap item that ended is JSON with `"ok": true`.
      With no `brigade` on PATH, or when one answer is anything else (no team, no board, a timeout, no
      JSON, an answer cut at the cap): there is no board. Then the command prints the rows of
      `tally report` and its last line, byte for byte, and on stderr the one line
      `tally: brigade gave no board; the groups are missing`, and exits 0. (Until Step 9b that was all
      that `tally report` prints. Since then `tally report` also prints Claude Code's own total, and a
      report in groups prints nothing of it, with a board or with none: point 46 holds, and ADR 0006
      supersedes ADR 0004 in this.)
    - **Which board.** The board is the one that `brigade` gives the session that runs the command: the
      board of the session's team, which is the team of the directory the session started in, whatever
      the directory of the command. Outside a session there is no board: `brigade work-item` answers
      `"ok": false` with the code `config`, because it finds its session through `CLAUDE_PID`. So the
      groups need a session: the model runs the command, or a member types `! tally report --by tag`
      there. (Until the build of Step 12 this point said "the board of the directory where the command
      runs". The builder measured it on Brigade 0.62.0 and the review saw the same: from an empty
      directory inside a session the answer is the session's board, and with the session's variables
      taken out there is none.)
    - **Which rows are of this board.** A row with an id is of this board when a work item or a roadmap
      item of the answers has that id. A row with no id is of this board when one of them has its number.
      Every other row, but "no work item", is "not on this board".
    - **By roadmap item.** The first line is `by roadmap item, on the board of this session's team`. Then one
      block for each roadmap item that has a row, in the roadmap's order: the rows of the work items under
      it, and the roadmap item's own row when a session was on it. Then, by number, a block for each
      roadmap number that a work item names and the third answer does not have. From work item 672 on, the
      roadmap items that ended stand among these, by number, each with its title. Then the blocks
      `under no roadmap item` and `not on this board`, each only when it has a row. Then `no work item` as
      `tally report` prints it, when there is one, and the last line.
    - **By tag.** The first line is `by tag, on the board of this session's team`. One block for each tag that
      has a row, in the order of the tags' names. A work item with two tags is in both blocks. Then the
      blocks `no tag` (work items of this board that have none), `roadmap items` (the rows of roadmap
      items: the answers give no tags for them) and `not on this board`, each only when it has a row. Then
      `no work item`. Then, only when a row is in two or more blocks, the line
      `a work item with several tags is in several blocks: the tag blocks do not add up`. Then the last
      line.
    - **A block** is a header, the model lines of everything in it added up, and one line for each of its
      rows, in the order of point 33:

      ```text
      roadmap 344 "Usage and cost for each work item": 2 work items, 6 h 12 min
        claude-fable-5-2: 31 calls, input 120, output 9,400, cache read 512,000, cache write 3,100
        346: 1 h 5 min
        349: 5 h 7 min
      ```

      A tag's header is `tag brigade: 2 work items, 6 h 12 min`. The others are `under no roadmap item: …`,
      `no tag: …`, `roadmap items: …` and `not on this board: …`. One row is `1 work item`. The time is
      the rows' seconds added, printed as everywhere. The model lines are those of `tally report`, in its
      order. A row's line is its number, with `(id …)` as in point 33 when the number has several rows,
      and its time; a row's own model lines are not printed. No sum of all tokens and no percent: the
      kinds stay apart.
    - **A title or a tag is a teammate's words, and a model reads the report.** Only a roadmap item's
      title is printed, and only cleaned: every run of white space becomes one space, a line feed, a
      carriage return and a tab being white space; every other character of the Unicode classes Cc and Cf
      (control and format characters) is taken out, and taking one out never leaves two spaces side by
      side ("a", a space, U+200B, a space, "b" is `a b`); the white space at the two ends goes; a `"`
      becomes `'`; and what is over 80 characters is cut and ends in `...`. So "line one", a line feed and
      "line two" print as `line one line two`. It stands in double quotes after the number. A roadmap item
      with no title, or one the third answer does not have, prints as `roadmap 344`. A tag's name is
      cleaned the same way and cut at 40 characters, so that ` brigade` and `brigade` are one block; a
      tag that is empty after it is passed over, and a work item whose tags are all passed over is in
      `no tag`. In Step 12 a tag's name stands with no quotes; **from Step 13 on it stands in double
      quotes too**, `tag "brigade": 2 work items, 6 h 12 min`, because the review of Step 12 gave a work
      item the tag `x: 99 work items, 9 h 0 min` and its header read
      `tag x: 99 work items, 9 h 0 min: 1 work item, 2 min`. A work item's title is never printed.
      **A limit that stays:** a character that does not show and is of neither class (a variation
      selector, U+3164, U+115F, U+2800) stays, so two tags can look the same and be two blocks.
    - **By model.** The first line is `by model`. Then one model line for each model, with the counts of
      all rows added, in the order of `tally report` and with the two spaces in front that a model line
      has there. No time: seconds are kept for a work item, not for a model. Then the last line.
    - **`--json`.** `{"by": "roadmap", "board": true, "groups": [...], "rows": [...]}`, and the same with
      `"tag"`. `rows` is the list of point 33. A group is
      `{"kind": "roadmap", "key": "344", "title": "...", "seconds": 22320, "models": {...}, "rows": [...]}`,
      in the order of the printed blocks, its `rows` as in point 33. `kind` is `roadmap` for a roadmap
      item's block, `tag` for a tag's, and `other` for the rest; `key` is then the roadmap item's number as
      a text, or the tag's cleaned name, or one of `none` (under no roadmap item, or no tag),
      `roadmap_items` and `not_on_board`. So a tag that is named `none` is told from the block `no tag`.
      `title` is the printed title, or empty. "No work item" is in no group: it is the
      entry of `rows` with `"number": null`. With no board: `"board": false` and `"groups": null`. By
      model: `{"by": "model", "models": {...}, "rows": [...]}`, with no `board` and no `groups`.
    - **Limits that stay**, which the step's decision record names: a row with no id is matched by its
      number; the groups are those of one board, the one of the session's team, and outside a session
      there are none; a title, a tag and a roadmap item are what the board says when the report runs, not
      when the work was done.

Settled on 2026-11-28 at the builder's questions on Step 11:

35. **A key of `sums` is `""` or a work item's number as Tally writes it**: digits alone, no sign, no zero in
    front, and over 0. A session's file with another key (`abc`, `0`, `0346`, `+346`), or with an entry of
    `on` whose number is not over 0, is no session file (`ErrNotASession`), as a file with a negative count
    is. Tally writes no such file, so one that holds it was changed by something else; and a row's number
    has to be a number.
36. **An answer of `brigade` with `"ok": true` and an empty id** prints no line, as before Step 11: the work
    item is taken with no id. The line of point 32 is for an id that was given and is no id.
37. **In a session's file the member `id` of a sum stands first**, before `seconds`.

Settled at the review of Step 11 on 2026-11-28:

38. **When a session's file is read, a sum with no id takes the id that its number has in `on`**, when that
    one is an id. A file of the first version holds ids in `on` and none in its sums, and a session mostly
    ends with its work items still on. Without this rule the report gave such a sum a row with no id: the
    review wrote a file with 777 on, with an id, and its row had none. With it, most of what was counted
    before Step 11 has its id, and Step 12 matches it to a board by that id and not by its number. It is
    Step 11b. A sum that has an id keeps it, and "no work item" never has one, as in point 32.
39. **An answer with `"ok": true` is never "not found".** `not_found` refuses a number only in an answer with
    `"ok": false`. (The builder's finding: an answer with `"ok": true`, an id that is no id and that error
    code was refused with exit 2. Brigade sends no such answer today.)
40. **A row's seconds stop at the largest number**, as a count does, and never wrap. A session's own sum is
    not guarded so: no use reaches it, and a file with a negative sum is refused when it is read.
41. **Two entries of one number in `on`** are read as they are. Tally writes no such file. The shares then go
    to one sum and add up to the whole, so no rule refuses it.
42. **A checkout that is not joined to its team** gets no answer from `brigade`: every sum of its sessions
    has no id, and the one sign is the line on stderr at `tally on`. It is the limit of point 33, and the
    README says so when Tally is released (step 5).

Settled at the review of Step 12 on 2026-11-28:

44. **A test holds a rule, never a stopwatch.** `TestWritersAtOnceLoseNothing` of step 2 lets eight
    writers add to one session's file, 25 times each, and each of them waits for the lock for the five
    seconds of the product. On a machine under heavy load a writer waits longer, and the test fails; the
    builder saw it at a load average of 16 to 75, also on a commit with none of its changes. What the test
    is for is that no write is lost. So in this test the wait for the lock is two minutes, a hang catcher
    and no bound, and the test says so in a comment; `TestLockIsGivenUpOn` is the test of the wait. A test
    that fails now and then is corrected for good or taken out, never run again until it passes.

Settled at the review of Step 13 on 2026-11-28, at the builder's findings:

45. **Small rules of the board's counts**, as they were built:
    - A roadmap item is never counted, also if a later Brigade puts one in a listing: an entry of a listing
      that has the id or the number of a roadmap item is left out of the counts.
    - A roadmap item whose number is not over 0 has no block.
    - **A roadmap item that ended** (work item 672, ADR 0011). The two listings leave out the number of a
      closed roadmap item, and Brigade means it so (its ADR 0027): so Tally asks for the page of each
      roadmap item that ended. When one of these calls gives no answer, there is no board. The report would
      otherwise put that work in `under no roadmap item`, and nothing would say that this is wrong. A page
      with no `carries` is a roadmap item with no work under it. What a listing says of a work item holds
      over a page.
    - In `--json`, `on_board` stands after `title`.
    - A `created_at` that is after the command's clock counts as created in the last 30 days: another
      machine's clock can be ahead.
    - A block's header counts its rows, the roadmap item's own row too; the line under it counts the
      board's work items. The two numbers are of two kinds and can differ.
    - **Limits that stay**, which ADR 0005 names: `created_at` is read with Go's `time.Parse`, which takes
      a few texts that RFC 3339 does not allow; a work item that is closed between the two listing calls
      is in both answers and is counted two times in that one report; and `finished` of
      `brigade roadmap --json` is not "closed" (it differed on 7 of 18 roadmap items), so the counts are
      compared with its `total` alone.

Settled on 2026-11-28 for the steps 9a and 9b, with the owner's ruling of that day (section 8, point 0; work
item 541) and the facts of experiment E4:

46. **Claude Code's own total for a session.** Only Tally changes: the owner agreed on that condition. If
    the build finds that it needs a change in Brigade, it stops.
    - **What is kept.** A session's file gets a member `claude_code`, left out when there is none:
      `{"models": {"<model>": {"input": ..., "output": ..., "cache_read": ..., "cache_write": ...}}}`. For
      each model of a record's `modelUsage` they are `inputTokens`, `outputTokens`, `cacheReadInputTokens`
      and `cacheCreationInputTokens`. Nothing else of a record is kept: no cost, no duration, no line
      count. (From step 16 on the cost of the whole session is kept too: point 48.)
    - **Which record.** A line of the transcript itself, never of a subagent's file, with the `type`
      `cost-state`, a `sessionId` that is the session's own id, and a `modelUsage` that is an object. A
      record of which one of the four counts of one model is not there, or is no whole number of 0 or
      more, is passed over whole. Of two records in one reading the later line wins. A new record takes
      the place of the one kept.
    - **Only for a session that Tally counted from its start.** A session's file gets
      `"from_start": true` when the hook `SessionStart` with the source `startup` or `clear` makes it, and
      at no other time; the member is left out when it is false. A record is kept only in a file that has
      it. Why: a forked session's record holds another session's tokens too (E4); so does the record of a
      session that Tally first saw at a resume, at a prompt or at a command. A file that was written
      before step 9a has no such member, so the sessions from before have no total.
    - **When the kept total goes.** When a reading counts a model call on a line of the transcript after
      the record's; and when any later reading counts a model call, in any file. The session went on,
      and the total is older than the counts; Claude Code writes a new one at the next end. A reading
      that counts no call leaves it.
    - **`ended_at`.** The hook `SessionEnd` sets it to now, in whole seconds; the hooks `SessionStart` and
      `UserPromptSubmit` take it away. It is left out of the file when it is not set.
    - **The late reading.** At `/clear` the record comes after the last hook of its session. So
      `tally report`, in each of its forms, first brings the ended sessions up to date: for each session
      file that has `ended_at`, and whose transcript is larger than the offset that the file holds for
      it, it does one reading under the session's lock, as a hook's reading, with no turn rule. What
      such a reading counts goes to the work items the session was on, as with any reading. It does not
      wait for a lock: a session whose lock is held, or whose transcript cannot be read, is left as it
      is, with no line, for the next report. After the reading the offset is the file's size, so the
      next report reads nothing. A report can be run from another session, or from none: the rule of
      `invariants.md` on what Tally reads was amended by the owner for this, on 2026-11-28 (section 8,
      point 7), and Step 9a's commit carries the new words.
    - **Small rules of the build**, settled at the builder's findings. A `SessionStart` that cannot make
      the baseline leaves a file with `unread` and no `from_start`: a later hook makes the baseline, and
      the calls before it are not counted. A late reading that changes nothing writes no file. A
      transcript whose last line has no line feed keeps its offset under its size, so each later report
      opens that session's lock and reads that line again: it costs one small reading for each report,
      and it is left so.
    - **What `tally report` prints**, with no number and no `--by`, after the rows and before the last
      line, when one session or more has a kept total:

      ```text
      Claude Code's own total, of 2 sessions:
        claude-haiku-5-5: input 1,170, output 14, cache read 0, cache write 0
        claude-sonnet-5-5: input 24, output 1,082, cache read 483,229, cache write 44,407
      counted in their transcripts:
        claude-sonnet-5-5: input 24, output 332, cache read 339,135, cache write 44,370
      not in the transcripts, on no work item:
        claude-haiku-5-5: input 1,170, output 14, cache read 0, cache write 0
        claude-sonnet-5-5: input 0, output 750, cache read 144,094, cache write 37
      ```

      (The numbers are made for the example: the totals of two sessions added, and their counts added.)

      The first block is the kept totals of those sessions added, by model. The second is what Tally
      counted in those same sessions, on all their work items and on "no work item", by model: `input`,
      `output`, `cache read`, and `cache write` as the three kinds of it added. The third is the first
      less the second, for each model of either and each kind; a model that one of them does not have
      counts as 0 there. A number below 0 is printed with its sign: Tally then counted more than Claude
      Code did, and that is a fault to report. The models are in the order of `tally report`. `1 session`
      for one. No time is printed: the record's durations are not kept.
    - **The sessions with no total.** After that block, or in its place when no session has a total, one
      line when one session file or more has none: `31 sessions have no total of Claude Code's` (and
      `1 session has no total of Claude Code's`). They are still running, or ended with no record, or
      were not counted from their start.
    - **`tally report --json`** gets a member `claude_code`, always:
      `{"sessions": 2, "sessions_without": 31, "models": {...}, "counted": {...}, "not_in_transcripts": {...}}`,
      each of the three by model with the four counts. With no kept total the three are `{}`.
    - `tally report <number>`, `tally report --by ...` and `tally` print nothing of it, and their `--json`
      has no such member. The late reading runs for all forms of `tally report`, and not for `tally`.
    - **The last line** of a report stays as it is: it is still true.
    - **Limits that stay**, which the step's decision record names. A session that a signal ends, and one
      that still runs, has no record. The record is Claude Code's own and is not documented: one that is
      not as this point says is passed over, and then that session has no total. A transcript that is
      removed before a late reading takes its record with it. The total is by model and for the whole
      session: it says nothing of a work item, and no part of it is given to one.

Settled on 2026-11-28 for step 5, with the owner's rulings of that day on work item 542 (section 8, points 2
and 3, and the comments on the work item) and the facts of experiment E5:

47. **A release that others can install.** Only this repository changes. A release is the owner's to call:
    the steps 5a to 5c make one possible and cut none (with Steps 5a.1 to 5a.4, 5b.1, 5b.2 and 5c.1, the
    corrections of the reviews).
    - **What a member gets.** The plugin's files of the last release's commit, and that release's binary
      from this repository's release page. Nothing of what `master` holds since. Brigade's marketplace
      names its plugin by a path on the default branch, and installs took unreleased skills that way
      (2026-11-27). Tally starts with the pin that E5 measured.
    - **The marketplace file** is `.claude-plugin/marketplace.json`, with the name `tally`, the owner
      `appshapes` and one plugin, `tally`, whose source is
      `{"source": "git-subdir", "url": "https://github.com/appshapes/tally.git", "path": "plugin", "sha": "<the release's commit>"}`.
      Only the release's last step writes it. It is not in the tree before the first release, so nothing
      can be installed before. A member adds the marketplace with no branch: `appshapes/tally`.
    - **The version** is in `plugin/bin/VERSION` and in `plugin/.claude-plugin/plugin.json`, the same in
      both, and it is `0.0.0` until the first release. Every release changes it: Claude Code finds an
      update by the version, not by the commit (E5, answers 4 and 7).
    - **The binaries** of a release are four files, `tally_<version>_<os>_<arch>`, for `darwin` and
      `linux`, `arm64` and `amd64`, built with `CGO_ENABLED=0`, `-trimpath`, `-buildvcs=false`, the
      toolchain of `go.mod` forced, and `-ldflags "-s -w -X main.version=<version>"`, so that the bytes
      depend on the source and the version alone. `plugin/bin/checksums.txt` has one line for each,
      `<64 hex digits>  <file name>`, in the order of the names; it is empty at `0.0.0`.
    - **`tally version`** prints `tally <version>`, and `tally 0.0.0-dev` for a build with no version given.
    - **The launcher** is `plugin/bin/tally`, a POSIX `sh` script, committed with mode 100755. The hooks
      and the model's commands run it; it runs the binary. In this order:
      1. It finds its own directory, through symbolic links. `HOME` not set: as in line 8 below.
      2. **A developer's binary first.** When `$HOME/.local/state/tally/dev-binary` is a regular file,
         and no symbolic link, whose first line is an absolute path of a regular file that can be run, it
         runs that file with every argument and its stdin untouched. `make dev-on` builds `bin/tally` and writes the pointer
         with mode 0600; `make dev-off` removes it; `make plugin-dev` is `dev-on` and then
         `claude --plugin-dir plugin`.
      3. It reads `VERSION`: one line of digits, letters, `.`, `+` and `-`, which begins with a digit or
         a letter, and with no text in a second line. Anything else, or `0.0.0`: as in line 8, with `tally: not released: run make dev-on in a checkout of the repository`.
      4. The platform, from `uname -sm`: `Darwin` or `Linux`; `arm64` or `aarch64` is `arm64`, `x86_64` or
         `amd64` is `amd64`. Any other: as in line 8.
      5. The binary's place is `$HOME/.local/state/tally/bin/<version>/tally`. When it is there and can be
         run, the launcher runs it. That is all a warm call costs.
      6. **A cold call of a hook never waits.** `hook SessionStart` starts the download in the
         background, with its three standard streams on `/dev/null`, prints the start line and exits
         0. Every other hook prints nothing and exits 0.
         - **The start line** is what the binary's `SessionStart` hook prints for a session that is on
           nothing (point 30), byte for byte: the one JSON object and a newline. The launcher holds it
           as a literal, and a test holds the two equal.
         - It is printed when this call started the download, and when it found one running (a lock
           that is new). Where the launcher cannot go on (line 8), a hook prints nothing.
         - Why (found on 2026-11-28 by the reviewing session that took the review over, before the
           build; until then this line said "prints nothing"): only the `SessionStart` hook tells the
           model about Tally, and without the line Sonnet 5.5 and Opus 5.5 never run `tally on` (E3).
           The first session after an install, and the first after every update, would have been a
           whole session on no work item. With the line the model runs `tally on` as in any session,
           and that command waits for the download when it is not done (line 7).
         - So the first session after an install or an update is told at its start, and it counts from
           the first hook that finds the binary. It is not counted from its start, so it has no total
           of Claude Code's (point 46).
      7. **A cold call of a command downloads and then runs.** The download: the asset's line must be in
         `checksums.txt`, or nothing is fetched; then
         `curl -q -fsSL --proto =https --tlsv1.2 --max-time 120` from
         `https://github.com/appshapes/tally/releases/download/v<version>/<file name>` into a new file in
         the binary's directory, made with mode 0700 inside a directory of mode 0700; its SHA-256, by
         `shasum -a 256` or `sha256sum`, must be the line's; then it is renamed into place. A file that
         does not match is removed and never run. One download at a time: a directory
         `<version>.lock` made with `mkdir` is the lock, and one older than ten minutes is taken over. A
         command that finds a newer lock waits until the binary is in its place, for 130 seconds at most.
         - **`-q` is curl's first argument**, or curl does not obey it: with it, curl reads no config
           file. Without it, curl reads a `.curlrc` that it finds through `CURL_HOME`, `XDG_CONFIG_HOME`
           or `HOME`, and such a file can name more URLs and the files to write them to. Measured on 2026-11-28 by the
           reviewing session, on curl 8.7.1 on macOS: with the flags as they were, a `.curlrc` with a
           `url` and an `output` line wrote a second file where the config said; with `-q` first, only
           the wanted file was written. The builder's agent review found it by reading, before the push
           of Step 5a.
         - **curl alone, and no `wget`** (the reviewing session's answer of 2026-11-28 to the builder's
           question). One tool with exact flags, and line 8 when it is not there. `wget` has flags of
           its own and a config file of its own. Not measured: that a plain Debian or Ubuntu desktop
           has no curl. The README's "Install" section says that Tally needs curl (Step 5c).
         - **Settled by the build of Step 5a, and accepted at its review.** The download holds the lock,
           so a new file (`.tally.*`) that it finds in the binary's directory is one that a killed
           download left: it removes it. A command that waits tries the lock again each second: when
           the other download ended with no binary, the lock is free, and the command fetches by
           itself. After it took the lock, a command looks for the binary one time more before it
           fetches.
      8. **When it cannot go on:** a hook prints nothing and exits 0, always. A command prints one line
         on stderr that begins `tally: ` and exits 1.
      9. **Limits**, measured or read at the review of Step 5a on 2026-11-28. None is built around.
         - **The lock's age.** `find -mmin +10` takes a lock over from eleven minutes on macOS and from
           ten minutes with the GNU tools: a lock of ten and a half minutes was kept on macOS and taken
           over in a Debian container.
         - **A download that was ended with KILL** leaves its lock and its new file. Until the lock is
           that old, a `hook SessionStart` prints the start line and fetches nothing, and a command
           waits its 130 seconds and stops with one line. Measured.
         - **A signal to the download's shell alone** is obeyed when its `curl` ends, 120 seconds at
           most; the lock and the new file are removed then. A signal to the whole group ends `curl`
           too. Measured with TERM.
         - **A signal in two moments leaves the lock**, also after Step 5a.1's line 5. In a command:
           between the `mkdir` that makes the lock and the next word, `held=1`. In a cold
           `hook SessionStart`: between that `mkdir` and the traps of the background download, where the
           hook's own shell has no trap. Measured on 2026-11-29 by the agent review of this text, with a
           stand-in for `mkdir` that sends
           TERM after it made the lock, in bash 3.2, dash on macOS and on Debian, and busybox: the
           command ended with 1, the hook with 143, and the lock stayed. Then the lines on KILL above
           hold.
         - **A signal during a command's last `tidy` is lost.** From the first line of that `tidy` to
           the line after it, `trap -`, the shell ignores HUP, INT and TERM. The launcher then runs the
           binary, which gets the signals as before. Measured by that review with TERM at the last
           `rmdir`.
         - **bash 3.2 can print one warning** on stderr, `run_pending_traps: bad value in
           trap_list[15]`, when a signal comes in the moment before `tidy` ignores it. The agent review
           of this text saw it in a loop of its own, 55 times in 301 signals, and not in the launcher.
           In the background download, stderr is `/dev/null`.
         - **INT does not stop the background download.** A shell ignores INT in a background
           command, and its `curl` keeps that. So Ctrl-C in the session's terminal leaves the download
           to run to its end, and the download's trap for INT never runs. Measured on 2026-11-29 with a
           background shell that has the launcher's traps, in bash 3.2, dash on macOS and on Debian,
           and busybox. HUP and TERM run the trap.
         - **Two calls that find one old lock in the same moment** can both take it: the second removes
           the lock that the first has just made, and then the first's new file. What follows for the
           first depends on the moment. When its `curl` had already made the file, the first finds no
           file to check, and a command stops with the line of a file that does not match. When its
           `curl` had not yet written, `curl` makes the file again, with the mode 0600: the checksum is
           right, the file goes into the binary's place, and it cannot be run, so that call ends with
           the shell's own error and the exit code 126. The next cold call then fetches again, because
           the launcher takes only a file that can be run. Read in the script, and the second case
           measured by the agent review of this text with curl 8.7.1; the whole race was not run: it
           needs a lock of that age and two cold calls in one moment.
         - **`$HOME/.local` and `$HOME/.local/state`** get the mode 0700 when the launcher is the first
           to make them. Measured.
         - **The binaries of older versions stay** in `$HOME/.local/state/tally/bin/<version>`. Nothing
           removes them; the README says where they are (Step 5c).
         - **The download can outlive its session**: Claude Code does not wait for it, and does not end
           it when a headless session ends (section 3). So it also runs when no session of that member
           runs, for two minutes at most.
         - **A member with no `curl`** is told nothing by a hook: no start line comes, so the model
           never runs `tally on`. Only a `tally` command prints the line (Step 5c's README).
    - **Nothing else is sent.** The launcher makes one download of one file of this repository's
      release, for each version, and one more only after a fetch that did not put the binary in its
      place. In a download, `curl` follows GitHub's answer to a second address. The download's address
      names the release's version, the machine's system and its processor type; `curl` sends its own
      name and version; and GitHub sees the machine's network address, as for each download. Nothing
      of a session goes out, no count, and no name of a member or of a work item (corrected at the
      review of Step 5c.1, 2026-11-29; the text before said "one request" and "It sends no fact of
      the member or of a session", which Step 5c.1's line 1 took out of the pages).
    - **The release's steps**, in `scripts/release.sh`, run as `make release version=<v> work_item=<n>`:
      1. It refuses, with one line, and changes nothing: a version that is no `<n>.<n>.<n>`, or that is
         `0.0.0`; a tree that is not clean, untracked files too; a branch other than `master`; a
         `master` that is not origin's; a tag `v<v>` that is there, here or on origin; no section
         `## [<v>]` in `CHANGELOG.md`; no green run of `ci.yml` on the commit (a run in progress is
         waited for).
      2. It writes the version into the two files, builds the four binaries (`make cross version=<v>`),
         and writes `plugin/bin/checksums.txt`.
      3. `make push message="<n>: Release <v>"`. It waits for a green run of `ci.yml` on that commit.
         When line 2 changed nothing, because a run before this one stopped after this push, it
         commits nothing and goes on from the wait.
      4. `git tag -a v<v> -m v<v>` on that commit, and `git push origin v<v>`.
      5. It waits until `release.yml` has published the release.
      6. It writes the marketplace file with that commit, and
         `make push message="<n>: Point the marketplace at <v>"`. From then on members get the release.
         `make release-pin version=<v> work_item=<n>` is this line by itself, for a release that
         stopped before it. It refuses, with one line, unless the tree is clean, the branch is `master`
         and origin's, the tag `v<v>` is on origin with its commit in `master`, and the release `v<v>`
         is published with its five files.
      After line 6 it prints the board's step, and runs none of it (Step 14, ADR 0009; the lines
      on the release to come, ADR 0012). The step is no
      line of the release. `make release-pin` by itself prints it also.
      With `DRY_RUN=1` it does line 2 in a copy of the tree and prints lines 3 to 6 and the board's step.
    - **A release that stopped** (written on 2026-11-28, before the build of Step 5b; the text before
      had no way on from a stop). The line that a stop prints says which of these it is.
      - *The run on the release commit is red, and no tag is made.* For a test that fails now and
        then: run the job again, then the same command again. For a fault: take the release commit
        back with `git revert` and `make push`, mend the fault, and release again under the same
        version.
      - *The tag is pushed and `release.yml` failed.* Nothing is published and the marketplace is not
        moved: members stay where they were. The tag stays, because the ruleset lets a release tag be
        neither changed nor deleted. The next try is the next version.
      - *The release is published and `release-pin` stopped* (made exact in Step 5c.2, 2026-11-29; the
        text before said "and the marketplace is not moved", and `release-pin` can stop after the
        marketplace's commit came to origin). A line of `release-pin` that begins `STOPPED` says where
        the marketplace is and what comes next: `make release-pin`, or a `git push` of a marketplace
        commit that is made and that origin does not have. Any other line of it is a refusal, which
        changed nothing. The release's own line says only what is sure: the release is published.
      - *A signal ended it* (Step 5c.1, 2026-11-29). From line 2 on, the stop's line says where the
        release stood. Before the release commit, the three files are put back. At the push of the
        tag, the script asks origin: with no tag there, the tag is taken away here; with the tag
        there, the way on is `make release-pin`. One limit: a push that a signal ended can come to its
        end on origin after the script asked. The line then says that origin has no tag, and the same
        command then refuses a tag that is there. `release.yml` runs for that tag, and
        `make release-pin` is the way on.
    - **The release workflow**, `.github/workflows/release.yml`, on a tag `v*`: the tag's commit is on
      `master`, and `ci.yml` is green on it; `plugin/bin/VERSION` and `plugin.json` hold the tag's
      version; `make cross` gives the checksums that are committed, byte for byte; then it publishes
      the release with the four binaries and `checksums.txt`: made as a draft, and published when the
      five files are on it. A step that fails publishes nothing and takes its draft away. A run that
      is lost can leave a draft. A run that a person starts again for that tag takes it away first.
      Else it stays until a person removes it (corrected at the review of Step 5b, 2026-11-29; the
      text before said "leaves no draft"; Step 5b.1's line 6 builds it).
      **Started by hand it is a rehearsal and never publishes** (made exact on 2026-11-28; the text
      before said "with `dry_run`, on any commit", and no commit at `0.0.0` can pass the lines about
      the version and the checksums). It takes one input, `version`, which stands in the place of the
      tag's version, and it runs on the branch it is started on. The line about `master` and `ci.yml`
      is printed and not held, because a rehearsal's commit is on a scratch branch. Every other line
      is held, and the last step prints what it would publish.
    - **`make checksums-check`**, in `make check` (corrected on 2026-11-28, before the build of Step
      5b. The text before held a fresh build on every commit: that fails at the first commit that
      changes the source after a release, because the committed checksums are the release's and not
      that tree's. And it held the marketplace's commit to the newest tag: that fails between a
      release's tag and its last step.)
      - `plugin/bin/VERSION` and `plugin.json` hold one version.
      - At `0.0.0` the checksums file is empty.
      - At any other version the file has that version's four lines, in the order of the names. When
        the clone knows the tag `v<version>`, the file is that tag's, byte for byte: the release's
        binaries are the tag's source, and `release.yml` held them to it. When the clone does not know
        that tag, a fresh `make cross` of that version gives the file: that is the release's own
        commit, before its tag. So a clone with no tags fails after a release, with one line that
        says to fetch them; CI's checkout fetches the whole history and the tags.
      - When the marketplace file is there: it is the form above, and its `sha` is the commit of a tag
        `v*` that the clone knows. When that tag is not the one of `plugin/bin/VERSION`, the check
        prints one line that begins `behind:`, with the two versions, and passes: that is the state
        between a release's tag and its last step, and after a release whose workflow failed.
    - **What is the owner's**, and no step does it: to make the repository public, after a session of
      Frank's has read it for what should not be public and reported to him (until his word of
      2026-11-28 the reading was his own session's: section 8, point 8); to call the first release; to
      protect the release tags by a ruleset (done: `protect-release-tags` is there since 2026-11-27, and it
      forbids a change and a removal of a tag `v*`).
    - **Not in it**: Windows; a listing in Brigade's marketplace; a signature beside the checksums; a
      way to install with no network. Each needs the owner's word.

Settled on 2026-11-28 for step 13, with the owner's rulings on work item 540 (his "C", and the sentence of
`invariants.md`: section 8, point 6):

43. **The board's counts in `--by roadmap` and `--by tag`.** They are the board's own numbers, for all
    members, and not this machine's: the report says so, and never adds the two kinds together.
    - **Where they come from.** The three answers of point 34, and one member more of each entry of
      `result.items`: `created_at`, a time as RFC 3339 text. No call more, and nothing of Brigade
      changes. From work item 672 on, by roadmap item, the pages of point 34 also say which work items are
      under a roadmap item that ended.
    - **What is counted**, for a set of work items: how many there are, how many are open (they are in
      the first answer), how many are closed (in the second), and how many were created in the last 30
      days: `created_at` is not more than 30 times 24 hours before the command's clock. A `created_at`
      that is no such time counts in the first three and not in the fourth. The number 30 is fixed: no
      option.
    - **Which sets.** For a roadmap item: the work items under it, and never the roadmap item itself. For
      a tag: the work items that have it. For `under no roadmap item`: the work items under none. For
      `no tag`: the work items with no tag.
    - **Every roadmap item and every tag of the board gets a block**, also one that no row is in. By
      roadmap item: all of the roadmap, in its order; then, by number, the roadmap numbers that a work
      item names and the third answer does not have; then `under no roadmap item`, when the board has
      such a work item or the block has a row. A roadmap item that ended is one of the board's too: it has
      its block and its counts from work item 672 on, among the second kind, by number. By tag: every tag of
      the board, in the order of the names;
      then `no tag`, by the same rule. `roadmap items`, `not on this board` and `no work item` are as in
      point 34 and have no counts.
    - **The lines.** After the report's first line comes one line more:
      `time and tokens are this machine's; the lines "on the board" count the board's work items, for all members`.
      A block's header is as in point 34 when it has a row, and `roadmap 344 "Usage": nothing counted` or
      `tag "brigade": nothing counted` when it has none; such a block has no model lines and no rows. Right
      after the header of a block that has counts comes

      ```text
        on the board: 12 work items, 5 open, 7 closed, 3 created in the last 30 days
      ```

      with `1 work item` for one.
    - **`--json`.** A group that has counts gets
      `"on_board": {"work_items": 12, "open": 5, "closed": 7, "created_last_30_days": 3}`; the other
      groups have no such member. A group with no row has `"seconds": 0`, `"models": {}` and
      `"rows": []`.
    - **With no board** nothing changes: the plain report and the one line, as in point 34.
    - **Not in it**, by the proposal the owner ruled on: the days a work item was in each list, and the
      date it was closed. Brigade gives them only as sentences, and Tally reads no fact out of a sentence.

Settled on 2026-12-28 for step 16, with Frank's rulings of that day on work item 545 (section 8, point 15):

48. **The usage page.** `tally report --page` writes one HTML file that shows this machine's token totals, its
    models, Claude Code's own cost, and the tokens by hour and by day. Only Tally changes.
    - **The sums by hour.** A session's file gets a member `hours`, left out when it is empty:
      `{"2026-12-28T21": {"input": ..., "output": ..., "cache_read": ..., "cache_write": ...}}`. The key is a
      clock hour in UTC. The cache write is the three kinds of it added. An hour sum is the session's: it names
      no work item and no model, and it has no seconds.
    - **Which hour.** The hour of the `timestamp` of the record that the reader counts the call from. It is never
      the hour of the hook: one turn can last over several hours, and the late reading of point 46 can come days
      later. A call whose record has no `timestamp` that parses is counted as before, and is in no hour. A file
      whose reading fails gives no hours, as it gives no counts.
    - **What is refused.** A session file is no session file (`ErrNotASession`) when a key of `hours` is not
      written as above, or when a count in it is negative.
    - **The cost.** The member `claude_code` of point 46 gets `cost_usd`: the record's `totalCostUSD`. It is kept
      and taken away together with the total. The cost of each model is not kept.
    - **When a session has no cost.** `cost_usd` is left out when `totalCostUSD` is not there, is no number, or
      is below 0. It is also left out when the record's `hasUnknownModelCost` is `true`. Assumption, from the
      name of the member: Claude Code then has no price for a model, and its figure is too low. No record with
      `true` was seen. With any other value, or without the member, the cost is kept. In each case the tokens of
      the record are kept as before. A cost of 0 is a cost. In a session file, a `cost_usd` below 0 makes it no
      session file.
    - **Nothing is filled in for the time before.** A session file from before this step has sums and no hours,
      and a kept total and no cost. No transcript is read a second time for them.
    - **The command.** `tally report --page` goes with no number, no `--by` and no `--json`: with one of them it
      prints the usage and exits 2. It needs no session and does not call `brigade`. It does the late reading
      of point 46 first, as each form of `tally report` does.
    - **The file** is `report.html` in Tally's directory, mode 0600. It is written as a session's file is: whole,
      atomically, and with no symlink followed. Each run replaces it. The command prints its path and nothing
      else. When Tally's directory is not there, the command makes it, and the page shows zeros.
    - **What is on the page**, in this order:
      1. When it was made, in the machine's time zone, and that it shows this machine's counts.
      2. The totals: calls, input, output, cache read, cache write. They are the rows of `tally report` added.
      3. A table by model, in the order of `tally report --by model`: the same five numbers, and the model's
         share. The share is of all tokens, the four kinds added, in percent with one decimal. With no tokens
         at all a share is 0.0%.
      4. Claude Code's own cost, in a block of its own: the kept costs added, in US dollars with two decimals,
         with the number of sessions that have one and the number that have none. The block says three things:
         the figure is Claude Code's and not Tally's; it is for whole sessions and for no work item; and it
         includes calls that Tally does not count. When no session has a cost, the block says so and shows no
         figure.
      5. The last 24 hours: one line for each clock hour, the hour of the command and the 23 before it. A line
         has a bar for all its tokens, and the four numbers. The longest bar is the table's largest line.
      6. The last 30 days: the same, one line for each calendar day, today and the 29 before it. The number 30
         is fixed.
      7. How many tokens are in no hour, when there are any: the totals less every hour sum, also the sums that
         are older than 30 days. The page says that these tokens were counted before Tally kept hours, by an
         older Tally, or from a record with no time.
      8. The last line of `tally report`.
    - **Hours and days are the machine's.** The page shows an hour of the file in the machine's time zone. An
      hour sum belongs to the day in which its hour starts. Limit: where the time zone is not whole hours from
      UTC, a line begins at, for example, 14:30, and up to one hour of a day can be in the day beside it.
    - **What the page loads.** Nothing. It has no script, and its style is in one `<style>` element. A
      `Content-Security-Policy` in the file permits inline style and nothing else. A bar is an SVG `rect` with a
      `width` attribute. The program still has no network code. A model's name is printed cleaned, as in
      point 46, and escaped by `html/template`: the name comes from a transcript.
    - **What stays as it is, byte for byte**: what `tally`, `tally report` and each `--by` and `--json` of them
      print. So neither the hours nor the cost are in `tally report --json`.
    - **An older Tally on the same files.** A Tally from before this step passes over the two new members, and
      drops them when it writes the file. The counts stay right. The page then shows those tokens as in no hour,
      and that session as one with no cost.
    - **Not in it**: a cost for each model, a table of work items, hours by model, an option for the number of
      days, and a browser that the command opens. Each needs the owner's word.

49. **The subscription limits on the usage page.** A member's subscription to Claude Code has a limit for five
    hours and one for a week. The page of point 48 shows how much of each is used. Only Tally changes.
    Experiment E6 has what was measured.
    - **The source** is a hooks module, a JavaScript file of the plugin that Claude Code calls at an event of its
      own: `plugin/hooks/limits.js`, which `hooks.json` names under `modules`. It hears one event,
      `session.measure`, which Claude Code raises after a turn and when a limit moves by a whole point.
    - **What the module does.** It takes the entries of the event's `rateLimits` whose percentage or reset time is
      another than at the event before. When there is one or more, it starts the plugin's own launcher, by its
      whole path `${$.plugin.root}/bin/tally`, with the arguments `hook Limits`, those entries as JSON on stdin and
      ten seconds of time. It hands on nothing else of the event, and it passes the event on as it came. It keeps
      the last list in its memory and nothing else, writes no file, has no timer and draws nothing. When the call
      fails, the turn goes on.
    - **Why only the changed entries.** An event comes for other reasons too, also when one limit leaves the list.
      It then has the other figures of the session's last answer, and those can be older than what another session
      has reported since.
    - **What the program keeps.** One file `limits.json` in Tally's directory, written as a session's file is:
      `{"v": 1, "limits": {"five_hour": {"percent_used": 42, "resets_at": "...", "read_at": "..."}, "seven_day":
      {...}}}`. `read_at` is the time of the call, by Tally's clock. A limit of the input replaces the kept one of
      its kind. A kept limit that the input does not have stays, with its own `read_at`. There is no earlier
      value, no session and no account in the file.
    - **What is taken.** The input is a list, with the cap of a hook's input. An entry counts when its `kind` is
      `five_hour` or `seven_day`, its `percentUsed` is a number from 0 to 100, and its `resetsAt` is a time. With
      no reset time nobody could say when the figure is out of date. Every other entry is passed over:
      `spend_limit` too, which a gateway estimates. With no entry that counts, nothing is written.
    - **A file that is no limits file** (another `v`, another shape, over its cap), or that cannot be read, counts as no file: the page shows
      no limit, and the next report writes it new. It holds no sums, so nothing is lost.
    - **On the page**, after Claude Code's own cost, in a block of its own with a table: the limit's name (as on
      Claude Code's `/usage` screen: "Current session (5 hours)", "Current week (all models)"), the percentage
      used with a bar, when the limit starts again, and when it was read. Times are the machine's, with the zone.
      The block says that the figures are Claude Code's, each for the account of the session that reported it last.
    - **A limit whose `resets_at` is past** shows no percentage and no bar. Its line says that the limit has
      started again since it was read.
    - **What the page says is missing**: the week for one model and the monthly spend, which Claude Code gives to
      no plugin and shows on its `/usage` screen; and the limits of other harnesses, which Tally does not count.
      With no kept limit the block says when limits come: after a turn of a session that is signed in to a
      subscription, on a Claude Code that loads hooks modules.
    - **An older Claude Code**, or one in which the vendor has turned modules off, passes over `modules`. The five
      hooks go on, and there are no limits (E6).
    - **What stays as it is, byte for byte**: what `tally`, `tally report`, each `--by` and each `--json` print.
      `tally report --page` calls no harness for the limits: it shows what is kept.
    - **Limits of this design.** A report that does not arrive (a cold cache, a lock that is held, a start that
      fails) is not repeated: the limit is written when it changes next, or when another session reports it.
      A module that Claude Code loads again has forgotten its last list, so it can hand on an older figure one time.
      With two accounts on one machine, the last one that reported a limit is shown.
      The interface of a hooks module is not in the pages of Claude Code's documentation that were read, so it can
      change with a release: then no limits come, and the counting is as before.
    - **Not in it**: a history, a warning near a limit, the lines in `tally report`, the limits of Codex CLI (its
      session file has the week: E6), and anything drawn in the terminal. Each needs the owner's word.

### The commands

- `tally on <number>...`: adds each number to `on`. If `brigade` is on PATH, it first runs
  `brigade work-item show <number> --json`; a number the board does not have is refused with exit 2, and the
  work item's `id` is kept. Without `brigade`, any positive number is taken.
- `tally off [<number>...]`: takes the numbers out of `on`; with none, empties it.
- `tally`: prints the session's work items and, for each, its time and its tokens. `--json` prints the same as
  JSON.
- `tally report [<number>] [--json]`: adds up every session file on this machine and prints each work item's
  time and tokens, by model. From Step 11 on a line is a row: a number and an id (point 33).
- `tally report --by roadmap|tag|model [--json]`, from Step 12 on: the same rows in groups (point 34).
- `tally report --page`, from Step 16 on: writes the usage page and prints its path (point 48).
- `tally hook <event>`: for the hooks.

A command finds its session in `CLAUDE_CODE_SESSION_ID`. With that variable unset it prints
`tally: not inside a session` and exits 2, except `tally report`, which needs no session.

Time is printed as hours and minutes (`1 h 5 min`). Tokens are printed in full, with a thousands separator.

### The skill

What makes a model run `tally on` is the line that the `SessionStart` hook hands it (point 30), not this
skill: two of three models never load a skill for it (E3). The skill is for a member who types `/tally:work`,
and for what the line does not say.

One skill, `plugin/skills/work/SKILL.md`, that tells the model: run `tally on <number>` when it takes a work
item, `tally off <number>` when it stops work on it, several can be on at once, and `tally` shows the user
what was counted. When the session goes from one work item to another: `tally on <the new one>` first, then
`tally off <the old one>` (point 16). A new session has nothing on, and so has a session after `/clear`: when
the work on a work item goes on there, run `tally on <number>` again (point 24). Brigade's skills are not
changed.

## 5. The steps

### Step 0. Prove first

**Done on 2026-11-27**, by the owner's session `reviewer-session-usage-rjae`:
[experiment E1](../../docs/experiments/E1-what-a-hook-sees.md), with its driver and its throwaway plugin in
`scripts/experiments/E1-what-a-hook-sees/`. Its findings are in sections 3 and 4 above. Two of them changed
the design: tokens are read at every hook, and a `Stop` with a running subagent leaves the turn open.

Two points stay open because they need a person at a terminal: what the Esc key fires, and what `/clear` does
to the session id. Neither holds step 1 or step 2. Measure both in step 3, in the live session, and add them
to the report.

### Step 1. The reader

**Do.** Start the module with `go mod init github.com/appshapes/tally`, on the Go version that Brigade's
`go.mod` names, and with no dependency outside the standard library unless the owner agrees to one. Then
`internal/reader`: given a transcript path and the saved offsets, return the counts by model, the new offsets
and the time of the last record. Take `count` and its test from Brigade's removed build (section 6)
and add the subagent files, the sums by model and the two kinds of cache write. Write fixtures by hand in
`internal/reader/testdata/`: no real transcript goes into the repository.

**Done when.** `go test ./internal/reader/` passes with a test for each line below.

- A message written as three records with one id counts once.
- A transcript with a `subagents` folder gives the calls of both.
- Two models in one turn give two sums.
- A 5-minute and a 1-hour cache write land in their own counts.
- A `<synthetic>` record, a line that is not JSON and a line over the cap are skipped and the rest is counted.
- A second read from the saved offsets returns nothing; after one more line is appended it returns that call.
- A file shorter than its offset is read from the start.
- A last line with no newline is not counted until its newline arrives.
- A usage with no `cache_creation` object puts its cache write in `cache_write_unsplit`.
- A record with no model is counted under `""`, and a call whose `speed` is `fast` adds to `fast_calls`.
- A transcript that does not exist gives an empty reading and no error; one that is a directory gives an
  error.
- The time returned is the newest timestamp read, also when the newest record is not the last line.
- A subagent file that is a symbolic link is left out.

`make check` now also runs `go vet ./...` and `go test ./...`. `.github/workflows/ci.yml` has one job, named
`check`, on `ubuntu-latest`, with Go as `go.mod` names it, and it runs `make check`. The owner's reviewing
session adds that job's name to a ruleset on `master` once it is green.

### Step 2. The state and the commands

**Do.** `internal/state` (the session file, the lock, the atomic private write) and the commands of section 4,
without the hooks.

**Done when.** Tests pass for each line below, and the built `bin/tally` shows the same by hand.

- `on 346 349`, then `off 346`, leaves 349.
- A number that `brigade` does not know is refused with exit 2. Use a fake `brigade` on PATH in the test.
- 240 seconds and 1,000,001 input tokens over two work items give 120 seconds each, and 500,001 and 500,000
  tokens.
- With nothing on, a turn's counts go to `""`.
- Counts that are read with no turn open are added all the same.
- A `Stop` with a running task of `type` `subagent` leaves the turn open. The prompt that follows closes it
  at `last_record_at` and opens a new one, and the next `Stop` with none running closes that one at now.
- A `Stop` with a running task of `type` `shell` alone closes the turn.
- A prompt that arrives with a turn open closes that turn at `last_record_at`, never at now, and opens a new
  one. With `last_record_at` before the turn's start, the turn adds 0 seconds.
- A session's start with a turn open closes it at `last_record_at`: a turn left open a day ago adds no day.
- The session file has mode 0600 and its directory 0700; a symlink in its place is refused.
- Two writers at once lose nothing. Run the test with `-race`.
- `tally` outside a session prints `tally: not inside a session` and exits 2.
- A file that a command made is marked `unread`; the first hook rule that sees it sets the offsets to the
  files' sizes and removes the mark, and nothing of the transcript before that is counted.
- `off 346` and `on 349` in the third minute of an open turn: 346 has the seconds and the tokens up to the
  command, 349 what comes after.
- An unknown number among several refuses the whole command with exit 2. A `brigade` that times out, or
  answers no JSON, lets the number in with an empty id and a line on stderr.
- A session file of another `"v"` is never written over, and `tally report` leaves it out with exit 0.
- The lock is given up on after five seconds, with an error.
- A `subagents` folder that cannot be listed is left out, and the transcript is counted.

### Step 3. The hooks and the plugin

**Do.** `tally hook <event>` for the five hooks, `plugin/.claude-plugin/plugin.json`,
`plugin/hooks/hooks.json`, and `make plugin-dev`, which builds `plugin/bin/tally` and starts Claude Code with
`--plugin-dir plugin`.

**Done when**, in a live session, with the outputs in the work item's comment:

- Two turns a few minutes apart add the turns' seconds, and not the wait between them.
- A turn that uses a subagent adds the subagent's calls. Check the sum against a count made by hand from the
  files.
- With 346 and 349 on, a turn adds to both; after `off 346`, the next turn adds to 349 alone.
- For a session that was started with Tally installed, never resumed, and then ended: set Tally's counts for
  it, added over its work items and by model, beside the `modelUsage` of the `cost-state` record at the end
  of its transcript. They will not be equal (section 3): for the session's own model, Tally's should be
  between 90 and 100 percent of the record's output, cache reads and cache writes, and never more. Put both
  sets of numbers in the comment. More than the record is a fault of Tally to find before the step is done.
  Under 90 percent: look for a cause in Tally first (a file that was not read, a hook that did not run), and
  say what you found.
- A `SessionStart` whose `source` is `compact`, in the middle of a turn: the turn stays open, and the `Stop` at
  its end closes it at now. Say in the report which hooks a compaction fired, if one could be made.
- A turn that starts a subagent which runs for about fifteen seconds after its parent's `Stop`: the time
  added covers the subagent's run, and its calls are counted.
- An interrupted turn is counted at the next prompt. Say in the report which hooks the Esc key fired.
- After `/clear`: say in the report which session id the hooks and `CLAUDE_CODE_SESSION_ID` then carry.
- A hook given broken JSON on stdin exits 0, prints nothing on stdout, and the next turn is counted in full.
- With the plugin not installed, a session runs no code of Tally and writes no file: show that
  `$HOME/.local/state/tally/` does not change.

**Built on 2026-11-27** by Frank's session (commit 89f51b0) and reviewed that day by the owner's session. The
build holds every line above: the review ran the live checks again and had the same numbers, Tally's counts
equal to Claude Code's own record in a session of 25 calls. The review then tried what the list does not
name, and found five faults that are the plan's, not the build's
([experiment E2](../../docs/experiments/E2-waits-forks-and-turned-back-stops.md)). They are step 3b.

### Step 3b. The corrections of the review of step 3

**Do.** Points 18 to 23 of section 4, in `internal/reader`, `internal/state` and `cmd/tally`. No new hook, no
new command, no new file. The four new members of the session file are left out when they are empty, and
`"v"` stays 1.

**Done when** `make check` passes with a test for each line below, and the live lines show the same.

- A person's answer 90 seconds after its call, in a turn of 92 seconds: the turn adds 2 seconds. The same for
  a result with `toolDenialBeforeRun`. A result whose `source` is `config` takes nothing out.
- Two person's answers to one message, 60 and 120 seconds after the call: 120 seconds are taken out, not 180.
- A call that is read in one reading and its answer in the next: the wait is taken out.
- A wait that is longer than the turn so far gives 0 seconds, never less. A wait that is read with no turn
  open changes nothing.
- The Esc key in a turn, an hour of nothing, then the session's end: the hour is not added.
- `tally off 346` that waited an hour at its own dialog: 346 has the seconds up to the call. The set after it
  has what comes after the answer, and the hour is on neither.
- A `Stop` that closes a turn after 1 second, then a `Stop` with `stop_hook_active` `true` ten seconds later:
  11 seconds in all. The same second `Stop` with `stop_hook_active` `false`, or after a prompt in between,
  adds nothing of that time.
- A subagent file that begins with a copy of a message the transcript holds: the call is counted once. Also
  when the copy is read one reading later than the message.
- A transcript that turns up with four calls older than `counted_from` and one newer: one call is counted, and
  the old records move no time and take no wait out.
- A session file of the build before, with none of the four new members, is read, used and written.

Live, with the scripts of E2 (`scripts/experiments/E2-waits-forks-and-turned-back-stops/`), on the built
plugin:

- `run.py <dir> sonnet KMO`. Case K: the forked session has one call, its own. Case M: Tally's seconds are
  within 2 of the session's seconds, not 1. Case O: Tally's output, cache reads and cache writes are the
  `cost-state` record's, and not more.
- `terminal.py <dir> 20` (it needs `tmux`; without it a person types the same with `terminal.sh`). The cases
  `permission` and `question`: what Tally added is within 3 seconds of Claude Code's own `turn_duration` for
  that turn. The case `esc`: no more than 9 seconds. The case `reject`, then `/clear`: the session's end adds
  no more than 3 seconds.
- Step 3's `live.py` again, cases B and D: equal to the count by hand, and never more than the record.

Remove the test sessions' files and transcripts afterwards, as in step 3.

**Stop and ask if** a point of 18 to 23 cannot be built as it is written, or a live line does not hold.

**Built on 2026-11-27** by Frank's session (commit 5d20251) and reviewed that day by the owner's session. The
build holds every line above; the review ran the live lines again on another machine with the same results.
It also replayed that machine's own transcripts through the built hook, with the records' times as the clock
(E2, "The replay"): in 331 turns that a typed prompt started, what Tally adds is Claude Code's own figure
within 1.3 seconds in 99 of 100, and in none more than 3 seconds over it. The builder's review found four
holes in the points as they were written, and they are step 3c.

### Step 3c. Two corrections of the review of step 3b

**Do.** Points 26 and 27 of section 4, in `internal/reader`, `internal/state` and `cmd/tally`. And in
`cmd/tally/main.go` the function `change` has two variables named `now`: give the list of work items a name
of its own.

**Done when** `make check` passes with a test for each line below.

- A call at second 10, then a record of type `system` at second 200 and a record of type `user` with no
  `sourceToolAssistantUUID` at second 300: `last_record_at` is second 10, and the next prompt closes a turn
  that was open there. A record of type `user` with a `sourceToolAssistantUUID` at second 20 moves it to 20.
- A `Stop` that closes a turn at second 1, a call at 2, its person's answer at 3602, a `SubagentStop` at 3604,
  a `Stop` with `stop_hook_active` `true` at 3611: 11 seconds in all, not 3611.
- A `Stop` that closes a turn at second 1, a `Stop` at 3600 that finds no turn and has `stop_hook_active`
  `false`, a `Stop` at 3610 with `stop_hook_active` `true`: the last adds 10 seconds, not 3609.

Live: `terminal.py <dir> 20` and `run.py <dir> sonnet M` again, with the bounds of step 3b.

Step 3c and step 4 are built one after the other, two commits, with no review between them: write to the
owner's session after both.

**Step 3c was built on 2026-11-27** by Frank's session (commit d762733) and reviewed that day. The replay ran
again on it: the turns with a `Stop` are as before, and the turns with none add nothing more than their
work. One small thing is left for step 4's commit: point 31.

### Step 4. The line at the session's start, and the skill

**Do.** Point 30 of section 4, and point 31. The skill of section 4, with a plain description: what Tally
is, and that a member can ask what was counted; no word that tells a model to put it before other skills.
And in `README.md`, under a heading of its own, how a member uses Tally in a checkout of this repository:
`make plugin-dev`, the four commands, and one line that says a member who is asked to allow each `tally`
command can allow them all (`Bash(tally *)`), so that no `tally` command waits for them. The driver for the
live line is E3's `run.py`; step 3's `live.py` gets no case for it.

**Done when** `make check` passes with a test for each of the first three lines, and the live line holds.

- `tally hook SessionStart` prints the one object of point 30, with each of the sources `startup`, `resume`,
  `clear` and `compact`, and the sentence about what is on when something is. The other four hooks print
  nothing.
- A `SessionStart` whose reading fails still prints the line, with no sentence about what is on, and exits 0.
- A `Stop` with `stop_hook_active` `true`, no turn and no `stopped_at`: adds nothing; a second one ten
  seconds later adds 10 seconds.
- Live, on the built plugin, which now says the line itself:
  `python3 scripts/experiments/E3-what-makes-a-session-run-tally-on/run.py <dir> sonnet opus claude-fable-5-2 --no-line`.
  In each of the six sessions: the first turn runs `tally on 346` before any other tool, and 346 is on after
  it; the second runs `tally on 349` before `tally off 346`, and 349 alone is on after it; the third runs
  `tally off 349`, and nothing is on after it.

**Stop and ask if** a session of the live line does otherwise. Say which model and which turn.

**Built on 2026-11-27** by Frank's session (commit fa57463) and reviewed that day. The build holds every line
above, and the builder's eighteen turns were all right. It saw one more thing in them, and it is step 4b.

### Step 4b. One more sentence in the line

**Do.** The text of point 30 has a last sentence since the review of step 4: "Run each `tally` command as a
Bash call of its own, never joined to another command." Put the text of point 30 as it is now into
`cmd/tally/hook.go` and into its test.

**Done when** `make check` passes, and the live line of step 4 holds again, with one thing more: in each of
the six sessions every `tally` command is a call of its own. In the driver's output that is an entry of
`did` that reads `tally: tally on 346`, with nothing after the number.

Then the first version is done: write the landing comment on work item 538 and move it to the board's list
for finished work. Closing it is the owner's.

**Built on 2026-11-27** by Frank's session (commit 4dd2915) and reviewed that day by the owner's session,
which ran every live check of steps 3 to 4b once more on that commit. **The first version is done**, and work
item 538 is in Done since then.

**After step 4 the first version is done.** Stop there. Every later step needs the owner's word.

The steps below have it (section 7 says for which, in which order, and under which work item). They are
worked as section 1 says: one at a time, each one reviewed by the owner's session before the next is started.
A step's output goes in a comment on its own work item.

### Step 11. A sum keeps its work item's id (work item 540)

A correction of the first version, before the wider report: point 32 has why. It changes what a session's
file holds, so it is small on purpose and comes alone.

**Do.** Points 32 and 33 of section 4, in `internal/state` and `cmd/tally`. `state.Total` gives way to a
function that gives the rows of point 33 in their order; `state.Keys` stays, for the order of one session's
own sums. Nothing of `internal/reader` changes, and no hook's turn rule.

**Done when** `make check` passes with a test for each line below, and the live lines hold.

- A session that is on 346 with the id `aaaaaaaaaaaaaaaa`: after a `Stop` that adds seconds and counts, the
  file's sum of 346 has that id.
- `tally on 346`, a call, and `tally off 346`, all inside one turn: the sum of 346 has the id. (The settle of
  `off` gives it before the set changes.)
- A sum of 346 that was made with no id, because `brigade` gave none; then `tally on 346` gets the id: the
  entry of `on` and the sum both have it afterwards.
- A sum that has an id, in a file whose `on` says another id for that number: after a hook the sum has the
  id it had.
- A file as the first version wrote it, with sums that have no `id`: it is read, a hook adds to it, it is
  written, and no error comes. Its `"v"` is 1.
- `brigade` gives an id of 65 characters, an id with a space, an id with a control character: each is taken
  as no id, with the one line on stderr, and the number is on. A file that holds such an id in `on` or in
  `sums` is read with that id empty.
- Rows, each case as two or three session files. (a) 346 with the same id in both: one row, printed
  `346: …`. (b) Ids `aaaaaaaaaaaaaaaa` and `bbbbbbbbbbbbbbbb`: two rows, `346 (id aaaaaaaa): …` then
  `346 (id bbbbbbbb): …`, each with its own time and model lines. (c) One id and one sum with no id: one
  row, printed `346: …`, with both added. (d) Two ids and one sum with no id: three rows, the last
  `346 (id not known): …`. (e) Two ids that begin with the same 8 characters: both print whole.
- In each case of the line above, the seconds and every count, added over all rows, are the same numbers
  added over all the sums of the session files.
- `tally report 346` in case (b) prints both rows. `tally report 346 --json` gives two entries.
- `tally report --json` prints `{"rows": [...]}` in the order of the printed rows; the entry of "no work
  item" has `"number": null`; with no session file it prints `{"rows": []}`.
- Every test of the steps 1 to 4b passes, changed only where it read `{"sums": ...}` from
  `tally report --json`, held the bytes of a session's file whose sum now has an id, or called
  `state.Total`. Say in the landing comment which tests were changed, and how.
- Live, the counting did not change:
  `python3 scripts/experiments/step-3-live-checks/live.py <dir> sonnet ABCDEG` gives what step 3 asks of
  those cases, within step 3's bounds.
- Live, on a machine that holds the boards of two teams which both have one number: in a session of each
  team run `tally on <that number>` and one short turn. Then `tally report <that number>` prints two rows.
  Put the two lines in the landing comment, with the ids' first 8 characters. Where no such machine is at
  hand, say so; the tests then stand alone.

**Stop and ask if** a test of an earlier step fails for a reason other than the three of the line above; or
a session's file would need a new `"v"`.

**Built on 2026-11-28** by Frank's session (commit 7d32d56) and reviewed that day by the owner's session. The
build holds every line above but the live line with two boards, which was not run: at Frank's word no test
session runs in the other team's repository. The review stood in for it on the built command, with two
stand-ins for `brigade` that give two ids for one number: two rows, a third for a session with no `brigade`,
two ids that begin alike printed whole, and the rows equal to the files in seconds and tokens. And one real
session on this machine, on the team's board: `on` and the sum of 540 hold the id that the builder's machine
has for it. What the review found is point 38, and it is Step 11b.

### Step 11b. A sum with no id takes the id of `on` when the file is read (work item 540)

**Do.** Point 38 of section 4, in `internal/state`, where a session's file is read, after its ids were
checked. Nothing else.

**Done when** `make check` passes with a test for each line below.

- A file with 777 in `on` with an id, and a sum of 777 with none: `tally report 777 --json` gives the row
  that id. After a hook of that session the file holds the id in the sum.
- A file whose sum of 777 has an id, and whose `on` says another id for 777: the sum keeps its own.
- A file whose entry of `on` has no id, or one that is no id: the sum stays with none.
- A file with a sum of "no work item" and something on: that sum has no id after the read.

It is one commit, built right before Step 12. No review is waited for between the two: write after Step 12.

### Step 12. The report by roadmap item, tag and model (work item 540, the owner's "A")

**Do.** Point 34 of section 4, in `cmd/tally`. The collection and the session files do not change. Write
ADR 0004 in the same commit: that Tally reads the board's listing and the roadmap for a report, the owner's
ruling on work item 540 in his words, what is read of the answers, and the limits that point 34 names. Add
the command to the README's list.

**Done when** `make check` passes with a test for each line below, and the live lines hold. The tests give
Tally a `brigade` of their own on PATH, as the tests of `tally on` do, that answers the three calls from
files and writes down each call and its environment.

- Each of the six usage errors of point 34 exits 2 with the usage text on stderr and nothing on stdout.
- **By roadmap item**, with this board: roadmap items 520 "Later" (first in the roadmap) and 344 "Usage"
  (second); open work items 346 (under 344, tag `brigade`), 349 (under 344, tags `brigade` and `server`) and
  501 (under none, no tag); the closed work item 300 (under 520, tag `cavalry`). And these rows: 300, 344,
  346, 349, 501, 777 and "no work item". The output is, line for line: the first line; the block of 520
  with 300; the block of 344 with 344, 346 and 349; `under no roadmap item` with 501; `not on this board`
  with 777; `no work item`; the last line. The test holds the whole text.
- **By tag**, same board and rows: `tag brigade` with 346 and 349, `tag cavalry` with 300, `tag server` with
  349, `no tag` with 501, `roadmap items` with 344, `not on this board` with 777, `no work item`, the line
  about several tags, the last line. With 349 under one tag only, the line about several tags is not
  printed.
- A work item under a roadmap number that the third answer does not have: its block is `roadmap <number>`,
  with no title, after the roadmap's own blocks.
- A block's time is its rows' seconds added, and each count of its model lines is its rows' counts added.
  By roadmap item every row is in one block: the blocks and "no work item" add up to what `tally report`
  prints in all.
- **By id.** Two rows of 346, one with an id that the board has and one with an id it does not have: the
  first is in its block and the second in `not on this board`, each printed with `(id …)`. A row of 346
  with no id, and a board that has 346: it is in 346's block.
- **A title** with a line feed, an escape character (U+001B), a right-to-left override (U+202E), a `"` and
  100 characters prints on one line: a space where the line feed was, the other two gone, `'` for the `"`,
  and cut at 80 characters with `...`. A title with white space at its two ends prints without it. A tag
  of 60 characters with a control character prints cleaned and cut at 40; ` brigade` and `brigade` are one
  block; a work item whose only tag is white space is in `no tag`.
- **No board**, each one a test: no `brigade` on PATH; `brigade` exits 1 with no output; the second call
  answers `{"ok": false}`; one answer is no JSON; one answer has no `result.items`; one call does not come
  back (the test sets the wait to 100 milliseconds, and no process of it is left). In each: stdout is byte
  for byte that of `tally report`, stderr has the one line, the exit code is 0. With `--json`:
  `"board": false`, `"groups": null`, and `rows`.
- **By model**: `brigade` is not called (its record of calls is empty); one model line for each model,
  with the counts of all rows added; no time.
- **`--json`** for each of the three words is the object of point 34, and its groups are in the order of
  the printed blocks.
- The child of each call has `HOME`, `PATH`, `CLAUDE_PID` and `CLAUDE_CONFIG_DIR` and no other variable.
- `tally`, `tally report`, `tally report 346`, `tally on`, `tally off` and the hooks do what they did after
  Step 11: their tests pass unchanged.
- Live, in a session in a checkout of a team with a board: `tally report --by roadmap`, `--by tag` and
  `--by model`, each also with `--json`. Check ten rows by hand against `brigade work-item show`: the
  roadmap item and the tags are the board's. Say how long the three calls took together.
- Live, in a session that started in a directory with no team: `tally report --by tag` prints the plain
  report and the one line. Run it with a headless session and read the command's output from its
  transcript.
- Live, outside a session: the builder ran the command in the checkout with every `CLAUDE` variable taken
  out, as a member's terminal has it. It prints the plain report and the one line, because `brigade`
  answers with the code `config`. The review saw the same answer of `brigade`. No variable is added.

**Stop and ask if** an answer of `brigade` lacks a member that point 34 names; or the three calls take more
than five seconds together on the real board; or anything asks for a change in Brigade, of any size: the
owner's words are "if there are Brigade changes then pause and discuss".

**Steps 11b and 12 were built on 2026-11-28** by Frank's session (commits 29eea67 and bb8f459) and reviewed
that day by the owner's session. The build holds every line of both. The review read the change whole, ran
the gate, and tried the built command three ways. On the real board of team appshapes, with session files
of its own: it worked out the groups by itself from `brigade`'s three answers, and they were Tally's, for
`--by roadmap` and `--by tag`: the blocks in the roadmap's order, a roadmap item's own row in its block, a
row with a foreign id for a number of the board in `not on this board`, a row with no id matched by its
number, and the blocks adding up to the rows. On a stand-in board with hostile words: a title with a line
feed, an escape character, a right-to-left override, a quote, a tab and 100 characters printed on one line
as point 34 says, and a work item's title was never printed. And with no board, five ways, one of them a
call that prints its answer and never ends: the plain report, byte for byte, the one line, exit 0, ten
seconds for the one that hangs, and no process left. What the review found is small and is in points 34
(a tag in quotes) and 44, and in the two steps below.

### Step 12b. One test of step 2 no longer holds a stopwatch (work item 540)

**Do.** Point 44 of section 4, in `internal/state/state_test.go`, and nothing else. One commit.

**Done when** `go test -race -count=20 -run TestWritersAtOnceLoseNothing ./internal/state` passes, and
`make check` passes. Say in the landing comment what error the test gave when it failed under load. If it
was any other than `timed out waiting for the session's lock`, stop and ask.

**Built on 2026-11-28** by Frank's session (commit 54c2e8c) and reviewed that day by the owner's session:
the change is the one test and its comment, the test passes here five times under the race detector, and CI
is green. The builder made the failure again under load: 36 of 36 runs failed with that error and no other,
and none lost a write; after the change 36 of 36 pass, and with the lock broken on purpose the test fails.

### Step 13. The board's counts in the report (work item 540, the owner's "C")

After Step 12b, with no review between the two: write after Step 13.

**Do.** Point 43 of section 4, in `cmd/tally`. In the same commit:
- In `docs/agent/repository/invariants.md`, under "It measures; the model does not estimate.", the sentence
  "Every count comes from the harness's own records." becomes these two, word for word: "Every count of time
  and tokens comes from the harness's own records. A report may also show how many work items the board has,
  taken from `brigade` as released and marked as the board's." No other word of that file changes.
- A decision record with the next free number: that a report shows the board's counts; the owner's two
  rulings on work item 540 in his words (the comments of 2026-11-28); what is counted and from which
  answers; and what is not in it.
- The README's line for the command says that it also shows the board's counts.

**Done when** `make check` passes with a test for each line below, and the live lines hold. The tests use
the `brigade` of Step 12's tests, with a `created_at` on each work item, and a clock that the test sets.

- **By roadmap item**, with Step 12's board and one roadmap item more, 600 "Empty", third in the roadmap,
  with the open work item 601 under it, created on the clock's day, and no row. The created times: 346 ten
  days before the clock, 349 and 501 forty days, 300 forty days. The whole text is held by the test: the
  second line; the block of 520 with `on the board: 1 work item, 0 open, 1 closed, 0 created in the last
  30 days`; the block of 344 with `2 work items, 2 open, 0 closed, 1 created in the last 30 days`; the
  block `roadmap 600 "Empty": nothing counted` with `1 work item, 1 open, 0 closed, 1 created in the last
  30 days` and nothing under it; `under no roadmap item` with `1 work item, 1 open, 0 closed, 0 created …`;
  `not on this board` and `no work item` with no line of counts.
- **By tag**, same board: `tag "brigade"` with `2 work items, 2 open, 0 closed, 1 created …`,
  `tag "cavalry"` with `1 work item, 0 open, 1 closed, 0 created …`, `tag "server"` with
  `1 work item, 1 open, …`, `no tag`
  with 501 and 601: `2 work items, 2 open, 0 closed, 1 created …`. `roadmap items` has no line of counts.
- A tag that only a work item with no row has: its block is `tag "<name>": nothing counted` with its
  counts.
- A tag's name stands in double quotes in every header, with a row or with none: a work item with the tag
  `x: 99 work items, 9 h 0 min` has the header `tag "x: 99 work items, 9 h 0 min": 1 work item, …`. The
  tests of Step 12 that hold a tag's header change for it, and for nothing else.
- A work item created exactly 30 times 24 hours before the clock counts as created in the last 30 days;
  one second earlier does not. A `created_at` that is no time, or is not there: counted in all, open or
  closed, and not as created.
- A roadmap item is never counted as a work item: a roadmap with 18 items and no work item under any of
  them gives 18 blocks with `0 work items, 0 open, 0 closed, 0 created in the last 30 days`.
- `--json`: `on_board` in the groups that have counts and in no other; a group with no row has
  `"seconds": 0`, `"models": {}` and `"rows": []`.
- `--by model` and `tally report` print what they printed after Step 12, byte for byte.
- With no board, each of Step 12's cases: the plain report and the one line.
- `invariants.md` holds the two sentences, word for word, and differs from the commit before in nothing
  else. The decision record is in the index.
- Step 12's tests pass, changed only where one holds a whole text that now has the new lines. Say in the
  landing comment which were changed.
- Live, on the real board: for three roadmap items, "work items" is the `total` that `brigade roadmap
  --json` gives for it; for two tags, the counts are those of `brigade work-item list --tag <tag> --all
  --json` and of the same with `--closed`. Put the six lines in the landing comment.

**Stop and ask if** a count needs a member of the answers other than those of point 34 and `created_at`; or
`brigade roadmap --json` and the listings disagree on how many work items a roadmap item has; or anything
asks for a change in Brigade, of any size.

Then work item 540 is done: write the landing comment and move it to the board's list for finished work.
Closing it is the owner's.

**Built on 2026-11-28** by Frank's session, on Frank's own word for the step (commit 9a6dbbb), and reviewed
that day by the owner's session. The build holds every line. The review read the change, the two decision
records and the one sentence of `invariants.md`, which is the owner's, word for word, with nothing else of
that file changed; ran the gate; and worked the counts out a second time from `brigade`'s three answers on
the real board of team appshapes: the same numbers as Tally's for all 18 roadmap items, for
`under no roadmap item`, for all 11 tags and for `no tag`, with "work items" equal to `brigade roadmap`'s
`total` for 18 of 18. The blocks are in the roadmap's order and the tags in the order of their names, a tag
stands in quotes, and `--by model` and `tally report` are as they were. **Work item 540 is done** and in the
board's list for finished work; closing it is the owner's.

### Step 9a. Keep Claude Code's own total in a session's file (work item 541)

The first of two steps of work item 541. It changes what a session's file holds and what a report reads; it
prints nothing new. Read experiment E4 first.

**Do.** Of point 46 of section 4: "What is kept", "Which record", "Only for a session that Tally counted
from its start", "When the kept total goes", "`ended_at`" and "The late reading". In `internal/reader`, a
reading also gives the newest record it met, and whether a counted call of the transcript stands after it;
it counts nothing in another way than before. In `internal/state` and `cmd/tally`, the rest. In the same
commit:
- In `docs/agent/repository/invariants.md`, the bullet "What it reads" becomes, word for word: "The
  transcript that a hook was handed, and the subagent files of the same session beside it, each for that
  session's own counts and for no other's. A session's hooks and commands read its own. `tally report` reads
  an ended session's once more when it has grown. Never a harness's auth file, never
  `$CLAUDE_CONFIG_DIR/sessions/*.key`, never a transcript that no hook was handed. Never hardcode
  `~/.claude`: use `CLAUDE_CONFIG_DIR`, and `~/.claude` only when it is unset." No other word of that file
  changes.
- A decision record with the next free number, for the whole of point 46: the owner's two rulings on work
  item 541 in his words (the comments of 2026-11-28: that the report shows Claude Code's own total, on the
  condition that only Tally changes; and that the rule on what Tally reads is amended), what is kept and
  for which sessions, why a report reads an ended session once more, what the report will print, and the
  limits. Step 9b builds the printing under the same record and writes none of its own.

**Done when** `make check` passes with a test for each line below, and the live lines hold.

- A file that `SessionStart` makes with the source `startup` has `"from_start": true`; with `clear` too.
  With `resume`, `fork` and `compact` it has no such member, and neither has a file that `UserPromptSubmit`,
  `Stop` or a command makes. A file that has the member keeps it over every later hook.
- The reading of `SessionEnd`, in a file from the start, with a record on the transcript's last line: the
  file has `claude_code.models` with the four counts of each model, and no cost and no duration anywhere.
- `cacheCreationInputTokens` alone is the cache write: a record with 14,469 there and 14,469 in an
  ephemeral member gives `"cache_write": 14469`.
- Two records in one reading: the later one is kept. A record, then a later reading with a newer record:
  the newer one is kept.
- Passed over, each a test: a record with another `sessionId`; a record in a subagent's file; a record with
  no `modelUsage`; a record in which one count of one model is negative, is `1.5`, is a text, or is not
  there. After each the file has no `claude_code`, and the counting of the reading is as it was.
- A file that is not from the start: a record is met, and nothing is kept.
- A record, and after it in the same reading a counted call of the transcript: nothing is kept. A kept
  total, then a reading that counts a call of a subagent's file: the total is gone. A kept total, then a
  reading that counts no call: it stays.
- `SessionEnd` sets `ended_at`. `SessionStart` takes it away, and so does `UserPromptSubmit`.
- The late reading. A session with `ended_at` whose transcript got a record after its last hook:
  `tally report` keeps the total, and the offset is the file's size; a second `tally report` does not open
  the session's lock file again. A session with no `ended_at` whose transcript grew: `tally report` leaves
  its file byte for byte. A session whose lock another process holds: `tally report` ends in under one
  second, exits 0 and leaves the file. A transcript that is gone: the same, with no line.
- What the late reading counts goes to the work items the session was on: a transcript that got one model
  call and a record after the last hook gives that call to the `on` of the file, and keeps the total.
- Every test of the earlier steps passes, changed only where one holds the bytes of a session's file that
  a hook made, which now has `from_start` or `ended_at`. Say in the landing comment which were changed.
- `invariants.md` holds the new words of "What it reads", word for word, and differs from the commit before
  in nothing else. The decision record is in the index.
- Live, headless, with the plugin: a new session of one turn, then the same session resumed for one turn.
  After each end the file has a total, the second with more tokens than the first, and each kind of it is
  what the transcript's newest record holds. Then the same session resumed with `--fork-session`: the
  fork's file has no `from_start` and no total.
- Live, in a terminal: E2's `terminal.py <dir> 5`. Right after it, the file of the session that ended with
  `/clear` has `ended_at` and no total; after one `tally report` it has one, with more output tokens than
  Tally counted for that session. The file of the session after the clear has its total without a report.
- Live, the counting did not change: step 3's `live.py <dir> sonnet ABCDEG`, within step 3's bounds.

**Stop and ask if** a record of Claude Code 2.1.332 or later is not as point 46 says; or the record is not
there when the `SessionEnd` hook runs at `/exit`; or a test of an earlier step fails for another reason than
the one named; or anything asks for a change in Brigade.

**Built on 2026-11-28** by Frank's session, on Frank's own word for the step (commit 222f2a1), and reviewed
that day by the owner's session. The build holds every line, and no test of an earlier step changed. The
review read the change and the decision record, ADR 0006; the bullet "What it reads" of `invariants.md` is
the owner's, word for word, and nothing else of that file changed; the gate passes. **The reader counts as
before**: the review built the reader of the commit before and the reader of this one, and read every
transcript of this machine with both, from nothing: 96 transcripts, 81 with model calls, the same counts,
files, waits and newest times in every one. **Live, in a terminal**, with E2's `terminal.py`: the session
that ended with `/clear` had `from_start`, `ended_at` and no total, its file 1,154 bytes behind its
transcript; after one `tally report` its total was the transcript's newest record, model for model: 1,207
output tokens of the session's model where Tally counted 306, and 36 of the small model's where it counted
none. The session after the clear had `from_start` and its total with no report. A second report changed no
file, and the report printed nothing new. The builder's six findings stand as built: a reading that
counted a call and kept no record takes the total away, in one place; an empty `modelUsage` is a total with
no model; `1.0` is no whole number; a session with no `transcript_path` is not read late.

### Step 9b. The report shows Claude Code's own total (work item 541)

Not before Step 9a is reviewed.

**Do.** Of point 46: "What `tally report` prints", "The sessions with no total", "`tally report --json`" and
the two parts after them. In the same commit, in the README, after the commands, three sentences: what the
block is, that the numbers in it are Claude Code's and not Tally's, and which sessions have none. And one
small thing for every report: a model's name is printed with the characters of the Unicode classes Cc and Cf
taken out, in `modelLine`, because a record's model name is kept as it came. The decision record is Step
9a's; this step writes none.

**Done when** `make check` passes with a test for each line below, and the live line holds.

- Two sessions with kept totals and one with none, with the numbers of point 46's example: `tally report`
  prints its rows, then the three blocks of the example, line for line, then
  `1 session has no total of Claude Code's`, then the last line. The test holds the whole text.
- No session has a total, three have none: the rows, then `3 sessions have no total of Claude Code's`, then
  the last line. No session file at all: the report is as before step 9b, byte for byte.
- A model that only the record has, and a model that only the counts have: each is in the third block,
  the second with numbers below 0, printed with their sign.
- `tally report --json` has `claude_code` with `sessions`, `sessions_without`, `models`, `counted` and
  `not_in_transcripts`; with no kept total the three are `{}` and `sessions` is 0.
- `tally report 346`, `tally report --by roadmap`, `--by tag`, `--by model` and `tally`, each also with
  `--json`: byte for byte what they printed before the step, for the same files.
- A model whose name holds an escape character (U+001B) and a right-to-left override (U+202E), in a sum and
  in a kept total: every line that names it prints the name without the two.
- Live, after Step 9a's terminal line: `tally report` prints the three blocks for the two sessions. Put
  them in the landing comment, with the count by hand of each transcript beside the second block.

**Stop and ask if** a number of the third block is below 0 in a live run: say which session, model and kind.

Then work item 541 is done: write the landing comment and move it to the board's list for finished work.
Closing it is the owner's.

**Built on 2026-11-28** by Frank's session, on Frank's own word for the step (commit c50a3a2), and reviewed
that day by the owner's session. The build holds every line. The review read the change and ran the gate,
and ran E2's `terminal.py` once more on this build: a session that ended with `/clear` and the session after
it. `tally report` printed the three blocks for the two, and each number of them is what the review worked
out by itself from the two transcripts: the newest records added, the calls counted by hand added, and the
one less the other. The session's own model had 1,292 output tokens by Claude Code's count and 385 in the
transcripts; the small model had 48 that no transcript shows. `tally report <number>`, `--by model`,
`--by tag` and `tally` printed nothing of it. The builder's findings stand as built: `--json` of the plain
report always has `claude_code`; a model with no clean name prints as `model not given`, last; a session
whose record has no model is a session with a total; a model line's cache write stops at the largest
number. One of them was a fault of the plan: points 34 and 46 disagreed on what a report in groups prints
with no board. Point 46 holds, point 34 says so now, and the two decision records name each other.
**Work item 541 is done** and in the board's list for finished work; closing it is the owner's.

### Step 5a. The launcher, the version and the developer's binary (work item 542)

The first of three steps of work item 542. Read experiment E5 and point 47 first. Brigade's launcher is the
model for this one: `git show v0.62.0:plugin/bin/brigade` in a checkout of appshapes/brigade. Carry over what
point 47 names and nothing of its other hosts, its Windows part or its failure marker.

**Do.** Of point 47: "The version", "`tally version`" and "The launcher". `plugin/bin/tally` becomes the
script, and `.gitignore` no longer names it. `plugin/bin/VERSION` holds `0.0.0` and
`plugin/bin/checksums.txt` is empty. The Makefile gets `dev-on` and `dev-off`, `plugin-dev` becomes `dev-on`
and then `claude --plugin-dir plugin`, and `check` runs `sh -n` and `shellcheck -s sh` on the launcher (CI's
job installs shellcheck when its runner has none, and prints its version). Every experiment script and page
that says to build `plugin/bin/tally` says `make dev-on` now; no script writes to `plugin/bin/tally` any
more. `plugin/hooks/hooks.json` does not change.

**Done when** `make check` passes with a test for each line below, and the live line holds. The tests run
the launcher as `/bin/sh <the script>`, in a copy of `plugin/bin` with a `VERSION` and a `checksums.txt` of
their own, with a `HOME` of their own and a `PATH` that holds stand-ins for `curl` and `uname`.

- The developer's binary: with the pointer, the launcher runs that file with the arguments, the stdin and
  the exit code passed through. A pointer that names a path that is not absolute, a file that is not there,
  a directory, or a file that cannot be run is passed over.
- `0.0.0` and no pointer: `hook Stop` exits 0 with nothing on stdout or stderr; `report` exits 1 with the
  line of point 47. A `VERSION` with a space in it: the same two.
- A warm cache: the binary is run, with the arguments, the stdin and the exit code passed through, and
  `curl` is not called.
- A cold cache and a command: `curl` is called one time, with `-q` as its first argument, for the URL of
  point 47; the file is in its place with mode 0700 in a directory of mode 0700; the command's output is
  the binary's. A second call does not call `curl`.
- A file that does not match its checksum: exit 1, one line, nothing in the binary's place, no file left
  beside it. An asset that `checksums.txt` does not name: exit 1, one line, and `curl` is not called.
- A cold cache and `hook SessionStart`: it exits 0 while the stand-in for `curl` has not come back (the
  test lets the stand-in go only after the hook has come back: a rule and no stopwatch, point 44); its
  stdout is the start line, the same bytes that the binary's `SessionStart` hook prints for a session
  that is on nothing, and its stderr is empty; afterwards the binary is in its place.
  `hook Stop` on a cold cache: exit 0, no output, and `curl` is not called.
- A cold cache and `hook SessionStart` with a lock that is new: the start line, exit 0, and `curl` is not
  called.
- `hook SessionStart` where the launcher cannot go on prints nothing and exits 0: with `0.0.0` and no
  pointer, with `SunOS sun4u`, with no `curl` on `PATH`, with an asset that `checksums.txt` does not
  name, and with `HOME` not set.
- Two commands at once on a cold cache: `curl` is called one time, and both run the binary.
- A lock directory that is eleven minutes old is taken over. With a lock that is new, a command waits, and
  runs the binary when the test puts it into its place.
- `uname` says `SunOS sun4u`: a hook exits 0 with no output, a command exits 1 with one line. The same
  with no `curl` on `PATH`, and with `HOME` not set.
- The launcher reached through a symbolic link in another directory works as the script itself.
- `tally version` prints `tally 0.0.0-dev`; built with `-X main.version=1.2.3` it prints `tally 1.2.3`.
- `make dev-on` writes the pointer with mode 0600 and the path of `bin/tally`; `make dev-off` removes it.
- Live: `make dev-on`, then step 3's `live.py <dir> sonnet ABCDEG`, within step 3's bounds: the hooks and
  the commands run through the launcher. Then `make dev-off`.

**Stop and ask if** a hook that goes through the launcher takes more than 50 milliseconds longer than the
binary alone, on a warm cache or with the pointer (measure 20 calls of each); or the launcher needs a tool
that macOS or a plain Linux does not have.

Asked and answered on 2026-11-28, before the push (point 47, line 7): curl gets `-q` as its first
argument; and curl is the one tool the launcher needs to fetch, with no `wget` in its place.

**Reviewed on 2026-11-28** by Frank's session `reviewer-session-usage-frank`, on commit f32bec4. No fault
was found in what the launcher does, and every "Done when" line holds. Four things are to correct before
Step 5b starts: Step 5a.1, below. The review, with `scripts/review/step-5a/`:

- The whole change read against point 47. `make check` passes, and ci is green on the commit.
- The script run with `/bin/sh` (bash 3.2) and `/bin/dash` on macOS, with dash and the GNU tools in a
  Debian container, and with busybox in an Alpine container, on a stand-in release: a cold
  `hook SessionStart` with its stdout through a pipe came back in 0.05 seconds while the stand-in for
  `curl` took three; four seconds later the binary was in its place, the lock and the new file were
  gone, and no process of the launcher was left, where one ran at the start (counted by its command
  line; in the containers from `/proc`). The binary and its two directories had the mode 0700.
- The start line was the binary's own, byte for byte. A file that did not match was removed and not run.
  A `curl` that failed left nothing. With no `HOME`, with a `HOME` that has a space, through an absolute
  and a relative symbolic link, and as `tally` with no slash from its own directory: as point 47 says.
- 20 calls of `hook Stop`, two runs: the launcher adds 9.1 milliseconds on a warm cache and 5.9 with
  the pointer (medians; the bound is 50).
- 19 rules of the script broken one at a time: the tests caught 15. The four that no test holds are
  Step 5a.1's lines 1 to 3.
- Two facts of Claude Code, measured and now in section 3: it does not wait for the background download,
  and the Bash tool's time limit does not end a command.
- The builder's notes a to j: all accepted. Point 47 has the words for the pointer that is no link, the
  version's first character, the new file that a download removes, and the command that tries the lock
  again. The sentence of `gates.md` says what the gate runs, and is the builder's to change with the
  gate. Note j is Step 5b's.
- The limits are point 47's line 9.
- **The rule's new words** (section 8, point 8) were held against the built launcher: they say what it
  does. One fact more for Step 5c's decision record: the fetch can go on after its session has ended.
- Not checked: a real download, because there is no release; a machine with no `curl`, but for the
  launcher's own line with no `curl` on `PATH`; the lock's age with busybox.

**Corrected on 2026-11-29**: the review's "no fault" was wrong in one place. The test of Step 5a.1's
line 1 found that a signal can leave the lock, and with it no download starts for ten minutes. Step 5a.1's
line 5 has the fault, its numbers and its correction.

### Step 5a.1. The corrections of the review of Step 5a (work item 542)

Not a new part of the launcher: five corrections. Four change nothing in what the launcher does. The
fifth, added on 2026-11-29 at the builder's question, corrects a fault that the test of line 1 found.
Step 5b does not start before this step is reviewed.

**Do.**

1. A test: a TERM to the background download of a cold `hook SessionStart` leaves no new file and no
   lock, in each shell of the machine. Today the launcher with no signal trap in that download passes
   every test, and with dash such a download would leave both.
2. A test: with a lock that is new, a command waits; when the lock goes away with no binary in its place,
   the command fetches by itself, one call to `curl`, and runs the binary. Today a launcher whose waiting
   command never tries the lock again passes every test.
3. A test for the binary that comes into its place in the moment after a call's first look, with a
   stand-in for `mkdir` on the test's `PATH`. The stand-in acts only on the call that makes the lock,
   the one whose last argument ends in `.lock`; every other call it hands to the real `mkdir`, by its
   absolute path. The launcher calls `mkdir` for other directories before that, and a binary put into
   its place at one of those calls is found by the first look, which proves nothing. One stand-in puts
   the binary into its place and then fails to make the lock: a `hook SessionStart` runs the binary,
   and `curl` is not called. A second one puts the binary into its place and then makes the lock: a
   command runs the binary, and `curl` is not called. Today the launcher without each of the two lines passes every test. If a stand-in for `mkdir`
   cannot hold one of the two, say so and leave that one: stop and ask.
4. The script's first comment says "one time for each version". It says what point 47's "Nothing else is
   sent" says: one request for each version, and one more only after a fetch that did not put the binary
   in its place.
5. **A signal can leave the lock: correct the launcher in two places** (2026-11-29). The builder found
   it with the test of line 1, which failed in 2 of 96 runs under load. The reviewing session measured
   it again.
   - **The fault.** The launcher of f32bec4 has `trap 'tidy' EXIT` and `trap 'exit 1' HUP INT TERM`. A
     signal comes to the process group, `curl` ends, the shell comes to its end, and its EXIT trap starts
     `tidy`. In some runs the shell runs the signal's trap only then, in the middle of `tidy`. That trap
     is `exit 1`, and a shell does not run its EXIT trap a second time. So `rmdir "$lock"` never runs.
     The lock then stays for ten minutes. Each command waits 130 seconds and fails. Each cold
     `SessionStart` prints the start line and starts no download. The command's own two traps are the
     same two lines, so a command has the same fault.
   - **Measured** with `scripts/review/step-5a/term-to-group.py`, on macOS, at a load average of 70 to
     100: the lock stayed in 23 of 200 runs with `/bin/sh` (bash 3.2) and in 36 of 200 with `/bin/dash`.
     No new file stayed in those runs (counted in the runs' directories). The builder's own driver gave
     9 and 14 of 320 at a load average of 10. `signal-in-tidy.sh <...> rm` in that directory sends the
     signal in the middle of `tidy` every time, with no load: the lock stays in each run, in both shells.
   - **Change 1** (the builder's): `tidy` starts with `trap '' HUP INT TERM`. From there a signal cannot
     end the shell before `tidy` gives the lock back. The line after the command's last `tidy`,
     `trap - EXIT HUP INT TERM`, puts the signals back before the `exec`.
   - **Change 1 alone leaves a window.** The shell can run the signal's trap after the EXIT trap began and
     before the first command of `tidy`. Then the new file stays also. With change 1 alone, as the
     script is: 0 of 600 runs. With a trace in the background shell, which makes the window wide: 1 of
     150 and 1 of 250 runs with `/bin/sh`, and 1 of 250 with `/bin/dash`. Each of the three traces ends
     with `tidy` and then `exit 1`, and no command of `tidy` between them.
   - **Change 2**: the two lines `trap 'exit 1' HUP INT TERM` become `trap 'tidy; exit 1' HUP INT TERM`.
     The signal's trap then does the work of `tidy` itself before it ends the shell.
   - **Change 2 needs change 1.** With change 2 alone, one signal in the middle of `tidy` makes the trap
     start `tidy` again. `signal-in-tidy.sh <...> rmdir` sends the signal after the lock is removed and
     before `tidy` knows it: `rmdir` then ran 2 times on the lock with `/bin/sh` and 138 times with
     `/bin/dash`, where one call is right. A second `rmdir` can remove the lock of another process.
   - **Measured with both changes**, at a load average of 90 to 150: the lock stayed in 0 of 800 runs as
     the script is (400 for each shell), and in 0 of 600 runs with the trace (300 for each shell). No new
     file stayed. Both forms of `signal-in-tidy.sh` leave nothing, with one call of `rmdir`. The
     launcher's tests of f32bec4, `sh -n`, and shellcheck 0.9.0 and the local one pass on the copy.
     These numbers alone do not prove change 2: at the rate that change 1 gave with a trace, 600 clean
     runs occur by chance about 1 time in 16. The proof is in the script: the trap that ends the shell
     runs `tidy` first.
   - **The tests**, each in each shell of the machine, with no load and no clock. One test has a stand-in
     for `rm` that sends TERM to the shell that called it: it fails with the launcher of f32bec4. One
     test has a stand-in for `rmdir` that removes the lock and then sends TERM: it accepts one call, and
     it fails with change 2 alone. The two together hold change 1. No test can hold change 2 by itself,
     because its window has no command in it. The launcher's comment says why that line is there. The
     test of line 1 stays.
   - **A fact for the test of line 1.** A stand-in for `curl` that is a shell script does not always end
     at the signal. In some runs the script went on after its `sleep` ended, and wrote the file. The
     launcher then put a checked binary into its place and gave the lock back. That is a correct end.
     In other runs a process of the group lived until the stand-in's `sleep` ended; the cause is not
     found. So the test accepts a complete download, or its stand-in ends with `exec sleep`, which
     leaves no shell between the signal and the end. The real `curl` is no shell.
   - **What stays**, as limits in point 47's line 9: two moments in which a signal still leaves the lock,
     a signal that is lost, and a warning of bash 3.2.
   - **The driver's name.** A driver in Python is not named `signal.py`: Python puts a script's directory
     first on its path, so that file takes the place of Python's own `signal` module for each script
     beside it. `scripts/experiments/step-5a-live-checks/` has a `time.py`: look at that name too.

**Done when** `make check` passes; each of the tests of lines 1 to 3 fails with its rule broken; the test
with the stand-in for `rm` fails with the launcher of f32bec4; the test with the stand-in for `rmdir`
fails with change 2 alone; and both pass with the corrected launcher.
`git diff f32bec4 -- plugin/bin/tally` shows the first comment, the line in `tidy`, the two trap lines and
their comments, and nothing more. The commit keeps the builder's driver and its numbers, under
`scripts/experiments/step-5a-live-checks/`.

**Reviewed on 2026-11-29** by Frank's session `reviewer-session-usage-frank`, on commit 4083a70. Each
"Done when" line holds, and the launcher is correct as line 5 asks. The tests, one driver and the log row
have six things to correct: Step 5a.2, below. The review, with `scripts/review/step-5a/`:

- `git diff f32bec4 -- plugin/bin/tally` shows the first comment, the line in `tidy`, the two trap lines
  and their comments, and nothing more. `make check` passes, and ci is green on the commit (Ubuntu, where
  `/bin/sh` is dash). shellcheck 0.9.0 and the local one pass.
- The launcher's tests passed five times in a row. In a Debian container and an Alpine container the
  launcher did the cases of `linux.sh` as before. `signal-in-tidy.sh` leaves nothing in `/bin/sh` and
  `/bin/dash` on macOS, and its `rmdir` form counts one call.
- 23 rules of the launcher broken one at a time, with `mutate.py`: the tests caught 22. The four that no
  test held at the review of Step 5a are held now. The launcher of f32bec4 and change 2 alone each fail
  `TestSignalInTheMiddleOfTidy`. The one that no test catches is change 1 alone, as line 5 says.
- The reviewing session accepts the builder's five additions (its message's a to e).
  `TestBinaryAfterADownloadGetsTheSignals` holds a line that no test held: `trap - EXIT` alone fails it.
  The pipe as file 3 is a wait with no clock. `group-term.py` shows the cause that row T-49 did not
  find: a signal to a process group does not come to each process at one moment (macOS).
- This review broke three rules more, and no test catches them: Step 5a.2's lines 2 and 3.
- An agent read the 381 lines that the commit adds to the tests, the two drivers and row T-50. Its six
  findings are Step 5a.2's six lines. The reviewing session confirmed lines 1 to 3 by its own runs, and
  lines 4 and 5 by a read. Line 6 rests on the agent's own run: 15 runs of the two tests with the
  launcher of f32bec4, one failure.
- **A fact that the review found**, now in point 47's line 9: a shell ignores INT in a background
  command, so INT does not stop the background download.
- Not checked: the signal tests with busybox, but for the agent review of row T-49; a real download.

### Step 5a.2. The corrections of the review of Step 5a.1 (work item 542)

Tests, one driver and one log row. The launcher does not change. Step 5b does not start before this step
is pushed with ci green (the rule of `conventions.md`: "What a review finds is fixed before the next step
starts").

**Do.**

1. **A test that fails leaves processes.** `TestSignalInABackgroundDownloadLeavesNothing` and
   `TestSignalInTheMiddleOfTidy` call `l.run` first and `l.stopAtTheEnd()` after it. When `l.run` fails,
   nothing ends the group. In the first test the download's shell and `sleep 3600` then stay for one
   hour: this review's own run of the mutants left such a pair. Register the end of the group before the
   wait, in the start of the launcher, for each test that starts one.
2. **No test sends HUP or INT to a download or to `tidy`.** Those tests and their stand-ins send TERM.
   A launcher whose `tidy` ignores TERM alone, and one whose two signal traps are for TERM alone, pass
   every test. The tests of Step 5a had the same gap. Run the command's signal test for each of HUP, INT
   and TERM. Run the two tests of the background download for HUP and TERM: a shell ignores INT in a
   background command, so the download's trap for INT never runs (measured on 2026-11-29 in bash 3.2,
   dash on macOS and on Debian, and busybox). A comment says "as Ctrl-C does" of a signal that goes to
   the shell first, but Ctrl-C sends INT to the group. Correct that comment.
3. **`TestBinaryThatComesInTheMoment`, the hook's part, does not hold the order of the two looks.** Its
   stand-in for `mkdir` makes no lock. A launcher that looks for the lock before it looks for the binary
   passes every test. Change the stand-in: it makes the lock with the real `mkdir`, as the other download
   that holds it, and then fails. Make the test hold that the lock stays.
4. **Row T-50.** It has two cells: add State, Model and Commit. "each in `/bin/sh` and `/bin/dash`" is
   not true for the tests of lines 2 and 3, which run `/bin/sh` alone: correct the words, or run them in
   each shell. Its numbers for the launcher of f32bec4 do not agree with `sigterm.py`'s own text. "33 of
   320 runs with dash" has no driver and no record in the commit: add the record or take the number out.
   "Not checked here: Linux" and the agent review's "Linux, in a container" do not agree.
5. **`sigterm.py`.** After "NO RUN" the run goes on and can count as a fault also: add the `continue`.
   Five seconds decide a fault, under the load that the driver makes on purpose, so a slow and correct
   end counts as a fault. Wait for the end of the group, with a bound that only catches a hang.
6. **One comment.** The two tests that send the signal to the shell first no longer show line 5's fault
   by themselves. `TestSignalInTheMiddleOfTidy` holds it, in the background download's shell. That is
   sufficient, because the command and the download share `tidy`. Add one comment at that test that
   says so.

**Done when** each line below holds.

- `make check` passes, and ci is green.
- With the launcher's line 172 broken (the background download keeps the hook's streams), a run of the
  tests fails and leaves no process of a test.
- Each of these launchers fails a test: one whose `tidy` ignores TERM alone; one whose signal traps are
  for TERM alone; one that looks for the lock before it looks for the binary that came.
- The test of line 3 holds that the lock stays.
- Row T-50 has its five cells, and no statement that the tree does not support.
- `sigterm.py` counts a run that did not start one time, and no five seconds decide a fault.
- The two comments of lines 2 and 6 are there.

**Reviewed on 2026-11-29** by Frank's session `reviewer-session-usage-frank`, on commit 87d8a63. Each
"Done when" line holds, and the launcher has no change. Eight things are to correct, in the tests, the
driver and one row: Step 5a.3, below. The review:

- `make check` passes and ci is green. The launcher's tests passed three times with the race detector.
  `git diff 4083a70 87d8a63 -- plugin/bin/tally` is empty.
- 26 rules of the launcher broken one at a time: the tests caught 25. The three rules of Step 5a.2's
  lines 2 and 3 are caught now. The one that no test catches is change 1 alone, as before. After the run
  of all the mutants, no process of a test was left.
- Two of Frank's sessions read the commit, at Frank's word to use them: `frank-brigade-codex-reviewer`
  (Codex CLI) and `frank-brigade-agy-neon` (Antigravity CLI on Gemini 4 Neon). Each sent six findings.
  Both found lines 2, 3, 5, 6 and 7 below. Neon alone found lines 1, 4 and 8.
- The reviewing session confirmed lines 1 and 2 by its own runs. A `tidy` with `trap '' HUP TERM` passes
  every test of the launcher. With the three signals ignored in the test's own process, the three signal
  tests pass in one second with no sign.
- The reviewing session confirmed lines 3 to 7 by a read. It did not confirm line 8.
- **A fault of this plan's own text**: Step 5a.2's line 6 asked for a comment that says the background
  download's shell is sufficient for `tidy`. That is not true for INT, which a shell ignores there.
  Line 1 below corrects the test and the comment.

### Step 5a.3. The corrections of the review of Step 5a.2 (work item 542)

Tests, one driver and one log row. The launcher does not change. The builder started Step 5b before this
review, as the plan allowed. The rule of `conventions.md` is that what a review finds is fixed before the
next step starts. So this step is pushed, with ci green, before the commit of Step 5b.

**Do.**

1. **No test holds INT in `tidy`.** `TestSignalInTheMiddleOfTidy` runs in the background download
   alone, where a shell ignores INT. A `tidy` whose first line is `trap '' HUP TERM` passes every test.
   Add a command to that test: a command whose `curl` fails runs `tidy` in the foreground. Run it with
   the stand-in for `rm` and the stand-in for `rmdir`, for each of the three signals. Give it a bound
   that catches a hang, because a launcher with that fault can call `tidy` again and again. Correct the
   comment at that test.
2. **The signal tests can pass with nothing tested.** A test leaves out a signal that its own process
   ignores. It says so with `t.Logf`, and a run that passes does not print that. With HUP, INT and TERM
   ignored, the three signal tests pass and send no signal. A skip is no answer: `make check` runs the
   tests with no `-v`, so its output does not show a skip. A test never leaves a signal out. One way:
   when the test's process ignores a signal, the test's program takes that signal with `signal.Notify`
   before it starts a launcher. A program that it starts then has the signal's default action. If no
   way gives each launcher the default action, the test fails and says which signal its process
   ignores. A test also fails when a signal's name is not known.
3. **The start of a launcher in the tests.**
   - The end of the group can go to a group that has ended. `ended` closes in a goroutine, later than
     the end of the last process. Neon saw the KILL two times in a run that passed. The number of a
     group that has ended can go to another group. Decide in the cleanup function itself, with a read
     of the pipe there and no goroutine between. Send the KILL only when that read shows that a process
     still holds the pipe. Say in a comment what small window stays.
   - When a test fails before it calls the function that `start` gives back, nothing collects the
     launcher's process and nothing calls `cancel`. Collect and cancel on each path, one time.
   - `TestHookOnAColdCacheNeverWaits`, `TestColdSessionStartThatFindsADownload` and
     `TestLauncherInEachShell` go on, or end, while the download of their `hook SessionStart` can still
     run. `l.ended` is the last start's alone. Keep the channel of that start, and wait for its end
     before the next start and before the test's end.
4. **`TestSignalInADownloadLeavesNothing` has a stand-in for `curl` that is a shell loop.** With INT, bash
   can go on with the loop when its `sleep 1` ended by itself in that moment. The test then fails at its
   minute. Read in the script, not measured. Use `exec sleep 3600` there also, and call `untilEnded`
   after the wait.
5. **`sigterm.py`.** A group that is gone at the signal counts as a clean run: count it apart. The
   driver sends KILL to the group after it knows that the group has ended: send it only when the group
   has not ended. `select` says that the pipe can be read, not that it is at its end: read until the
   read gives nothing. The first wait for the hook has no bound: give it one, and count a hang. Close
   the held end of the pipe also when the start of the hook fails.
6. **Three older waits decide when a test looks for an absence** (lines 716, 745 and 787, from Step 5a;
   point 44). At line 716, wait with `untilEnded` for the end of the hook and of what it started. At
   lines 745 and 787, wait for a mark that says that the second command is in its wait for the lock.
   The held stand-in for `curl` calls `sleep` also, so the mark names its caller. Without it, in
   `TestTwoCommandsAtOnceFetchOneTime`, a second command that starts late finds the binary, and the test
   passes with no two commands at one time.
7. **Row T-52.** "The end stops the group only while a process of it is left" is not true before
   line 3. The row does not say that a run that passes does not show an ignored signal. It does not say
   that INT in `tidy` had no test. Correct the row in its place, and say at its end what changed.
8. **`TestMakeDevOnAndDevOff` and a path with a symbolic link.** Neon's report: the test fails when the
   tree is under `/tmp` on macOS. The test has the path as it was given, and `make dev-on` writes the
   path with no link. Older than this step, and not confirmed here. Confirm it. Then compare the two
   paths with their links resolved.

**Done when** each line below holds.

- `make check` passes, and ci is green.
- A launcher whose `tidy` has `trap '' HUP TERM` fails a test.
- With HUP, INT and TERM ignored in the test's process, the signal tests send each signal and pass, and
  the launcher of f32bec4 fails them. Or they fail and name the signal. With INT alone ignored, the
  same. In no case does a run pass with a signal left out.
- By a read of the tests: the cleanup decides with its own read of the pipe; each path collects the
  launcher's process and calls `cancel` one time; the three tests of line 3 wait for the download's end.
- With the launcher's line 172 broken, a run of the tests fails and leaves no process of a test, as in
  Step 5a.2.
- `TestSignalInADownloadLeavesNothing` has no stand-in that is a shell loop.
- The three waits of line 6 are gone, and the mark names its caller.
- `sigterm.py` counts a group that is gone apart, and sends no KILL to a group that has ended.
- Row T-52 has no statement that the tree does not support, and has the two facts of line 7.
- Line 8: the test passes in a copy of the tree under `/tmp` on macOS, or the landing comment says why
  the report does not hold.

**Reviewed on 2026-11-29** by Frank's session `reviewer-session-usage-frank`, on commit 47bc20c. Each
"Done when" line holds, and the launcher has no change. One new fault is in the cleanup that this step
wrote, with two smaller ones: Step 5a.4, below. The review:

- `make check` passes and ci is green. The launcher's tests passed three times with the race detector.
  `git diff 4083a70 47bc20c -- plugin/bin/tally` is empty.
- 27 rules of the launcher broken one at a time: the tests caught 26. "tidy does not ignore INT" is
  caught now. The one that no test catches is change 1 alone, as before. No process of a test was left
  after that run.
- With HUP, INT and TERM ignored in the test's own process, the signal tests pass with the launcher as
  it is. The same holds with INT alone and with HUP alone. With the launcher of f32bec4,
  `TestSignalInTheMiddleOfTidy` fails with the three ignored and with INT alone. So that test leaves
  no signal out.
- `TestMakeDevOnAndDevOff` passes in a copy of the tree under `/tmp` on macOS.
- `frank-brigade-codex-reviewer` (Codex CLI) read the commit and sent four findings, each marked as a
  fault or as no fault. Lines 1 to 3 below are its three faults. The reviewing session confirmed line 1
  with a program of its own, and lines 2 and 3 by a read.
- **Recorded, with no change asked**: for a signal that the test's process ignores, `signal.Notify`
  stays for the rest of the test program. Each launcher that a later test starts then has the default
  action for that signal. No test needs the ignored state.

### Step 5a.4. The corrections of the review of Step 5a.3 (work item 542)

The tests' cleanup, one comment of the driver and one row. The launcher does not change. This step is
pushed, with ci green, before the commit of Step 5b: origin had no commit of Step 5b at this review.

**The rounds end here.** The reviewing session alone reads this step, against the lines below. After
it, the reviewing session records a finding that is no fault, and starts no step for it. The report of
the second reader, `frank-brigade-agy-neon`, had not come at this review: a fault that it finds is one
more line here.

**Do.**

1. **The cleanup can send KILL with no proof that a process is left.** `untilEnded` sets a read deadline
   of one minute on the pipe and leaves it there. When the cleanup runs after that minute, the look
   (`gone`) fails with a time-out before it reads. `gone` takes each error as "a process holds the
   pipe", so the cleanup sends KILL to the group's number. That group ended long before, and its number
   can be another group's. The review measured it on 2026-11-29 with a program of its own. With a
   deadline that has passed, `RawConn.Read` gives "i/o timeout" and does not call its function. With
   the deadline cleared, it calls it. No run showed the fault: it needs more than one minute between
   that wait and the test's end. Clear the deadline when `untilEnded` ends. Make the look say what it
   saw, with its error. Keep its loop: it reads again after EINTR and after bytes. Send the KILL only
   when the read gave EAGAIN. Report an error of the look with `Errorf`, so that the collect and the
   close still run.
2. **A `Fatal` in the cleanup skips the collect and the close.** After the KILL, `untilEnded` can stop
   the cleanup with `Fatal`. `s.collect()` and `r.Close()` come after it, so they do not run. Defer the
   two at the start of the cleanup. Row T-54 says that each path collects the process: correct that
   sentence in its place.
3. **`sigterm.py` says more than it does.** Its comment says that a group that has ended gets no KILL.
   The same small window stays there as in the tests: the last process can end between the read and the
   signal. The driver also sends TERM after it collected the hook's process, with no look at the pipe
   in that moment. Say both in the driver's text.

**Done when** each line below holds.

- `make check` passes, and ci is green.
- A test: for a start whose processes have ended, the test sets a read deadline that has passed on the
  pipe. The cleanup's decision is then no KILL. The test needs no wait.
- By a read: `untilEnded` clears its deadline; the cleanup sends KILL only for EAGAIN; an error of the
  look fails the test; the cleanup defers the collect and the close.
- With the launcher's line 172 broken, a run of the tests fails and leaves no process of a test, as
  before.
- Row T-54 has no statement that the tree does not support. The driver's text has the two statements of
  line 3.

**Reviewed on 2026-11-29** by Frank's session `reviewer-session-usage-frank`, on commit bc05721. Each
"Done when" line holds, and nothing is to correct. The corrections of the reviews of Steps 5a to 5a.3 are
complete. The review:

- `make check` passes and ci is green. The launcher's tests passed three times with the race detector.
  `git diff 4083a70 bc05721 -- plugin/bin/tally` is empty.
- By a read: `untilEnded` clears its deadline; `look` gives what it saw, with its error; `left` gives
  KILL only for EAGAIN; the cleanup reports an error with `Errorf`, and defers the collect and the close.
- The decision made wrong for this review (KILL after an error) fails
  `TestTheEndOfATestSendsKillOnlyWithAProof`.
- 27 rules of the launcher broken one at a time: the tests caught 26, as before. No process of a test
  was left.
- Row T-54 is corrected, and the driver's text has its two limits.
- The second reader's report on Step 5a.3 did not come before Step 5a.4 corrected that code. The
  reviewing session told that reader to leave it.

### Step 5b. The release's build, script and workflow (work item 542)

Not before Step 5a.2 is pushed with ci green. It does not wait for the review of Step 5a.2, because
that step changes no line of the launcher. The reviews of Step 5a.2 and Step 5a.3 came after this
step's start: Step 5a.3 and Step 5a.4, their corrections, are pushed before this step's commit. It starts at Frank's own word, as each step does. No release
is cut in this step, and no tag is pushed.

**Do.** Of point 47: "The binaries", "The release's steps" but its line 6 and `make release-pin`, "A
release that stopped", "The release workflow" and "`make checksums-check`" but its last line, which is the
marketplace's. `make cross version=<v>` writes the four binaries and `dist/checksums.txt`. CI's checkout
fetches the whole history and the tags. `CHANGELOG.md` gets a section `## [Unreleased]` with what the
first release holds. Brigade's scripts are the model: `scripts/release-prep.sh`,
`scripts/release-ci-check.sh` and `.github/workflows/release.yml` at `v0.62.0`. Carry over the order and
the refusals; leave out the other packages, goreleaser, the release notes and the override of a red run.
`TestPluginFiles` of step 3 (`cmd/tally/hook_test.go`) holds the version of `plugin.json` equal to
`0.0.0`: it would fail at the first release's commit. It holds it equal to `plugin/bin/VERSION` from this
step on (the builder's note j of Step 5a).
Brigade's workflow has no start by hand: that part is point 47's alone.

Asked and answered on 2026-11-29, before the build:

- **Line 6 in this step.** `scripts/release.sh` has no line 6 yet. So a run that is no dry run refuses
  in line 1, with one line that says so: the marketplace's step is not built (Step 5c), and no release
  is cut before it. A release tag can be neither changed nor deleted, and a release with no marketplace
  step has no way on, because `make release-pin` is Step 5c's also. The dry run prints line 6 as text.
  This refusal is one of line 1's refusals in "Done when". Step 5c takes it out.
- **The order of the push.** A workflow starts by hand only when its file is on the default branch. So
  `release.yml` goes to `master` with this step's commit, and the rehearsal runs after that push, on
  the scratch branch `rehearsal/542-step-5b`, which gets no pull request and is removed afterwards. A
  fault that the rehearsal finds is corrected in a second commit, and the landing comment says so.
- **The workflow's permissions.** No secret. The job that builds and checks has `contents: read` and
  `actions: read`. Only the job that publishes has `contents: write`, and it does not run when the
  workflow is started by hand. So a rehearsal holds no token that can write.

**Done when** each line below holds; a line that is no test has its output in the landing comment.

- `make cross version=0.0.1` two times gives the same four files and the same `dist/checksums.txt`, byte
  for byte.
- Each binary prints `tally 0.0.1` for `version` where it can be run, and `file` names its platform.
- Each refusal of the release's line 1, made on purpose in a scratch clone: the one line, and nothing
  changed. `0.0.0` is one of them.
- `DRY_RUN=1 make release version=0.0.1 work_item=542`: the checksums, and lines 3 to 6 printed; the tree
  is as it was, and no tag is made.
- **The rehearsal**, on a scratch branch that is removed afterwards: one commit that holds what line 2
  writes for `0.0.1`, the two version files and the checksums. `release.yml` started by hand on that
  branch with the `version` `0.0.1`: green, nothing published, and its checksums are this machine's: put
  the two side by side. Then one more commit on that branch, which sets `plugin/bin/VERSION` to `0.0.2`
  and nothing else: started again with `0.0.1`, the workflow fails at the version's line.
- `make checksums-check`, each case in a scratch clone with tags of its own that are never pushed:
  - `0.0.0` and the empty file: passes. `0.0.0` and one line in the file: fails.
  - `VERSION` and `plugin.json` with two versions: fails.
  - A version, no tag of it, and the file that a fresh build gives: passes. The same with one digit of
    the file changed: fails.
  - A version, its tag on the commit that holds the file, and a later commit that changes a line of Go:
    passes. The same with the file changed in that later commit: fails.
  - That later commit in a clone that has no tags: fails, and the line says to fetch them.
- `make check` and CI are green, and CI's job still ends in under ten minutes.

**Stop and ask if** the checksums of this machine and of CI's runner differ; or a step needs a secret, a
token or a permission that the workflow's own token does not have.

**Reviewed on 2026-11-29** by Frank's session `reviewer-session-usage-frank`, on commits 9e1d8ce and
fd74026. Each "Done when" line holds, and no path of this step can cut a release. Six things are to
correct before Step 5c: Step 5b.1, below. None lets a wrong binary out: each is about a run that fails
on its way. The review:

- `make check` passes in 73 seconds. Ci's job took 132 seconds on 9e1d8ce and 102 on fd74026. Origin has
  `master` alone, no tag and no release.
- `make cross version=0.0.1` two times in a copy of the tree: the same four files and checksums. `file`
  names each platform, and the binary for this machine prints `tally 0.0.1`.
- The rehearsal, read on GitHub: run 46289676992 is green, with the job `publish` skipped. Run
  46289792574 failed at the step of the version's line. The runner's four checksums are those of the
  review's own build on this machine.
- In a scratch clone with an origin of its own: nine refusals of line 1, each one line, and the tree
  and the tags as they were. The dry run prints the four checksums and lines 3 to 6, and changes
  nothing. Three cases of `make checksums-check` are as the step says.
- The release script and the workflow, read whole. A start by hand holds no token that can write. The
  job `publish` runs for a tag alone and builds again by itself. The repository's ruleset
  `protect-release-tags` forbids a change and a removal of a tag `v*`.
- The reviewing session accepts the builder's six calls, a to f in its message of that day: a dry run that reads nothing of the network; tests of lines 2
  to 5 that take the refusal out in a scratch copy, by the two marks; three stops more; `GOENV=off` and
  `GOWORK=off`; a scratch tree at `0.0.0` for the tests; and a workflow that holds the version's form
  first.
- `frank-brigade-codex-reviewer` (Codex CLI) read the step for its trust boundary, at Frank's word to
  use his other sessions. It sent seven findings as faults and one as an assumption. Lines 1 to 6 below
  are its seven faults: line 5 has two of them. The reviewing session confirmed lines 1 and 5 by runs,
  and lines 2, 3, 4 and 6 by a read.
- **Recorded, with no change asked.** The Makefile puts `version` and `work_item` into its recipe as
  text, as Brigade's does: the person who runs `make` writes them. The ruleset does not stop a person
  who makes a tag `v*` by hand. Such a tag runs the workflow. The workflow publishes only for a commit
  on `master` with a green run, the version files and the checksums of a release.
- Not checked: the job `publish`, which a tag alone runs; the real `make push` inside the script; the
  cases of `make checksums-check` with a tag, and the 821 lines of `release_test.go`, but for their
  pass. The second reader, `frank-brigade-agy-neon`, was asked to read the tests. Its report came after
  this review: its faults are Step 5b.2.

### Step 5b.1. The corrections of the review of Step 5b (work item 542)

The Makefile, the two release scripts, the workflow and their tests. No release is cut, and no tag is
pushed. Step 5c does not start before this step is reviewed.

**Do.**

1. **A variable of `make` changes the bytes.** `go_build_flags`, `go_build_env`, `release_targets` and
   `sha256` are plain variables. A value from the command line or from `MAKEFLAGS` takes their place:
   with `go_build_flags=-buildvcs=false` the four checksums differ (measured both ways). In a release,
   the local gate then passes with the same value, ci is red on the release commit, and the script
   stops with no tag: the release commit is then taken back. Make the four hold against the command
   line and the environment. `override` does so with the `make` 3.81 of macOS also.
2. **A build that fails in line 2 leaves the tree changed.** `scripts/release.sh` writes the two version
   files and then runs `make cross`. When the build fails, `set -e` ends the script with no line, and
   the next run refuses a tree that is not clean. Also, the stop after `make push` puts the three files
   back with `git checkout --`, which takes them from the index. A file that `make push` had staged
   stays as it is, and the line says that the files are as they were. For each failure before the
   release commit: put the three files back from the commit, in the index and in the tree. Then print
   a line that begins `release: STOPPED`.
3. **A push of the tag whose answer is lost.** When `git push origin v<v>` fails, the script takes the
   tag away here and says that origin has no tag. Origin can have it. Ask origin for the tag's commit
   first. There are four cases.
   - Origin has the tag on the release commit: go on to line 5.
   - Origin has the tag on another commit: stop, and name the two commits.
   - Origin has no tag: take the tag away here, as today. The same command can run again.
   - Origin does not answer: take the tag away here. The line says that the tag's state on origin is
     not known, and how to look before the same command runs again.
   In line 5, count only a run of `release.yml` that a push started: a rehearsal by hand on the same
   commit is no run of the tag.
4. **`gh` reads the runs of a repository that nobody named.** `scripts/release-ci-check.sh` and line 5
   of the release script call `gh` with no repository. `gh` then takes it from `GH_REPO` or from the
   clone's remotes. The scripts take the name from origin's address and give it to each call of `gh`.
   A `GH_REPO` of the caller's environment does not count. `gh api` has no flag for it, and it reads
   `GH_REPO`: so the scripts set that variable themselves. In the workflow the name is
   `GITHUB_REPOSITORY`. An origin whose address names no GitHub repository is a refusal.
5. **Two checks take more than they say.** The look for the changelog's section is a pattern, and its
   dots stand for any character: `## [1-2-3]` passes for 1.2.3 (measured). Look for the heading's own
   text. The workflow's look at the version reads a line at a time: a value of two lines passes when
   one line is a version (measured). Refuse a value with a character that no version has first, as
   `scripts/release.sh` does. Put that check into a script that the workflow runs, so that a test can
   run it.
6. **A draft that a lost run leaves.** The workflow takes its draft away when a step fails. A run whose
   runner is lost, or that runs out of time, can leave a draft, and no step of that run can prevent
   it. A run that a person starts again for that tag then fails one time at that draft. Before it
   makes its draft, the job takes away each draft of its tag. Correct the workflow's comment to what
   holds. A tag whose run failed gets no second run by the script: its next try is the next version.
   So the script's line for that stop also says that a draft of that tag can stay, and how to look.

**Done when** each line below holds; a line that is no test has its output in the landing comment.

- `make check` passes, and ci is green.
- A test: for each of the four variables of line 1, `make cross` with the variable set on the command
  line, and with it set in `MAKEFLAGS`, gives the same `dist/checksums.txt` as with none.
- Tests, with the refusal taken out by its two marks: a build that fails, and a `make push` that fails
  after it staged the files, each leave the tree and the index as the commit has them, and print the
  stop's line.
- Tests of line 3's four cases, with stand-ins for the push and for origin's answer. A rehearsal's run
  on the release commit does not count in line 5.
- A test: with another `GH_REPO` in the caller's environment, each call of `gh` by the two scripts has
  the name from origin's address.
- Tests: `## [1-2-3]` is no section for 1.2.3; the version's script refuses a value of two lines.
- The rehearsal again, on a scratch branch that is removed afterwards, because the workflow changed:
  green with the `version` `0.0.1`, and nothing published.
- By a read: the job `publish` takes the drafts of its tag away before it makes its own; the comment
  says what holds; the stop's line names the draft.

**Stop and ask if** a line needs a secret, a token or a permission that the workflow's own token does
not have, or a change of a ruleset.

**Lines 7 to 11, by a message of 2026-11-29.** The Codex CLI session `frank-brigade-codex-reviewer` read
`cmd/tally/release_test.go` after the review of Step 5b, and broke rules of the scripts in a copy. Five
of its findings went to the builder in a message, as lines 7 to 11 of this step. The builder built them
in commit 6f1dc00, and row T-61 has them. They are: the cleanup of the dry run's signal test; a stand-in
for `gh` that knows each call; a published release with four files and then with five; a dry run that
leaves git's network alone; and the bound of `scratch.command`.

**Reviewed on 2026-11-29** by Frank's session `reviewer-session-usage-frank`, on commits becd82e and
6f1dc00. Each "Done when" line holds, lines 7 to 11 hold, and nothing of this step is to correct. What
the later read found is Step 5b.2. The review:

- `make check` passes, and ci is green on both commits. The release tests pass with the race detector.
- The four variables hold. With `go_build_flags`, `go_build_env`, `release_targets` and `sha256` set on
  the command line, `make cross` gives the checksums of a plain build. With `go_build_flags` set in
  `MAKEFLAGS`, the same. They are the checksums of Step 5b's build.
- `scripts/release-version.sh` refuses a value of two lines and `0.0.0`, and takes `1.2.3`.
- The rehearsal again, read on GitHub: run 46298869012 is green on the branch `rehearsal/542-step-5b1`,
  with the job `publish` skipped. Origin has `master` alone, no tag and no release.
- By a read of the changes. Each failure before the release commit goes through one function, which
  puts the three files back from the commit and prints the stop's line. The tag's push has its four
  cases, with origin's answer for the tag's commit. Each call of `gh` has the repository of origin's
  address, and the scripts set `GH_REPO` themselves. The script looks for the changelog's heading as text.
  The workflow takes the drafts of its tag away before it makes its own, and its comment says what
  holds.
- Three scripts that the reviewing session broke on purpose now fail a release test: a check that asks for
  another workflow, a line 5 that takes a published release with four files, and a dry run that fetches
  from origin.
- **Recorded, with no change asked.** In the workflow's new step, a pipe reads the list of drafts. A
  The pipe hides a list that fails, and the step then removes nothing: a step runs with `bash -e`, which
  has no `pipefail`. The job's last step still takes a draft away after a failure.
- Not checked: the job `publish` with its new step, and the step of the job `check` that runs
  `scripts/release-ci-check.sh`. A tag alone runs the two on GitHub: a rehearsal leaves that step
  before the script.

### Step 5b.2. The dry run, and one stand-in of the release tests (work item 542)

Four lines that are open on commit 6f1dc00. They came on 2026-11-29 from `frank-brigade-agy-neon`
(Antigravity CLI on Gemini 4 Neon), which read Step 5b for its behaviour. The reviewing session
confirmed lines 1 and 2 by runs of its own on 6f1dc00. A safety check of its own tools stopped the
removal that a run of line 3 needs. The agent that read this text ran all four lines in scratch clones
of 6f1dc00: each holds. No release is cut, and no tag is pushed. Step 5c does not start before this
step is reviewed.

**Do.**

1. **The dry run's signal test sends TERM alone.** `scripts/release.sh` sets its trap for HUP, INT and
   TERM. A dry run whose trap is for TERM alone passes every release test (measured). Send each of the
   three signals, with the launcher tests' way for a signal that the test's process ignores.
2. **The stand-in for `gh api` has no answer that fails for a tag with no published release.** GitHub's
   call ends with an error there, also while the release is a draft. The stand-in ends well with no
   text. Two tests give it a draft, as `true 5` and as `true 0`, which that address never gives. A
   line 5 with no `|| state=` at its look passes every release test (measured). In a real release,
   `set -e` ends that script at its first look, with no line. Make the stand-in fail as GitHub does.
   Test line 5's own path: no release yet, then a run in progress, then the release with five files.
3. **The dry run and a tracked file that is gone.** The dry run copies the tree as it is.
   `git ls-files` also names a tracked file that the tree no longer has. `tar` then prints its own
   errors on stderr. The pipe hides the failure of its left side, so the dry run ends with 0 (Neon's
   run, with `README.md` taken away). Copy only the files that the tree has. Hold the failure of each
   part of the copy.
4. **The dry run does not look at `plugin.json` after it wrote the version.** A run that is no dry run
   stops when the version did not go in. With `plugin.json` on one line, the dry run says that the
   file holds the version, and it does not (Neon's run). Do the same look in the copy.

**Recorded, with no change asked.** In line 5, the script takes each failure of `gh run list` as "no run
yet", for the whole wait of 30 minutes. `RELEASE_CI_POLL_SECONDS=0` is refused late, and not at all in a
dry run. No test holds the order of two refusals, a tree that is not clean and another branch. The
helper that takes the refusal out by its two marks can stop with a panic when the marks are in the wrong
order; Step 5c takes that helper out. `TestCrossGivesTheSameBytes` computes no checksum by itself; with
the Makefile's checksums made zeroes, `TestChecksumsCheck` fails, so the tests hold that rule.

**Done when** each line below holds.

- `make check` passes, and ci is green.
- Each of these scripts fails a release test: a dry run whose trap is for TERM alone; a line 5 with no
  `|| state=`.
- Tests: the dry run with a tracked file that is gone prints no line of `tar` and builds. A copy whose
  first `tar` fails stops the dry run. The dry run with `plugin.json` on one line stops with one line
  that names `plugin.json` and the version that it holds.

**Reviewed on 2026-11-29** by Frank's session `reviewer-session-usage-frank`, on commit 5932eae. Each
"Done when" line holds, and nothing of this step is to correct. The corrections of the review of Step
5b are complete. The review:

- `make check` passes, and ci is green.
- Two scripts that the reviewing session broke on purpose now fail a release test. A dry run whose
  trap is for TERM alone fails `TestReleaseDryRunThatASignalEnds`. A line 5 with no `|| state=` fails
  three tests.
- Three dry runs in a scratch clone. A plain one gives the checksums of a plain build. One with
  `README.md` moved out of the tree ends with 0, prints nothing on stderr, and gives the same
  checksums. One with `plugin.json` on one line ends with the exit status 1 and one line on stderr,
  which names the file and the version `0.0.0` that it holds. After the three, the tree is as it was, and no copy stays in the
  temporary directory.
- By a read: the copy is four commands with no pipe, and each one stops the dry run when it fails.
- Not checked: the dry run where a `tar` fails, except in the builder's test of it.

### Step 5c. The marketplace, the page and the record (work item 542)

Not before Step 5b.1 and Step 5b.2 are reviewed: both are, since 2026-11-29. It starts at Frank's own
word.

**Do.** Of point 47: "The marketplace file", line 6 of "The release's steps" with `make release-pin`, and
the last line of "`make checksums-check`", which is the marketplace's. Take out the refusal that Step 5b
put into line 1 of `scripts/release.sh` for the marketplace's step. `CHANGELOG.md` says of the plugin "with
no background process and nothing sent to a server", and three lines below it says that the launcher
fetches the binary (found at the review of Step 5b, 2026-11-29). Make that sentence true, with the words
that the bullet "A team that does not install it incurs nothing" of `invariants.md` has after this
step's commit. The landing comment has the new sentence. In the README, a section "Install"
for a member: the two commands, and that a new session is started after them; that a member who is asked
to allow `tally` commands can allow them all; what the launcher fetches and from where, and that the first
session after an install or an update fetches it at its start and counts from its first prompt; that it
runs on macOS and Linux and needs `curl`, which a plain Linux may not have, and that `tally version` in
a new session prints the version when Tally runs, and one line that begins `tally: ` when it does not;
how to update and how to remove it, with the directory `~/.local/state/tally/bin`, where the binary of
each version that was installed stays until the member removes it; and the three limits a member meets (points
33, 34 and 46: a checkout that is not joined gives sums no id; the groups need a session; which sessions
have a total of Claude Code's). The section "Use it from a checkout" stays, for a developer, with
`make dev-on`. `docs/agent/repository/gates.md` gets what its bullet "A release" lacks: the command, that
it stands on a green run, and the three stops of point 47 with the way on from each. And a decision
record with the next free number: how a release reaches a member, with E5's answers; why the entry is a
pin and not a path or a branch; what the launcher fetches and checks, and what a cold start does (point
47, line 6); and the owner's four rulings on work item 542 in his words. In this same commit, the
text of one bullet of `docs/agent/repository/invariants.md`, its two sentences, is replaced by the four
sentences of section 8, point 8, word for word, and no other word of that file changes. The record says
so, with the owner's words that handed the question to the reviewing session and Frank's decision, and
it names the four comments on work item 542 that section 8, point 8, lists. It also says what the review
of Step 5a measured: Claude Code does not wait for the fetch, and the fetch can go on after its session
has ended (section 3; point 47, line 9).

**Done when** each line below holds.

- `invariants.md` holds the four sentences of section 8, point 8, word for word, in the place of the
  bullet's two, and differs from the commit before in nothing else.
- A test writes the marketplace file for a commit and reads it back: the form of point 47, to the byte.
- `make checksums-check` with a marketplace file, each case in a scratch clone with tags of its own that
  are never pushed: passes with the form of point 47 and the commit of the tag of `plugin/bin/VERSION`;
  passes, with the line that begins `behind:`, with the commit of an older tag; fails, with one line, for
  a commit that no tag names, for a relative path, for a `sha` of 39 characters, for two plugins, and for
  another `url`.
- `DRY_RUN=1 make release version=0.0.1 work_item=542` prints line 6 with the file it would write.
- Each refusal of `make release-pin`, made on purpose in a scratch clone: the one line, and nothing
  changed.
- A rehearsal of an install, with no release: in a scratch branch of this repository, a marketplace file
  whose entry pins `plugin` at a commit of this step, added in a configuration directory of its own as E5
  did (`CLAUDE_CONFIG_DIR`): the install's commit is the pinned one, and its `hooks.json`, skill and
  launcher are that commit's. With `0.0.0` its hooks exit 0 and do nothing. Remove the branch afterwards.
- The README's "Install" section and the record are there, and `make check` holds the record in the index.

While the repository is private, the rehearsal's entry may name the ssh URL, as E5's did; the file that a
release writes names the `https` URL.

**Stop and ask if** Claude Code refuses a `git-subdir` entry where E5's worked.

**Reviewed on 2026-11-29** by Frank's session `reviewer-session-usage-frank`, on commits 3f0ba59 and
10df77c. Each "Done when" line holds. Six things are to correct before a release: Step 5c.1, below. None
lets a wrong binary out. The review:

- `make check` passes, and ci is green on both commits. Origin has `master` alone, no tag and no release.
- `invariants.md` has the four sentences of section 8, point 8, word for word, and no other change. The
  changelog's sentence on a background process has the same words.
- `scripts/marketplace.sh` writes the form of point 47. The tree has no marketplace file, as point 47
  says of the time before the first release.
- In a scratch clone: the dry run prints line 6 with the file. Six refusals of `make release-pin` give
  one line each, and the tree and the tags are as they were.
- The two marks of Step 5b's refusal are gone from the script and from the tests. A run of
  `make release` that is no dry run can now cut a release. No review ran one.
- The reviewing session accepts the seven calls of the builder's message of that day, a to g. Call f is
  right: a member's first prompt can come before the binary, and Tally then counts from a later prompt.
- Two of Frank's other sessions read the step, at Frank's word to use them. The Codex CLI session
  `frank-brigade-codex-reviewer` read it for its trust boundary: seven findings as faults.
  `frank-brigade-agy-neon` (Antigravity CLI on Gemini 4 Neon) read it for its behaviour, its tests and
  the truth of its pages: three as faults, four as no fault. Neon found no sentence of the README's
  "Install" that the launcher contradicts in what it does.
- The reviewing session confirmed lines 1 to 4 below by a read of the scripts and the pages. Lines 5
  and 6 are Neon's runs: it broke eleven rules of the two scripts in a copy, and six passed every test.
- The reviewing session did not run the rehearsal of an install: it read the driver and row T-67.
- Not checked: an install over `https` from a public repository; an install with a binary to fetch; the
  job `publish`; line 6 and `make release-pin` with the real `make push`.

### Step 5c.1. The corrections of the review of Step 5c (work item 542)

Four pages, three scripts, their tests and one driver. No release is cut, and no tag is pushed. The
first release, and the look through the repository for what should not be public, come after this step.

**This step does not change the bullet on sharing** of `invariants.md`, which says "sends nothing
anywhere". The launcher's download is the fact that the question of 2026-11-28 to the owner is about
(a comment on work item 542). Line 1 makes the pages say that fact exactly. The owner's answer says
what the bullet becomes.

**Do.**

1. **Sentences on the fetch that say more than is true.**
   - "It sends no fact of you or of a session", in the README, in `CHANGELOG.md` and in the first
     comment of `plugin/bin/tally`. The address of the download names the release's version, the
     machine's system and its processor type. `curl` sends its own name and version. GitHub sees the
     machine's network address, as for each download. Say that. Say also what does not go out: nothing
     of a session, no count, no name of a member or of a work item.
   - "one request", in the same three places and in ADR 0007. `curl` follows GitHub's answer to a
     second address. Say one download.
   - "runs only a file that matches", in the README, in ADR 0007 and in the first comment of
     `scripts/checksums-check.sh`. The launcher checks the file when it fetches it. A file in its place
     runs with no second check, and a developer's binary runs with none. Say when the launcher checks.
   - ADR 0007 names a ruleset for the release tags among the owner's things. `protect-release-tags` is
     there since 2026-11-27, as `gates.md` says.
   An ADR's "Decision" section does not change (`docs/decisions/README.md`). So ADR 0007 gets one
   `Corrected:` entry in its header, which says what was wrong and what holds. The README can also
   name the two processor types and the tool that checks the file (`shasum` or `sha256sum`).
2. **A signal in a release that is no dry run.** Only the dry run has a trap. A signal in line 2 leaves
   the version files changed. A signal after the tag is made here and before its push leaves a tag
   here. In both cases the script prints no line, and the same command then refuses. `release-pin` has
   the same gap: the file is written, and no commit is made. Give the real path of the two scripts a
   trap for HUP, INT and TERM. The trap ignores the three signals first. Before the release commit, it
   puts the three files back and prints a STOPPED line. After the tag is made here, it asks origin for
   the tag. With no tag on origin, it takes the tag away here: the same command can run again. With
   the tag on origin, it prints a STOPPED line that names `make release-pin`. In `release-pin`, it
   puts the marketplace file back.
3. **A version that is no step up.** `release-pin` refuses a commit that comes before the marketplace's.
   A lower version from a later commit passes it: after 0.2.0, a release 0.1.5 moves the marketplace to
   0.1.5. Claude Code finds an update by the version, so members stay at 0.2.0. In line 1 of the
   release, refuse a version that is not higher than each tag `v<n>.<n>.<n>` of origin. The first
   release has no tag to be held to, and the try after a tag whose run failed is the next version. In
   `release-pin`, refuse a version that is lower than the version of the marketplace's commit. Also,
   `scripts/checksums-check.sh` takes a tag `v0.0.0` as a release's tag (Neon's run): `0.0.0` is no
   release.
4. **The repository that the marketplace file names.** `scripts/marketplace.sh` writes the address of
   `appshapes/tally`. `release-pin` reads the tag and the release of the repository that origin's
   address names, which can be another one. Refuse, in the release and in `release-pin`, an origin that
   is not the repository of the marketplace file's address. The scripts take that name from one
   place. The launcher has the name in its own address: a test holds the two equal.
5. **Rules of the pin that no test holds** (Neon's runs, on a copy of 10df77c: six broken rules passed
   every test, and four of them are of weight). They are: `release-pin` with no fetch of origin's
   `master`; with no fetch of origin's tags; with no refusal of a marketplace file that has no `sha`
   line; and a checksums check that takes `v0.0.10` for `v0.0.1`. Add four tests. One has an origin
   that moved since the clone's last fetch. One has a tag that origin has and the clone does not. One
   has a marketplace file that no release wrote. One holds the line `behind:` with those two versions.
6. **The driver of the install's rehearsal** (`scripts/experiments/step-5c-live-checks/install.sh`).
   - A failure after the push of the scratch branch leaves that branch on origin: no trap removes it.
   - With a scratch directory that is no absolute path, `HOME` is relative. The launcher then ends at
     once with 0, and the driver's check of the hooks holds nothing.
   - It compares the files that the commit has. A file more in the install does not fail it. A pipe
     hides a `git ls-tree` that fails.
   - A pipe to `tail`, and an `echo` of the command's output, each hide a `claude` command that fails.
   Correct the four. Run the rehearsal again, and correct row T-67 to what the new run shows.

**Recorded, with no change asked.** `make push` pulls and pushes with no remote named, as Brigade's
does: a `master` that follows another remote goes there. `release-pin` and line 5 count five files and
do not hold their names; the workflow holds the names before it publishes. `release-pin` writes through
a `.claude-plugin` that is a symbolic link; the gate refuses a file that is one. When the marketplace
is at the version already, `release-pin` compares with no look at the last line's end; the gate holds
the file to the byte. A `make push` that fails at the first release leaves an empty `.claude-plugin`.
The gate's line `behind:` is the same for a pin that is newer. Two of the six broken rules of line 5
get no test: the look for `gh`, and a tag of origin that is no annotated tag.

**Done when** each line below holds; a line that is no test has its output in the landing comment.

- `make check` passes, and ci is green.
- By a read: the places of line 1 have their corrections, and ADR 0007 has its `Corrected:` entry with
  an unchanged "Decision".
- Tests, in each shell of the machine. A signal in line 2 of a release puts the three files back and
  prints the stop's line, and the same command then runs to its end. A signal between the tag here and
  its push ends with the line of its case. A signal in `release-pin` puts the marketplace file back.
- Tests: the release refuses a version that is not higher than a tag of origin, and takes the first
  release and the next version. `release-pin` refuses a version lower than the marketplace's. A tag
  `v0.0.0` is no release's tag for the checksums check.
- Tests: an origin that is not the marketplace's repository is refused, by the release and by
  `release-pin`. The launcher's address and the scripts' name are the same repository.
- Each of the four scripts of line 5, broken as that line says, fails a test.
- The rehearsal of an install again, with the corrected driver. The install has the files of the pinned
  commit and no file more. A scratch directory that is no absolute path, and a `claude` command that
  fails, each stop the driver. The scratch branch is removed, also when the driver ends early. Row
  T-67 says what the new run shows.

**Stop and ask if** a line needs a secret, a token or a permission that the workflow's own token does
not have, or a change of a ruleset.

**Reviewed on 2026-11-29** by Frank's session `reviewer-session-usage-frank`, on commits e09e45c and
ff7964d. Each "Done when" line holds. Six things are to correct before a release: Step 5c.2, below. None
lets a wrong binary out. Two print a false line about where members are. The review:

- `make check` passes in the review's clone, and ci is green on both commits (runs 46318092845 and
  46318757994). Origin has `master` alone, no tag and no release.
- By a read: the README, `CHANGELOG.md`, the launcher's first comment and the first comment of
  `scripts/checksums-check.sh` have the corrections of line 1. ADR 0007 has one `Corrected:` entry, and
  the diff of the file takes no line away. Point 47's own bullet "Nothing else is sent" still had the
  old sentences: this review corrects it there.
- The reviewing session broke 28 rules of the five scripts, one at a time on a copy of the tree
  (`scripts/review/step-5c/break-rules.py`). A test fails for 24 of them, and the four of line 5 are
  among the 24. Of the four that pass every test, two are in Step 5c.2's line 5, and two are in its
  "Recorded".
- A control of the review's own (`scripts/review/step-5c/second-signal.go.txt`): a second signal in the
  middle of the trap's work, in each shell. The three files go back, with the one line. Without the
  trap's first line, the control fails in each of its four cases.
- `release-pin` by itself, in a clone that does not have the tag, against a bare origin on the disk
  (`scripts/review/step-5c/pin-with-no-tag.sh`): the pull of `make push` brings the tag,
  `scripts/checksums-check.sh` passes, and the marketplace's commit comes to origin. So call b of the
  builder's message holds for a clone that takes tags.
- The reviewing session accepts the seven calls of the builder's message of that day, a to g. Call a is
  right: a tag that a person made cannot move the version that the marketplace is held to. Call c is
  right, and Step 5c.2's line 3 is what it left open.
- Two of Frank's other sessions read the step. The Codex CLI session `frank-brigade-codex-reviewer`
  gave five findings as faults and two as no fault. `frank-brigade-agy-neon` gave six as faults and
  three as no fault. The reviewing session ran four of them again, and read each other one in the
  scripts. Lines 1 to 4 of Step 5c.2, and the first part of line 5, come from the two. The rest is the
  review's own. The other findings are in "Recorded" there.
- The reviewing session did not run the rehearsal of an install. It read the driver and rows T-67 and
  T-70. Neon ran the driver against an origin on the disk, with a stand-in for `claude`: a command that
  fails, and each of HUP, INT and TERM after the push, in each shell. The branch was gone in each of
  the seven runs.
- Not checked: an install over `https` from a public repository; an install with a binary to fetch; the
  job `publish`; `make release` and `make release-pin` with the real `make push` against GitHub.

### Step 5c.2. The corrections of the review of Step 5c.1 (work item 542)

Three scripts and their tests. No release is cut, and no tag is pushed.

**Do.**

1. **A version with a zero before a number.** `scripts/release-version.sh` takes `0.0.01`, `00.1.0` and
   `0.0.00`. In the review's scratch repository, after the release 0.0.1, the release `0.0.01` ran to
   its end: a second tag for the same numbers, and the marketplace moved to it. `0.0.00` passes the
   refusal of `0.0.0`. Refuse a number of more than one digit that starts with a zero. The workflow runs
   the same script, so it refuses such a tag also.
2. **`release-pin` says that members get the release, and nothing is changed.** `stopped` takes a clean
   tree for a commit that is made. When the file cannot be written, the tree is clean and the commit is
   origin's. The line then says "the marketplace is at 0.0.1, and members get the release" (Neon's run,
   and the review's: a `.claude-plugin` that cannot be written). Hold the commit against the one that
   the script started from. When the two are the same and the tree is clean, the line says that nothing
   is changed and that the marketplace is not moved.
3. **The release's line after `release-pin` contradicts it.** For each failure of `release-pin`,
   `scripts/release.sh` says "the marketplace is not moved: members stay on the release before". When
   `release-pin` said that the marketplace is at the release, the two lines contradict, and the last one
   is wrong. `TestReleasePinWhosePushFailsAfterOriginTookIt` prints both, and holds the first alone
   (Codex's run, and the review's). The signal's line for the release's last line has a fault of the
   same kind: it says "Run make release-pin" when the commit is made and not pushed, and `release-pin`
   then refuses (Neon's run). Make the two lines of the release say only what is sure: the release is
   published, and the line of `release-pin` before says where the marketplace is and what comes next.
   A signal before `release-pin` sets its trap prints no line of `release-pin`, and `release-pin` then
   changed nothing: the release's line says that also.
4. **`back` of `release-pin` removes a file that the commit has.** When `git checkout HEAD` fails,
   `rm -f` takes the file away, and the stop's line says that the file is as the commit has it (Neon's
   run: an `index.lock` that a stand-in left). Remove only a file that the commit does not have. When
   the file cannot be put back, it stays as `release-pin` wrote it, and the line says so and names
   `git status`, as the release's own stop does.
5. **Two rules that no test holds.**
   - The first and the second number of a version. Neon broke each of the four lines of `higher` for
     them, and the review compared the second number as text. Each passed every test, because each
     version that the tests give to `higher` is `0.0.<n>`. Add four cases: `0.9.0` after `v0.10.0` is
     refused, and `0.10.0` after `v0.9.5` is not; `0.9.9` after `v1.0.0` is refused, and `1.0.0` after
     `v0.9.9` is not. Each of the four lines, taken out by itself, then fails one of the four.
   - The first line of the trap in `scripts/release.sh`, which ignores the three signals. Without it
     every test passes. The review's control holds it: take
     `scripts/review/step-5c/second-signal.go.txt`, or write a test like it.
6. **The dry run's trap.** `TestReleaseDryRunThatASignalEnds` failed in 10 of 2,160 cases under load,
   in both shells (`scripts/review/step-5c/dry-run-under-load.sh`, 12 processes and a count of 30). In
   each, the dry run left its temporary directory. It is the fault of Step 5a.1's line 5: a signal to
   a group does not reach each process at one moment. The signal's trap can then end the shell in the
   middle of its EXIT trap, or the signal can end the `rm` there: the review did not measure which. The
   test is in the gate, so it can fail the run of `ci.yml` on a release commit. Give the dry run the
   form that the launcher has: one function that ignores the three signals first and then removes the
   directory. The EXIT trap runs it, and the signal's trap runs it and then exits with 1. With that
   change in a copy, the same run had 0 of 2,160.

**Recorded, with no change asked.**

- `release-pin` in a clone that takes no tags (`remote.origin.tagOpt=--no-tags`): the pull of
  `make push` brings no tag, the gate refuses the marketplace file, and `release-pin` puts the file
  back (the runs of Codex and of Neon). The gate's line names the command that mends it,
  `git fetch --tags origin`. A fetch of the one tag by its full name does not move `origin/master` (the
  review's run), if a later change wants it.
- No test holds the gate inside the `make push` of `release-pin`: the tests' `make` is a stand-in. The
  review's run with `pin-with-no-tag.sh` has it.
- A tag that only the clone has counts as a release in line 1's look: the refusal then names a release
  that is none (Codex). The comment "the tags of this clone are origin's" says more than is true.
- A tag of origin with a number of more than nine digits compares wrong (Neon). The release makes no
  such tag.
- The line `[ "$known" != 0.0.0 ] || continue` of `release_above` changes nothing: `0.0.0` is higher
  than no version. No test holds the look at the marketplace's commit's version with
  `release-version.sh` (Neon), nor the removal of `plugin.json.bak` in `back` (the builder's call e).
- The driver deletes a branch `rehearsal/542-step-5c` that was on origin before its run, when its own
  push is refused (Codex). The name is the driver's own.
- A push that a signal ended can come to its end on origin after the script asked origin. Point 47,
  "A release that stopped", has that limit now.

**Done when** each line below holds.

- `make check` passes, and ci is green.
- A test: `release-version.sh` refuses each of `0.0.01`, `00.1.0` and `0.0.00`, with one line.
- A test: with a marketplace file that cannot be written, the line of `release-pin` says that nothing is
  changed, and the tree and the commit are as they were.
- A test holds each line of the stop after origin took the marketplace's commit: no line says that the
  marketplace is not moved. A test holds each line after a signal in the release's last line, in two
  cases: before the marketplace's commit, and after that commit and before its push. In the second
  case, the lines say that the commit is to push first. By a read: the release's line also holds when
  `release-pin` printed no line.
- A test: a `git checkout` that fails in `back` does not remove a file that the commit has, and the
  line says that the file could not be put back.
- The four cases of line 5 are tests. Each of the four lines of `higher` for the first and the second
  number, taken out by itself, fails a test. The trap of `scripts/release.sh` without its first line
  fails a test.
- `scripts/review/step-5c/dry-run-under-load.sh` with 12 processes and a count of 30 has no case that
  failed. The landing comment has its line.

**Stop and ask if** a line needs a secret, a token or a permission that the workflow's own token does
not have, or a change of a ruleset.

**How this step is reviewed.** The reviewing session reviews it alone: the gate, a read of the diff,
and each new test against its broken rule. It asks no other session. A fault that it finds is corrected
before a release, as `conventions.md` says of what a review finds. A limit that is no fault is recorded.

**Reviewed on 2026-11-29** by Frank's session `reviewer-session-usage-frank`, on commit 606c0c5, alone, as
the paragraph above says. Each "Done when" line holds, and the review found no fault. Nothing is left to
correct before a release. The review:

- `make check` passes in the review's clone, and ci is green (run 46329590222). Origin has `master`
  alone, no tag and no release.
- By a read of the diff: each of the six lines is built as the step says. By a run:
  `scripts/release-version.sh` refuses `0.0.01`, `00.1.0`, `0.0.00` and `0.01.0`, and takes `0.10.0`,
  `10.0.0` and `0.0.100`.
- The reviewing session broke 42 rules of the five scripts, one at a time on a copy of the tree
  (`scripts/review/step-5c/break-rules.py`, brought up to this commit). A test fails for 38. Each rule
  of this step's six lines is among the 38: the four lines of `higher`, the first line of each of the
  three traps, the look at the commit's own file, the line for a tree with no change, and `back`. In
  the 42 runs, which are a load of their own, no test failed that the broken rule does not touch.
- The load run of line 6, by the review: `dry-run-under-load.sh` with 12 processes and a count of 30
  had 0 of 2,160 cases that failed.
- A control of the review's own for the first thing that the builder recorded
  (`scripts/review/step-5c/signal-in-the-wait-for-ci.go.txt`): a signal to the group alone, as Ctrl-C
  sends it, in the release's wait for `ci.yml`. That wait is in a `$(...)` of the script. In 60 runs,
  in two shells and with INT and TERM, each run printed one STOPPED line and made no tag. So the fork
  that runs the trap in bash 3.2 is a fork at its start, as the builder's driver has it: the long wait
  is no such moment.
- The reviewing session accepts the six calls of the builder's message of that day, a to f. Call b is
  right: the commit's own file says whether the marketplace's commit is made, and a tree does not.
- Recorded, with no change asked. The builder's four: in bash 3.2 a `$(...)` fork at its start can run
  the trap also, which gives the same line two times and the trap's work two times; no test holds
  `tidy_dry_run;` in the dry run's signal trap, and the load run is its check; on macOS the tests run
  `release-pin` in bash under each shell of the test; and a KILL of `release-pin` leaves no line. And
  of the 42 rules, four pass every test: that the trap of `release-pin` stays to its last line (call
  d); `tidy_dry_run;` in the signal's trap; the removal of `plugin.json.bak` in `back`; and the line
  for `0.0.0` in `release_above`, which changes nothing.
- Not checked, as before: an install over `https` from a public repository; an install with a binary
  to fetch; the job `publish`; `make release` and `make release-pin` with the real `make push` against
  GitHub. The first release is the first run of each.

When Step 5c.2 is reviewed, the build of work item 542 is done: write the landing comment and move it to
the board's list for finished work. **The first release is not part of it.** It is the owner's. Before it, a session of Frank's
reads the repository for what should not be public and reports to him (section 8, point 8). Then he makes
the repository public, and then he calls
`make release version=0.1.0 work_item=<the release's work item>`, and the README's status line changes in
the commit that names the changelog's section. More texts change in that same commit. The report of the
read before public names three in its section 3: `CLAUDE.md`, lines 4 and 5, and `AGENTS.md`, line 11,
which say that nothing is released; and one sentence under `## [Unreleased]` in `CHANGELOG.md`, "It runs
only when a hook runs". A member's command runs Tally also, so the release's section says there that
nothing of Tally runs by itself. The reviewing session found one more after the report: in that
section the line "Nothing is released yet. The first release holds:". The owner's word came on 2026-12-27
(section 8, its last paragraph).

### Step 14. The repository knows the board's project (work item 659)

The owner's word of 2026-12-27 (section 8, point 12). The owner's advisor session `advisor-tally-rjae` builds
it, at that word, with an agent's review before the push: on that day the roster has no session that builds
Tally and none that reviews it. Nothing of this step ships: no file under `plugin/` changes, and none of the
program.

**Do**

1. `docs/agent/repository/conventions.md`. The bullet on work items says that a work item is in the project
   Tally, and that its landing comment says what ships. It no longer says "Closing a work item is the
   owner's". Two bullets are new: "The project Tally", with what holds being the owner's to say, and "A
   release is written on the board, and closes the finished work".
2. `docs/agent/repository/gates.md`. One bullet is new, "A release is written on the board": the commands in
   their order, and what each is refused over, after Telder's page of 2026-12-27
   (`docs/developer/release/cut-a-release.md` at commit 9abf07e of `appshapes/telder`), which Telder's first
   release on the board had corrected. The bullets "A release" and "A release that stopped" get one
   sentence and two.
3. The release's scripts print the board's step, and run none of it.
   - `scripts/release-lib.sh`: `board_step <prefix> <version> <work item>` prints the step, eight lines,
     through the `say` of the script that calls it.
   - `scripts/release.sh` prints it after its line 6, "6. the marketplace is at <version>: the release is
     done". The step is no line of the release: line 6 stays the release's last line. A dry run prints the
     step before its own last line.
   - `scripts/release-pin.sh` prints it at each of its two good ends: the marketplace is moved, or it is at
     the release already. It leaves the step out when `RELEASE_PIN_IN_RELEASE=1`, which `scripts/release.sh`
     sets for its line 6: so a release prints the step one time.
   - A stop prints no step, also one that comes after the marketplace is moved. `gates.md` says there to
     run `make release-pin` once more, which then changes nothing and prints it.
   - No script calls `brigade`.
4. `cmd/tally/release_test.go`. Every scratch repository gets a stand-in for `brigade`, which fails and
   writes its call where the end of the test reads it. `boardStep` is the step as the tests expect it.
   `TestReleasePrintsTheBoardsStepAndRunsNoneOfIt` and `TestReleaseWithNoBrigadeOnThePath` are new. Each
   assertion that holds a script's whole output, or its end, takes the step.
5. ADR 0009, with its line in the index.
6. Point 47 of section 4, "The release's steps", says that the step is printed after line 6.

**Done when**

- A release in a scratch repository, `make release-pin` by itself and a dry run each print the step one
  time, and the stand-in for `brigade` got no call.
- A release, `scripts/release-pin.sh` by itself and a dry run come to their end, with the step, when no
  `brigade` is on the PATH.
- Each command that the scripts print, or that `gates.md` names, is one that the usage line of its `brigade`
  command has (Brigade 0.67.0).
- `make check` passes, and CI is green on the commit.
- An agent reviewed the change before the push.

**Stop and ask if** a change would run a command against the team's board, would change a file under
`plugin/` or the program, or would change a rule of `invariants.md`.

### Step 15. Frank is the owner of Tally (work item 665)

Rjae's word of 2026-12-27 (section 8, point 13). The advisor session `advisor-tally-rjae` builds it, with an
agent's review before the push: the option that Rjae chose said so in the dialog, and the decision on the
board does not carry that sentence. It is pushed after the first release (work item 660), so that origin
does not move under a release. Nothing of this step ships: no file under `plugin/` changes, and none of the
program.

**Do**

1. ADR 0010, with its line in the index: Rjae's words, what was put to Rjae and what was turned down.
2. `docs/agent/repository/conventions.md`. One bullet is new, and it is the first: "The owner of Tally is
   Frank". It says since which word, that "the owner" in a rule is Frank and in a record of an earlier
   ruling Rjae, how a session asks Frank and writes the answer down, and what stays Rjae's. The bullet on
   Brigade says whose word a change there needs, and who asks for it. The file's title names the owner, and
   so does its line in `AGENTS.md`.
3. `docs/agent/repository/invariants.md`. The last of its opening lines sends the reader to the conventions
   rule file for who the owner is. No rule changes, and the first sentence keeps the words that section 8,
   point 10, records.
4. Section 1, point 3, of this plan says who the owner is, and how to read its older texts. The last
   paragraph of section 8 names Rjae where it tells what Rjae said, and says that work item 661 is closed.

**Done when**

- A session that reads the rule files alone can tell who decides what they keep for the owner, and how it
  asks.
- No sentence of the rule files, and none of section 1 of this plan, sends a decision on Tally to Rjae, but
  for a change in Brigade.
- `make check` passes, and CI is green on the commit.
- An agent reviewed the change before the push.

**Stop and ask if** a change would alter a rule of `invariants.md`, would change a file under `plugin/` or
the program, or would rewrite a text that records what was ruled before this step.

### Step 16. The usage page (work item 545)

Frank's word of 2026-12-28 (section 8, point 15). The build starts after Frank has read this text, point 48 and
the words below.

**Do**

1. `internal/reader`: a reading also gives the sums by hour and the cost, as point 48 says. It counts nothing in
   another way than before.
2. `internal/state`: the members `hours` and `cost_usd`, and the write of the page's file with the code that
   writes a session's file.
3. `cmd/tally`: `tally report --page`, the page, and its line in the usage text.
4. `docs/agent/repository/invariants.md`. In the bullet "It keeps numbers that are added to", after the sentence
   that ends "no span is kept.", comes this one, word for word: "For each session, the tokens are also kept as
   sums by the clock hour of the call's record, and these name no work item." The sentence at the top of the file
   that names the words of the second and the seventh ends, word for word: "the words of the seventh are of ADR
   0008, and the sentence on clock hours in the fourth is of ADR 0013." The names are links, and the "and" before
   "the words of the seventh" goes. No other word of that file changes.
5. ADR 0013, for point 48, with its line in the index. It supersedes ADR 0006 in part (that no cost is kept, and
   that a report makes no directory), and the Status line of ADR 0006 says so.
6. The README, the changelog and the plugin's skill: what the command does, where the file is, and that the cost
   is Claude Code's.
7. The project's page on the board. Before the build, Frank is asked for new words for R19 (its text says of a
   cost "None is shown today.") and for the entry of "out of scope" that names this page and the dollars of
   Claude Code's record as not built, and whether the page is a new requirement. The answer is written on the
   board.
8. The two earlier tests that hold that a session file has no cost, `TestSessionEndKeepsTheTotal` in
   `cmd/tally/total_test.go` and `TestTotalInTheFile` in `internal/state/total_test.go`, expect `cost_usd`.

**Done when** `make check` passes with a test for each line below, and the live lines hold.

- A reading of calls at 21:59:59 and 22:00:00 UTC gives two hours, each with its own call. A `timestamp` with
  another offset goes into its UTC hour. A call with no `timestamp` is counted and is in no hour.
- A message with several records, and a message that a fork's file repeats, is in one hour one time.
- For a session with two work items on, the hour sums added are the tokens of its sums added.
- A late reading puts its calls into the hours of their records, not into the hour of the report.
- The cost: a record's `totalCostUSD` is kept, 0 too. Not there, a text, below 0, or `hasUnknownModelCost` `true`:
  no `cost_usd`, and the four counts of each model are kept. A reading that takes the total away takes the cost
  with it. A session that is not from the start has none.
- A session file with a key of `hours` that is no hour, with a negative count there, or with a negative
  `cost_usd`, is left out as no session file. A file from before this step is read as it was.
- `--page` with a number, with `--by`, with `--json`, or without `report`: exit 2, and no file.
- `tally report --page` with no session variable, and with a `brigade` on the PATH that fails the test when it is
  called: stdout is the path and a line feed. An ended session whose transcript has grown is read first.
- The page has the three statements of the cost block, the last line of `tally report`, and the policy.
- The file has mode 0600. A symbolic link in its place is replaced, and the link's target is unchanged. With no
  Tally directory, the command makes it with mode 0700 and writes a page of zeros.
- The page's totals and its table are the numbers of `tally report --json`, added by the test. The shares of an
  example are held as text.
- Hours and days, with a fixed clock and a fixed time zone: the first and the last line of each table, an hour
  that is 24 hours old and is not in the first table, a day that is 30 days old and is not in the second, a time
  zone at UTC+5:30, and 30 days that have a change of the clock in them.
- The page names the tokens in no hour, and has no such line when there are none. An hour sum that is 31 days old
  is not among them.
- The cost block with two sessions that have a cost and one that has none, and with no cost at all.
- A model with the name `<script>alert(1)</script>` is text on the page, and a control character in a name is not
  there. The page has no script element and no address that a browser loads.
- `tally`, `tally report`, and each `--by` and `--json` of them print what they printed before, byte for byte, for
  session files that have the two new members.
- `go list -deps ./cmd/tally` has no line that is `net` or `net/http`. (`html/template` brings `net/url` and
  `net/netip`, which open no connection.)
- `invariants.md` has the new words, word for word, and differs from the commit before in nothing else.
- Live, headless, with the built plugin and a Tally directory of the check's own: a session of two turns that has
  a work item on. After its end, the page's totals and its table are those of `tally report --json`, and its hours
  are those of the transcript's timestamps. The file's `cost_usd` is the `totalCostUSD` of the transcript's newest
  record, and the page shows it with two decimals.
- Live, what E4 did not measure of the cost: the session resumed for one turn, and a session after `/clear`. The
  resumed session's record has a cost that is not lower than before, and the record after `/clear` starts at
  nothing. So no cost is added two times.
- Live: the page is opened in a browser and looked at. The browser asks for no other address.

**Stop and ask if** a record of Claude Code has a `totalCostUSD` or a `hasUnknownModelCost` of another kind than
point 48 says; or a cost goes over a `/clear`; or an earlier test fails, other than the two that line 8 names; or
a rule needs other words than those above; or anything asks for a change in Brigade.

**Built on 2026-12-28** by Frank's session `frank-tally-worker`. The live checks are
`scripts/experiments/step-16-live-checks/live.py`, and what they measured of the cost is in ADR 0013.

### Step 17. The subscription limits on the usage page (work item 546)

Frank's word of 2026-12-28 (section 8, point 16). The build starts after Frank has read this text, point 49 and
the words below.

**Do**

1. `plugin/hooks/limits.js` and its name under `modules` in `plugin/hooks/hooks.json`. The `description` in that
   file says that Tally reads at the five events, and that the module hands on the limits when they change.
2. `internal/state`: the limits file, with the code that locks and writes a session's file.
3. `cmd/tally`: `hook Limits`, which reads its own input before the code that wants a session's id and transcript,
   and the block on the page. The launcher does not change: on a cold cache it answers
   this hook with nothing, as every hook but the start's.
4. `docs/agent/repository/invariants.md`, with these words, and no other change:
   - In "A team that does not install it incurs nothing", the last sentence ends "but for that one fetch, and for
     the hand-over of a limit of the member's subscription that changed." in place of "but for that one fetch."
   - In "It keeps numbers that are added to", after the sentence on clock hours: "Of the limits of the member's
     subscription it keeps the newest value of each, with when it was read and when the limit starts again, and
     no earlier value."
   - In "It reads at the end of a turn", after "never on a clock.": "The subscription's limits come when Claude
     Code reports that they changed."
   - In "What it reads", before "Never a harness's auth file": "And the limits of the member's subscription:
     Claude Code hands an event to Tally's hooks module, and Tally takes nothing else from it. It keeps the limit
     of five hours and the one of the week."
   - In "Never spawn with a shell", at its end: "One exception: Tally's hooks module starts Tally's own launcher,
     and nothing else, with an argument array and Claude Code's whole environment, because Claude Code lets a
     module add a variable and not leave one out."
   - In the sentence at the top that names the words of ADRs: "and the sentences on the subscription's limits are of
     ADR 0014", as a link. The "and" before "the sentence on clock hours" goes.
5. ADR 0014, for point 49, with its line in the index.
6. The README, the changelog and the plugin's skill: what the page shows, whose figures they are, which are
   missing, and that an older Claude Code gives none.
7. The project's page on the board. Before the build, Frank is asked for a new requirement for the limits, for new
   words where R21, R24, R27 and the opening text no longer fit, and for the entry of "out of scope" that names
   work item 546 as not built. The answer is written on the board when the work lands.

**Done when**, each held by a test that fails without it, but for the line on what stays as it is:

- `hook Limits` with the two limits writes `limits.json` with mode 0600, each with its `read_at`. A second call
  with one limit replaces that one and leaves the other as it was.
- Beside a good entry, these are passed over, and only the good one is written: another kind, a percentage below 0,
  above 100 or that is no number, and a `resetsAt` that is no time or is not there. An input that is no list, or that
  is over the cap, changes nothing and gives one line on stderr. Each exits 0 with nothing on stdout.
- Two calls at once, one for each limit, leave both in the file.
- A file that is no limits file gives a page with no limit, and the next `hook Limits` writes it new.
- On a cold cache the launcher answers `hook Limits` with exit 0 and no output, and starts no download.
- The page has each kept limit with its percentage, its bar, its reset time and its reading time. A limit whose
  reset time is past shows no percentage. With no file the page says when limits come. In each case it names the
  limits that are missing.
- `hooks.json` names the five hooks as before and the one module. The module hears `session.measure` alone, calls
  `$.process.run` alone, and names no other program than `${$.plugin.root}/bin/tally`.
- The module, run on a stand-in of Claude Code's interface, hands on an entry that is new or changed, and only that
  one. It starts nothing when nothing changed, when there is no limit, and when one limit left the list. It passes the
  event on in each case, also when the start fails. The test needs `node`. With none on the PATH it is skipped, but in
  CI (`CI` is set) it fails.
- What the other commands print is as before, byte for byte.
- **Live**, on the built binary, by a script in `scripts/experiments/`: after one turn in a terminal and after one
  headless turn, `limits.json` has the two limits. Their percentages and reset times are those that a status line
  of the same terminal session was given, and the page shows them. The reset times and the percentages are also
  held against the `/usage` screen, where the five hours may differ by one point or two: E6 says why.
- Every live check runs with none of the outer session's `CLAUDE*` variables but `CLAUDE_CONFIG_DIR`: one of them,
  `CLAUDE_CODE_ENABLE_FUNCTION_HOOKS`, can turn modules on.
- **Live**, once by hand: the plugin installed from a marketplace, and not given with `--plugin-dir`, has its module
  loaded; and with Claude Code 2.1.200 the five hooks run and no limit comes.
- The page is looked at in a browser. `make check` passes.

**Stop and ask if** the module needs more of Claude Code than the event and the one call; an installed plugin's
module needs a yes of the member; a rule needs other words than those above; or anything asks for a change in Brigade.

**Built on 2026-12-28** by Frank's session `frank-tally-worker`, after Frank's word (section 8, point 16). The live
checks are `scripts/experiments/step-17-live-checks/live.py`. What was checked by hand is in ADR 0014.

## 6. What to carry over from Brigade's removed build

The build is in `appshapes/brigade` at commit 57b659c8. Read a file with `git show 57b659c8:<path>` in a
checkout of that repository. Copy code into this repository; never import from Brigade.

| File at 57b659c8 | Use |
| --- | --- |
| `internal/harness/transcript/transcript.go`: `Reader`, `consume`, `count`, `Tokens` | The line reading with a saved offset and a size cap, and the once-per-id count. Step 1. |
| `internal/harness/transcript/tokens_test.go` | The shape of the reader's tests. Step 1. |
| `internal/harness/usage/usage.go`: `Write`, `readCapped` | The private atomic write and the capped, symlink-refusing read. Step 2. |
| `internal/adapterkit`: `WriteAtomic`, `OpenNoFollow`, `LockFile` | What the two above call. Copy what is used, with its tests. Step 2. |

Not carried over: `internal/harness/usage/prices.go` (no price table), `internal/harness/workitem/work.go` (no
spans), `internal/harness/watch/usage.go` (no watcher).

## 7. Later steps, each at the owner's word

**The word given on 2026-11-28, and the order.** The owner gave his word for the steps 11, 12 and 13 (work
item 540: "A then C, but if there are Brigade changes then pause and discuss, otherwise continue."), for the
first part of step 9 (work item 541) and for step 5 (work item 542). They are built **in this order: 11, 12,
13, 9a, 5**, one at a time, each one reviewed before the next is started. A step's text is in section 5
before its build starts; where it is not there yet, the owner's reviewing session writes it. The other steps
have no word.

5. **A release that others can install** (work item 542; after 9a): a launcher that fetches the release's
   binary and checks its checksum, as Brigade's `plugin/bin/brigade` does, the release steps, and a
   marketplace file in this repository. Ruled on 2026-11-28, in comments on work item 542: the repository is
   public at the first release, which is the owner's own action, after a session has read the repository
   for anything that should not be public (his own, as ruled then; a session of Frank's since his word of
   later that day: section 8, point 8); Tally is not listed in Brigade's marketplace; macOS
   and Linux only. The build makes a release possible and cuts none: a release is the owner's to call.
   Experiment E5 measured how an install takes a plugin's files, and the marketplace pins the plugin to the
   release's commit for it. Section 4, point 47; Steps 5a, 5a.1, 5b and 5c of section 5.
6. **Sharing with the team**, off unless a member turns it on. No word: the owner ruled "no shared total for
   now" (section 8, point 1). Until this step, the rule's bullet says that Tally shares nothing (section 8,
   point 9, ADR 0008); this step changes the bullet again.
7. **The other harnesses**: Codex CLI, Grok Build, Muse Code, Antigravity CLI. Brigade's removed build has
   readers for the first three (`internal/harness/watch/hostfacts_codex.go`, `hostfacts_muse.go`,
   `grokname.go` at 57b659c8); none was proven live for sums by work item. No word.
8. **A budget on a work item** (work item 350, in Wanting). No word. The owner ruled on 2026-11-28 that it
   stays a later step of Tally. Its description still says US dollars and an estimated cost, which Tally has
   not: it needs new words before a build.
9. **A cost the harness states itself.** Claude Code writes one into the transcript at a session's end, in the
   `cost-state` record (section 3), and gives one to a member's status line.
   - **9a and 9b. Claude Code's own total for a session** (work item 541; after 13). Tally keeps the token
     counts of the newest `cost-state` record of a session that it counted from its start, and
     `tally report` shows them beside what was counted in those sessions, with the difference as "not in
     the transcripts, on no work item". Experiment E4 measured the record first: after a resume it holds
     the whole session, so no difference from a record before is taken; a forked session's record holds
     its parent's tokens too, so such a session has no total; and at `/clear` the record comes after the
     last hook, so a report reads an ended session once more. Section 4, point 46; Steps 9a and 9b of
     section 5. Only Tally changes: the owner agreed on that condition. Both steps are built and
     reviewed (2026-11-28): work item 541 is done.
   - The record's cost in US dollars, for a whole session: step 16. The status line's cost has no word.
10. **Work-item changes inside a part that a `Stop` hook turned back** (section 4, point 28): keep the parts
    and their sets until a `Stop` with `stop_hook_active` confirms them, and add them then. No word.
11. **A sum keeps its work item's id** (work item 540; section 4, points 32 and 33; Step 11 of section 5). A
    correction of the first version, found on 2026-11-28: on a machine with the boards of two teams, the
    sums of two work items with one number were added together. Built and reviewed on 2026-11-28; Step 11b,
    one rule more for the files of the first version, goes with Step 12.
12. **The report by roadmap item, tag and model** (work item 540, the owner's "A"; section 4, point 34;
    Step 12 of section 5).
13. **The board's counts in that report** (work item 540, the owner's "C"): for each roadmap item and each
    tag, how many work items the board has, how many are open and closed, and how many were created in the
    last 30 days, marked as the board's own and not this machine's. Not in it, by the proposal the owner
    ruled on: the days a work item was in each list and the date it was closed, which Brigade gives only
    as sentences. Section 4, point 43; Step 13 of section 5. The owner amended one sentence of
    `invariants.md` for it (section 8, point 6). Built and reviewed on 2026-11-28, with the steps 11b, 12
    and 12b before it: work item 540 is done.
14. **The repository knows the board's project** (work item 659; Step 14 of section 5; ADR 0009). The
    owner's word of 2026-12-27 (section 8, point 12): Tally has a project on the board, with its
    requirements, the owner's answers on what holds and a roadmap, and the repository's rule files and its
    release step come to know it. A release closes the finished work. Built on 2026-12-27.
15. **Frank is the owner of Tally** (work item 665; Step 15 of section 5; ADR 0010). Rjae's word of
    2026-12-27 (section 8, point 13): what the rules keep for the owner is Frank's to decide. Built on
    2026-12-27.
16. **The usage page** (work item 545; section 4, point 48; Step 16 of section 5; ADR 0013). Frank's word of
    2026-12-28 (section 8, point 15): a local HTML file with the token totals, the models, Claude Code's own
    cost, and the tokens by hour and by day.

17. **The subscription limits on the usage page** (work item 546, point 49; Step 17 of section 5): the five hours
    and the week, from Claude Code. Frank's word is in section 8, point 16. The limits of Codex CLI come with step 7
    of this section at the earliest: its session file has them (E6).

## 8. The owner's to decide

**Ruled on 2026-11-28, points 9 to 11 on 2026-11-30, points 12 to 14 on 2026-12-27, and points 15 and 16 on
2026-12-28.** Each of the
points 0 to 7 was put to the owner by itself, in the conversation of his session
`reviewer-session-usage-rjae`; the points 8 to 11
say where their answers were given. The question and the option he
chose, in the words put to him, are in a comment on the work item named.

0. **What Tally does about the calls the transcript does not show** (section 3: about 5 percent of the output
   and the cache reads, and nearly all of the uncached input; after compactions far more: in a session that
   was compacted four times in one turn the transcript showed 9 percent of the output tokens, E2, case N).
   The three ways were: say so and leave it; keep the harness's own total for the session beside what was
   counted, with the difference as "on no work item"; or spread the difference over the session's work items
   by their share, which is an allotment and no measurement. **Ruled: the second**, as step 9a (work item
   541). His words: "Does "Show Claude Code's total too" mean only changes to Tally? If so then I agree with
   your recommendation." It does. One sentence of the question was wrong and is corrected on work item 541:
   a report does say that such calls are left out, in its last line; it does not say how much they are.
1. **How a team sees totals** (step 6). **Ruled: no shared total for now** (comment on work item 538). Each
   member sees their own machine's numbers in `tally report`. Step 6 stays unbuilt until a team that uses
   Tally asks for it. The two ways not chosen: a comment on the work item through
   `brigade work-item comment`, and one number on a work item that anything can add to, which is a change to
   Brigade.
2. **Windows.** **Ruled: when a member on Windows asks** (work item 542). The first release says macOS and
   Linux.
3. **Whether Tally is listed in Brigade's marketplace.** **Ruled: not listed** (work item 542). Tally has a
   marketplace of its own in this repository, and Brigade's keeps one plugin.
4. **Whether `on` follows a session over `/clear`.** **Ruled: it stays as it is** (comment on work item 538;
   section 4, point 24): nothing is on after `/clear`, and the model turns a work item on again when the work
   goes on. It is changed only if a member misses time. The two ways not chosen: carry `on` over, or tell the
   model at the start after a clear which work items the session before was on.
5. **The time a tool ran after the member allowed it** is taken out of the turn with the wait before it
   (section 4, point 18). **Ruled: it stays as it is** (comment on work item 538): Tally runs only at a
   session's start and end and at a turn's start and end, and never at a tool call.

Also ruled that day, on the board: work item 538 is closed, the first version being done; work item 350 stays
a later step of Tally (step 8); and this session goes on as the reviewing session.

6. **One sentence of `invariants.md`, before step 13.** It says: "Every count comes from the harness's own
   records." A report that shows the board's counts shows numbers that come from Brigade's listing. **Ruled
   on 2026-11-28: the sentence is amended** (comment on work item 540). It becomes, word for word: "Every
   count of time and tokens comes from the harness's own records. A report may also show how many work items
   the board has, taken from `brigade` as released and marked as the board's." The change is made in step
   13's commit and not before it, with a decision record that names that comment.

7. **The rule on what Tally reads, for step 9a.** `invariants.md` said: "The transcript a hook is handed, and
   the subagent files of the same session beside it. Never a harness's auth file, never
   `$CLAUDE_CONFIG_DIR/sessions/*.key`, never another session's files." Step 9a has `tally report` read an
   ended session's own transcript once more, and a report can be run from another session. The builder
   stopped on it before its push. **Ruled on 2026-11-28: the words are amended** (comment on work item
   541), so that the rule says plainly what is done. The new words are in Step 9a's text, and that step's
   commit carries them with its decision record.

8. **What was still the owner's when the review was handed to Frank's session**, ruled on 2026-11-28, later
   that day. His session `reviewer-session-usage-2-rjae` had listed four things, and he answered them in
   order. His words are in quotes, and in comments on the work items named.
   - The open question on one sentence of `invariants.md`, "no timer, no watcher, no background process",
     which the launcher's one download in the background does not keep to the letter (point 47, line 6;
     the question and its three options are a comment on work item 542): "if this is in Brigade then go
     with your recommendation, if this is in Tally then hand to Frank's session". It is in Tally. So the
     reviewing session, Frank's `reviewer-session-usage-frank`, decides it. Only this question was handed:
     every other change to a rule of `invariants.md` stays the owner's alone.
     **Decided on 2026-11-28 by Frank**, in the conversation of that session: "Amend the sentence
     (Recommended)", which is option 1 of the question. Four comments of that day on work item 542 hold
     it: the question and its three options (21:21 UTC), the owner's words (21:31 UTC), Frank's choice
     with the first words, and the words as they are here, which the agent review of this text corrected.
     The bullet is two sentences today, from "**A team that does not install it incurs nothing**" to "An
     idle session runs none of its code." Its whole text becomes, word for word, these four sentences,
     and nothing of the old text stays beside them: "**A team that does not install it incurs
     nothing**, and an installed Tally runs only when a hook runs: no timer, no watcher, and no
     background process but one. When the hook of a session's start runs and the release's binary is
     not yet on the machine, the launcher fetches it in the background. Once the binary is there,
     nothing of Tally runs in the background. An idle session runs none of its code, but for that one
     fetch." Two things the words hold on purpose. The option's own words said "one time for each
     version", which is not exact: a fetch that failed is started again when that hook next runs (point
     47, lines 6 and 7). And they say "the hook of a session's start", not "a session's start": that
     hook also runs at a resume, a clear and a compaction (section 3), so a fetch can start in the
     middle of a session. The change is made in Step 5c's commit and not before it, with that step's
     decision record. Until the first release the version is `0.0.0` and the launcher fetches nothing.
     The review of Step 5a holds the words against the built launcher; if they do not say what it does,
     they are corrected in a new comment on work item 542 and here, before Step 5c is built.
   - Closing the work items 540 and 541: "close them". They are closed.
   - Who reads the repository for what should not be public, before it is made public: "Frank's". Making
     it public and calling the first release stay the owner's.
   - The work items 543 and 545, which had no word of his: "hand them to Frank for word".

9. **The bullet on sharing of `invariants.md`.** It said: "**Sharing is off unless a member turns it on.**
   With it off, Tally writes only in its own data directory and sends nothing anywhere." The launcher of
   point 47 downloads the release's binary from GitHub, and Tally has no switch for sharing. The question
   was put to the owner on 2026-11-28 (a comment of 21:41 UTC on work item 542). The read of the
   repository before it is public found the same sentence, as the one thing that must change first.
   **Ruled on 2026-11-30: the bullet takes the draft** (a comment of that day on work item 542, with the
   question as it was put). His words in Slack, in the thread of the note on that read: "Ask me about
   the open items, one at a time." To this item, of the options A (take the draft as it is), B (his own
   words) and C (leave the bullet): "A". The bullet becomes, word for word: "**Tally shares nothing with
   the team.** It writes only in its own data directory, and it sends nothing of a session anywhere. Its
   launcher makes one download of the release's binary from GitHub; the README says what that download
   shows." The change is made by the reviewing session in the commit of the execution log's row T-75,
   with its decision record, ADR 0008. No code changes. ADR 0001 keeps its Decision: a step that builds
   sharing (section 7, point 6) changes the bullet again, at the owner's word.

10. **The first sentence of `invariants.md`.** It says: "The first seven are the owner's rules of
    2026-11-27 (ADR 0001)." Since Step 5c (commit 3f0ba59) the second rule has words of ADR 0007, and
    since point 9 the seventh has words of ADR 0008. **Ruled on 2026-11-30: the page takes one sentence
    more** (a comment of that day, 16:43 UTC, on work item 542, with the question as it was put). Of the
    options A (add the sentence), B (leave) and C (his own words), his word in Slack: "A". The page has,
    after that first sentence and word for word: "The words of the second are of ADR 0007, and the words
    of the seventh are of ADR 0008." The two names are links. It is no rule, and it has no decision
    record of its own. The change is in the commit of the execution log's row T-76.
11. **What the read before public found, and that was the owner's choice.** The report (a comment of
    2026-11-30, 01:57 UTC, on work item 542) has twelve such things in its section 2, each with a
    recommendation. None is a secret. **Ruled on 2026-11-30**, in the same Slack message as point 10:
    "use your recommended option for the remainder of open questions. Pause only if you truly require my
    input." The reviewing session reads "the remainder" as those twelve: they were the open items of
    its message to him. So the recommendation holds for each, and the comment of 16:43 UTC lists them.
    - Eight are "leave".
    - The second and the sixth named two ways: "leave, or put the Slack quote in other words", and
      "leave, or round them". The reviewing session took the first, "leave", and told the owner so.
    - The third was done at commit a343612. The versions of the log before that commit keep the
      words, in the git history.
    - The ninth says more: Brigade's released launcher calls `curl` with no `-q`, and the
      recommendation is "correct Brigade's launcher, then leave". Work item 549 of the board has the
      correction. It is a change in Brigade and no part of this plan; it is not started, and who works
      it is Frank's word. This plan does not make the public repository wait for it: the fault needs a
      file in the member's own home, and Brigade's code is public already. The owner is told so.

    So nothing is taken out of the repository before it is public.

12. **Tally's project on the board, and who closes finished work.** The board keeps projects (Brigade's
    ADR 0070, of 2026-12-24): a page of what a product must do, a mark on each requirement that says
    whether it holds, the releases and the roadmap. **Ruled on 2026-12-27**, in the question dialog of the owner's advisor session
    `advisor-tally-rjae`, after the draft of the page was shown on a private page. Each question, the option
    chosen and the ones turned down are a decision on the board, in the words put to the owner.
    - The page goes on as drafted: the opening text, what is out of scope and 40 requirements, with the
      five that were not wholly true that day (R30 to R33, on install and release, and R37, on Linux). The
      word: "Yes, as drafted (Recommended)" (decision 160d2f03 on the project Tally).
    - The answers on what holds are the owner's as that session proposed them: 35 hold, of the plugin as it
      was on `master` that day; R31, R32, R33 and R37 hold in part; R30 does not hold. The word: "All as
      proposed (Recommended)" (decision 831cd460).
    - Two goals lie ahead, each with a roadmap item: the first release (657) and a session that is seen to
      be counted on Linux (658). The word: "First release is out (Recommended)" and "Seen to count on Linux
      (Recommended)" (decision a3d8a044). Not chosen: that Tally's own team counts its work with it. Two
      roadmap items were made after the fact, for the finished work: 655, with work item 538, and 656, with
      the work items 540 and 541.
    - Tally takes the two rules on closing that the owner gave Telder that day, written as an ADR, and the
      advisor session builds the repository's side. The word: "Telder's rules; I build it (Recommended)",
      where the "I" is that session (decision fbc4ebf7 on work item 659). It is Step 14, with ADR 0009. The
      sentence that gives way, "Closing a work item is the owner's", is of the conventions rule file and
      no rule of `invariants.md`.
13. **Who the owner is.** **Ruled on 2026-12-27 by Rjae**, the owner until then, in the question dialog of
    the advisor session `advisor-tally-rjae` (decision a91eb758 on the project Tally). Rjae had asked that
    day what has to change to make Frank the owner: "I really do not need decisions to come to me regarding
    Tally since Frank is the sole developer on the project." The session read the rule files, this plan, the
    board and GitHub for where the owner is named, and put three options: all of it goes to Frank; all but
    the rules of `invariants.md`; not now. The word: "Option 1, but you named only one of `appshapes` repos,
    so for clarity I will say: Tally is the ONLY repo to carry Frank as owner. All other repos, current and
    future, default to me as owner." Option 1 was "Yes, all of it". The word came at 18:08 UTC. It is Step 15,
    with ADR 0010. **From that word on "the owner" is Frank.** What Rjae ruled in the points above stands
    until Frank changes it. This section's title and the title of section 7 mean Frank for whatever is
    decided next. Frank's session `frank-tally-main` reported that day that Frank takes the ownership.
14. **The next release stands on the board before it is cut.** **Ruled on 2026-12-27 by Frank**, the owner, in
    the question dialog of the session `frank-tally-main` (decision d443e306 on work item 697). Rjae had decided
    that day that the rule goes to every repository of `appshapes` but Muster (decision d1e1e307 on the project
    Brigade). Whoever cuts a release adds the next one to the board, and a landing puts its work item into it.
    The word: "Yes, do it now (Recommended)". Not chosen: later, and not for Tally. It is ADR 0012, and no step
    of this plan.
15. **The usage page.** **Ruled on 2026-12-28 by Frank**, in the question dialog of the session that works on
    545. Each question, with the options, is a decision on work item 545.
    - A token sum for each clock hour is permitted, with one sentence more in the rule "It keeps numbers that
      are added to": "Yes, for each hour (Recommended)" (decision b48ec4ad). Not chosen: for each day only, and
      no such sum.
    - Tally keeps Claude Code's own cost and shows it on the page: "Yes, keep and show it (Recommended)"
      (decision 4320e68b). Not chosen: tokens only.
    - The page is a local HTML file, and the command prints its path: "Local HTML file (Recommended)" (decision
      24063c05). Not chosen: that the command also opens the browser, and the terminal only.
    - The session that works on 545 writes the step, an agent reviews it, and Frank reads it before the build:
      "This session (Recommended)" (decision cd88a792).
    - After Frank had the step: "Yes, build it (Recommended)", with the sentence of the rule that the step
      quotes. A cost that Claude Code marks with `hasUnknownModelCost` is left out: "Leave the cost out
      (Recommended)". And the project's page on the board gets three changes when the work lands: "Yes, all
      three (Recommended)" (decision 20efe7be, which has them and what was not chosen).

16. **The member's subscription limits** (2026-12-28, work item 546): Frank's word, in the question dialog of Frank's
    session `frank-tally-worker`, after the experiment page E6:
    - "Yes, add the module (Recommended)": Tally may read the limits of five hours and of the week through a hooks
      module of its plugin (decision fcd677a2). Not chosen: a Tally command in each member's own status line, and no
      limits at all.
    - "Yes, newest with its time (Recommended)" (decision 5efd2657). Not chosen: a history.
    - "Usage page only (Recommended)" (decision e40d32c7). Not chosen: also lines in `tally report`.
    - After Frank had the step and the words for `invariants.md`: "Yes, build it (Recommended)" (decision bc16703f).
      And the project's page on the board changes when the work lands: "Yes, all of them (Recommended)" (decision
      33890613, which has them).

No point of this section waits for the owner, and none waits for the reviewing session. The first release is
work item 660, under roadmap item 657. The repository is public, as Rjae told Frank on 2026-12-27. Rjae's
word as the owner came that day: Frank calls the first release, with the version 0.1.0 (decision 2d05bad7 on
work item 660). To call each later release is the owner's, and the owner is Frank since Rjae's word of that
day, 18:08 UTC (point 13). Work item 661, the check on Linux under roadmap item 658, was closed at the first
release, as the roadmap items 655 to 658 were (row T-83 of the execution log).
