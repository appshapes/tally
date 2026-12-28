---
name: work
description: >-
  Tally counts the time and the tokens of this session for each work item. This skill says how: `tally on
  <number>` when work on a work item starts, `tally off <number>` when it is finished or landed, and `tally`
  or `tally report` when the user asks what was counted for a work item.
---

# Tally: say which work item this session works on

Tally adds the time and the tokens of each turn of this session to the work items the session is on. You say
which work items those are. Tally measures the rest from the session's own records: never estimate a time or
a number of tokens yourself, and never write one that Tally did not print.

The commands run with the Bash tool. Run each `tally` command as a command of its own, with nothing before or
after it on the line.

## When you take a work item

Run `tally on <number>` before you do other work for it:

```sh
tally on 346
```

It prints what the session is on now, such as `on: 346`. Several work items can be on at once
(`tally on 346 349`): a turn's time and tokens are then shared between them in equal parts. Put a work item on
only while you work on it, and leave it on from turn to turn while that work goes on: do not take it off at
the end of each turn.

## When you stop work on it

Run `tally off <number>` when the work is landed, handed back or set aside:

```sh
tally off 346
```

`tally off` with no number takes every work item off.

## When you go from one work item to another

Put the new one on first, then take the old one off, in that order:

```sh
tally on 349
```

```sh
tally off 346
```

The moment between the two commands is then shared by both. The other way round it would be on no work item.

## A new session, and after `/clear`

A new session has nothing on. A session after `/clear` has nothing on either: Tally does not carry the work
items over. When the work on a work item goes on there, run `tally on <number>` again. When you are not sure
what is on, run `tally`.

## When the user asks what was counted

- `tally` prints what this session is on, and the time and the tokens it has added to each work item.
- `tally report` prints every work item this machine has added to. `tally report <number>` prints that one's lines.
- `tally report --page` writes a usage page for the browser and prints its path: tokens by model, by hour and by
  day, Claude Code's own cost, and how much of the subscription's limits is used. Give the user the path.

Show the user the output as it is. The counts are what the session's records show; the calls Claude Code makes
for itself are not in them. The last line of `tally`, of `tally report` and of the page says so.

## When a command does not work

- `tally: the board has no work item <number>; nothing was changed` (exit 2): the team's board has no such
  number. Tell the user, and do not try another number by yourself.
- `tally: not inside a session` (exit 2): the command ran outside a session. Run it with the Bash tool.
- Any other line that begins `tally:` on a failed command: tell the user what it says. Do not change or remove
  Tally's files to make it work.

A subagent does not run `tally`: its calls are counted with the session that started it.
