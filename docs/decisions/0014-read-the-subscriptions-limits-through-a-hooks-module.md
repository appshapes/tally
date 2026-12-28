# 0014. Read the subscription's limits through a hooks module, and show them on the usage page

- **Status:** Accepted
- **Date:** 2026-12-28

## Context

A member's subscription to Claude Code has limits: so much use in five hours and in a week. Claude Code shows them
on its `/usage` screen. Work item 546 asks that Tally shows them too, equal to what Claude Code shows, and never
with the member's sign-in file.

Experiment E6 measured where a plugin can read them. No input of a command hook that ran, no variable and no
transcript of an ordinary session has them. One source asks nothing of the member: a **hooks module**, a
JavaScript file in the plugin that Claude Code calls at its own events. It gets the limit of five hours and the
one of the week. It does not get the week for one model or the monthly spend.

Tally's rules in `invariants.md` did not permit this. They said what Tally reads, when it runs and what it keeps,
and none of these had room for a limit. Frank, the owner, ruled on 2026-12-28.

## Decision

Tally's plugin gets one hooks module, `plugin/hooks/limits.js`.

- **What it does.** At Claude Code's event `session.measure` it takes the limits that changed since the event
  before. It starts Tally's own launcher with them, as `tally hook Limits`. It takes nothing else from the event.
- **What Tally keeps.** One private file, `limits.json`, with the newest value of each of the two limits: the
  percentage used, when the limit starts again, and when Tally got it. There is no history.
- **Where it shows.** On the page of `tally report --page`, and in no other report. The page says that the figures are
  Claude Code's, and which limits are missing. A limit whose reset time is past shows no percentage.
- **The rules.** Five rules of `invariants.md` get the words that Frank read before the build.

Point 49 of the plan has each rule.

## Alternatives considered

- **A Tally command in each member's own status line.** The status line gets the same figures. Each member would
  have to change a setting, and a member can have a status line already. Frank did not choose it.
- **No limits.** Frank did not choose it.
- **`claude -p /usage`, or the command `usage` from the module.** Both give more limits. The first starts Claude Code
  once more, and the second probably opens a screen in front of the member. Both lost.
- **A history of the limits.** Frank did not choose it: the rule keeps sums and newest values.
- **Lines in `tally report` too.** Frank did not choose it.
- **Hand on every limit of each event.** An idle session can then write its old figure over a newer one of another
  session. It lost.
- **An allow-listed environment for the module's call.** Claude Code lets a module add a variable and not leave one
  out. `/usr/bin/env -i` in front of the launcher would do it, with one more program for each call. A command
  hook gives the launcher Claude Code's environment too, so nothing is gained. It lost.

## Evidence

Experiment [E6](../experiments/E6-where-subscription-limits-can-be-read.md), and the live checks of 2026-12-28 with the
built binary on Claude Code 2.1.358 with Haiku 5.5:

- `scripts/experiments/step-17-live-checks/live.py`: after one turn in a terminal, and after one headless turn,
  `limits.json` had both limits, and the page showed them. In the terminal the percentages and the reset times were
  those of the status line. The `/usage` screen had the same reset times. Its percentages were the same in one run,
  and one point higher in the other: E6 has an assumption why.
- By hand: a plugin installed from a marketplace had its module loaded, and the module got the event. That session was not
  signed in, so it had no limit.
- By hand: with Claude Code 2.1.200, Tally's five hooks ran in a session with a subagent, its calls were counted, and
  no limit came. That session was not signed in: a stand-in for the vendor's server on the same machine answered it.

## Consequences

- A member sees on one page how much of the two limits is used, with no setting to make.
- Code of Tally now runs inside Claude Code itself, and it can run in an idle session when a limit changes.
- With an older Claude Code there are no limits, and Tally counts as before. E6 saw modules run on
  2.1.286 and not on 2.1.250, in sessions that were not signed in.
- The pages of Claude Code's documentation that were read do not describe the module's interface. When it
  changes, no limits come, and the counting is as before.
- With two accounts on one machine, the page shows the account that reported a limit last.
- A limit that did not reach Tally is not handed on again until it changes, or until another session reports it.

## References

- Work item 546 on the Brigade Board, with Frank's decisions fcd677a2, 5efd2657, e40d32c7, bc16703f and 33890613.
- The plan, `.context/plans/tally-plan.md`: section 4, point 49; section 8, point 16; Step 17.
- `docs/agent/repository/invariants.md`.
- `plugin/hooks/limits.js`, `cmd/tally/hook.go`, `cmd/tally/page.go` and `internal/state/limits.go`.
