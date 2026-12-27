# Tally

Time and tokens for each work item, counted from a member's own coding sessions: a plugin that stands beside
Brigade (`appshapes/brigade`) and uses its command line as it is. **It is being built step by step**:
[the execution log](.context/plans/tally-execution-log.md) says which steps of the plan are done, and
[the changelog](CHANGELOG.md) what each release holds. This file is the agent's root. The rule files below
load with it; each is one subject, and a rule lives in exactly one of them. Humans start at
[README.md](README.md).

Before any work, read [the plan](.context/plans/tally-plan.md) and work its next step, and no other.

@docs/agent/repository/conventions.md
@docs/agent/repository/invariants.md
@docs/agent/repository/gates.md

# Overrides
- @./CLAUDE.user.md (optional, local-only, gitignored — absent in fresh clones)
