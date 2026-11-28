# Tally

Time and tokens for each work item, counted from your own coding sessions. Tally is a plugin that stands beside
[Brigade](https://github.com/appshapes/brigade): a team installs it if it wants it, and a team that does not
install it has none of it.

**Status: the first version is built, not released.** It runs from a checkout of this repository, in Claude
Code on macOS and Linux (see below); nothing here can be installed yet. [The execution log](.context/plans/tally-execution-log.md)
says how each step of the plan was built and checked. A release, and every later step, waits for the owner's
word.

- What Tally is, and why it is not part of Brigade:
  [the first decision](docs/decisions/0001-keep-time-and-tokens-per-work-item-in-a-plugin-beside-brigade.md).
- What it must never do: [the rules](docs/agent/repository/invariants.md).
- How it is built, step by step: [the plan](.context/plans/tally-plan.md).
- An agent starts at [CLAUDE.md](CLAUDE.md), or at [AGENTS.md](AGENTS.md) in a harness that reads no imports.

## Use it from a checkout of this repository

Tally is not released, so a member uses it from a checkout, in Claude Code on macOS or Linux, with Go on the
machine:

```sh
make plugin-dev
```

This builds `bin/tally`, points the plugin's launcher at it, and starts Claude Code with the plugin of the
checkout. `make dev-off` takes the pointer away again. The session then counts
its turns by itself, and its model runs the first four of these commands when it takes a work item or
stops work on one; a member can type each of them too:

```text
tally on 346 349        this session works on 346 and 349 from now on
tally off 346           it no longer works on 346
tally                   what this session works on, and what it has added to each
tally report            every work item this machine has added to: time and tokens
tally report --by tag   the same in groups: `--by roadmap`, `--by tag` (both with the board's counts) or `--by model`
```

The groups by roadmap item and by tag come from the board of the session's team, which Brigade gives: so
these two need a session, and a member types `! tally report --by tag` there. A tag is how a team marks a
project. Outside a session, and for a team with no board, the command prints the rows with no groups and
says that the groups are missing.

By roadmap item and by tag, the report also shows the board's counts: how many work items each roadmap item
and each tag has, how many are open, how many are closed, and how many were created in the last 30 days.
Those lines begin with `on the board`. They count the board's work items for all members. The time and the
tokens are your machine's, and Tally never adds the two kinds of number together.

`tally report` also prints Claude Code's own total for your sessions, beside what Tally counted in their
transcripts, and the difference between the two. The numbers of that total are Claude Code's own, from the
record that it writes at a session's end, and not Tally's. A session has no total when it still runs, when
it ended with no record, or when Tally did not count it from its start.

When Claude Code asks you to allow a `tally` command, you can allow them all (`Bash(tally *)`), so that no
`tally` command waits for you. What Tally counts stays on your machine, in `~/.local/state/tally/`.
