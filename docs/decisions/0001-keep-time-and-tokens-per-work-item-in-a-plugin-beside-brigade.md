# 0001. Keep time and tokens per work item in a plugin beside Brigade

- **Status:** Accepted
- **Date:** 2026-11-27
- **Supersedes:** none

## Context

Brigade built this once inside itself, as its work items 346 to 349: a record of which work item a session works
on, each session's usage read by Brigade's watcher, an estimated cost from a price table, and sharing through
the team's board. The owner reviewed that build on 2026-11-27 and ruled that none of it is released. It left
Brigade in commit b0534d9f, and Brigade's ADR 0040 records why.

What the review measured, on six Claude Code sessions with Claude Code 2.1.332 (the account is in
`appshapes/brigade`, `.context/plans/time-and-usage-plugin-538.md`, section 2):

- The reading ran for every session of every team, with no switch.
- A session was limited to one work item.
- 11 percent of the sessions' wall clock was spent in turns, so a span from start to stop measures how long a
  session was open.
- The cost method gave $269 where list price gives $332: a subagent's calls are in files of their own, which
  were not read, and 1-hour cache writes were priced as 5-minute ones.

The owner's concern beyond the faults: Brigade is for session collaboration, and it should not keep growing.

## Decision

1. Time and tokens per work item are the work of Tally, a plugin of its own in this repository, which a team
   installs if it wants it. A team that does not install it has no code of it, no file and no output.
2. Tally adds nothing to Brigade. It uses the `brigade` command line as released, and it works without it.
3. A session can work on several work items at once.
4. Tally keeps a time-spent number and token counts for each work item and adds to them. It keeps no start, no
   stop and no span. Only the time of a turn counts.
5. Tally reads at the end of a turn, from the harness's own records, and never on a timer.
6. Tally ships no price table. It reports tokens, and a cost only where the harness itself states one.
7. Sharing with the team is off unless a member turns it on.
8. The first version is for Claude Code, on the member's own machine.

## Alternatives considered

- **In Brigade, behind a team-level switch.** A team that left it off would run none of it. It lost: the code,
  the option and the pages would still ship to every team, and each follow-up would land in Brigade again.
- **A second plugin inside Brigade's repository.** Claude Code allows several plugins in one marketplace
  repository, and it would share Brigade's release steps. It lost: unfinished work would sit on Brigade's
  `master` in front of Brigade's releases, as the first build did, and Tally could reach into Brigade's
  internals instead of using what any team can use.
- **The model estimates what it spent.** It lost: a model cannot see its own usage. In the measured sessions 99
  percent of the tokens were cache reads, which the model never sees.

## Evidence

The review of 2026-11-27 named in the Context, and Brigade's ADR 0040.

## Consequences

- Tally needs its own package for each harness it supports, and its own releases.
- A team sees no total on Brigade's board until Tally shares one. How it shares is not decided: the plan's
  section "The owner's to decide" has the choices.
- Revisit rule 2 when a team needs totals on the board that the `brigade` command line cannot carry. The
  smallest answer then is one number on a work item that anything can add to, and that is a change to Brigade,
  which needs the owner.

## References

Work item 538 on the Brigade Board; work item 537 and ADR 0040 of `appshapes/brigade`;
[the plan](../../.context/plans/tally-plan.md); [the rules](../agent/repository/invariants.md).
