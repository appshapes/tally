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

This builds `plugin/bin/tally` and starts Claude Code with the plugin of the checkout. The session then counts
its turns by itself, and its model runs these four commands when it takes a work item or stops work on one;
a member can type them too:

```text
tally on 346 349        this session works on 346 and 349 from now on
tally off 346           it no longer works on 346
tally                   what this session works on, and what it has added to each
tally report            every work item this machine has added to: time and tokens
```

When Claude Code asks you to allow a `tally` command, you can allow them all (`Bash(tally *)`), so that no
`tally` command waits for you. What Tally counts stays on your machine, in `~/.local/state/tally/`.
