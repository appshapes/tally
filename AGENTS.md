# Tally, for an agent that reads no imports

`CLAUDE.md` is this repository's agent root and loads its rule files through `@` imports. A harness that reads
`AGENTS.md` instead reads the same files here, in the same order, before changing anything:

1. [Conventions: the owner, git, commits, work items, the plan, decisions](docs/agent/repository/conventions.md)
2. [Invariants: what Tally is, what it reads, what it never does](docs/agent/repository/invariants.md)
3. [Gates: what runs before a push](docs/agent/repository/gates.md)

Then read [the plan](.context/plans/tally-plan.md) and work its next step, and no other.
[The execution log](.context/plans/tally-execution-log.md) says which steps are done, and
[the changelog](CHANGELOG.md) what each release holds.
