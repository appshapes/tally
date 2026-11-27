# Tally

Time and tokens for each work item, counted from your own coding sessions. Tally is a plugin that stands beside
[Brigade](https://github.com/appshapes/brigade): a team installs it if it wants it, and a team that does not
install it has none of it.

**Status: being built, not released.** [The execution log](.context/plans/tally-execution-log.md) says which
steps of the plan are done. Nothing here can be installed yet.

- What Tally is, and why it is not part of Brigade:
  [the first decision](docs/decisions/0001-keep-time-and-tokens-per-work-item-in-a-plugin-beside-brigade.md).
- What it must never do: [the rules](docs/agent/repository/invariants.md).
- How it is built, step by step: [the plan](.context/plans/tally-plan.md).
- An agent starts at [CLAUDE.md](CLAUDE.md), or at [AGENTS.md](AGENTS.md) in a harness that reads no imports.
