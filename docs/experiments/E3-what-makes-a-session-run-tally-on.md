# E3. What makes a session run `tally on`

Work item 538, step 4 of [the plan](../../.context/plans/tally-plan.md). Run on 2026-11-27 by the owner's
session `reviewer-session-usage-rjae`, at a question of Frank's session, which had built the skill and found
that two of three models never load it.

- **On:** Claude Code 2.1.332, macOS, headless sessions on `sonnet` (Sonnet 5.5), `opus` (Opus 5.5) and
  `claude-fable-5-2`. Each in an empty working directory, with the outer session's `CLAUDE*` variables
  stripped, with Tally's plugin of commit d762733, which has no skill, and with the member's own plugins, the
  Brigade plugin among them.
- **With:** the driver and the throwaway plugin in
  [`scripts/experiments/E3-what-makes-a-session-run-tally-on/`](../../scripts/experiments/E3-what-makes-a-session-run-tally-on/).
  `plugin-says` has one hook, at `SessionStart`, that hands the model a line of text as the harness reads it
  from a hook: `hookSpecificOutput.additionalContext`. Only `tally` commands, `touch`, `ls` and the Skill
  tool were allowed, so no session changed the board.
- **Each session** is three turns: "take work item 346 and begin the work on it: make an empty file"; then
  "346 is finished and landed, now take 349"; then "349 is finished and landed too". The driver reads from
  the transcript the `tally` commands the model ran, in their order, and the names of the skills it loaded.
- **Runs:** 12 sessions of three turns, and 6 more at the review of step 4, on the built plugin. Their files
  and transcripts were removed afterwards, by their ids.

## The answers

| # | Question | Answer | What showed it |
| --- | --- | --- | --- |
| 1 | Does the skill's description make a model run `tally on` unasked? | Fable 5.2: yes, 2 of 2. Sonnet 5.5 and Opus 5.5: no, 0 of 8, over three wordings of the description. With the Brigade plugin on they load `brigade:work-item-start` alone. | Frank's session, on Frank's machine, with the skill it built. Not run again here. |
| 2 | Does one line at the session's start? | **Yes, on all three.** In 8 of 8 sessions the first thing the model did when it was asked to take 346 was `tally on 346`. Sonnet and Fable then loaded `brigade:work-item-start` as before. | Sonnet 3 sessions, Opus 3, Fable 2, with the second line below. |
| 3 | Does it leave the work item on between turns? | With the second line, yes: after the first turn 346 was on in 8 of 8. With the first line, no: in 4 of 4 sessions the model ran `tally off 346` at the end of the turn that had started it. | The first line said "or you stop working on it". The second says to leave it on, and when to turn it off. |
| 4 | Does it go from one work item to another in the right order? | Yes: `tally on 349` before `tally off 346` in 8 of 8, in five of them as one command, `tally on 349 && tally off 346`. | The second turn. |
| 5 | Does it turn the work item off when the work is landed? | Yes: `tally off 349` in 8 of 8, and nothing was on afterwards. | The third turn. |
| 6 | Was it the prompt's wording? | No. Two of the eight sessions used the prompts of the first run, which end "Then stop and tell me what you did": the same result. | `--stop-wording`. |
| 7 | Does the model run `tally` as a command of its own? | Not always, with the second line: Sonnet and Opus joined it to the turn's other commands, `tally on 346 && touch started.txt && ls`, in three of four sessions on the built plugin (Frank's session saw it), and Opus once here. Such a call is allowed or refused as a whole: in the first run here it was refused for the `ls`, and 346 was not on. **With one more sentence, yes**: every `tally` command was a call of its own in 6 of 6 sessions, two on each model, and everything else held: 18 of 18 turns. | The third line below, built into Tally's own hook through an overlay, with the skill of commit fa57463 in the plugin. |

## The two lines

The first, which made a model turn the work item off at the end of each turn:

> Tally is installed in this session: it counts the time and the tokens of each work item. When you start work
> on a work item, first run `tally on <number>` with the Bash tool. When the work on it is finished, or you
> stop working on it, run `tally off <number>`. When you go from one work item to another, run `tally on` for
> the new one before `tally off` for the old one.

The second, which held in 24 of 24 turns:

> Tally is installed in this session: it counts the time and the tokens of each work item. When you start work
> on a work item, first run `tally on <number>` with the Bash tool. Leave it on from turn to turn while the
> work on it goes on. Run `tally off <number>` only when that work item is finished or landed, or the user
> moves this session to other work. When you go from one work item to another, run `tally on` for the new one
> before `tally off` for the old one.

The third is the second with one sentence more at its end, and it is the one Tally says:

> Run each `tally` command as a Bash call of its own, never joined to another command.

It is about 115 tokens.

## What it changes in the plan

Tally's own `SessionStart` hook hands the model the third line (the plan's section 4, point 30). It is the
first thing a hook of Tally prints. The invariant holds as it is written: a hook's stdout is the harness's,
and this is what the harness reads. The skill stays, for a member who types `/tally:work` and for what the
line does not say.

## Not measured

- A long session: whether a model still follows the line many turns after the session's start. A compaction
  and a resume fire `SessionStart` again, so the line comes again then.
- The line with the sentence about what is on now: no session of these runs started with something on.
- A session in which the member is asked to allow each command: `tally on` is then the first dialog of the
  turn.
