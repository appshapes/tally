# E6. Where a plugin can read a member's subscription limits

Work item 546. Run on 2026-12-28 by Frank's session `frank-tally-worker`, before a step was written. A
subscription to a coding harness has limits: so much use in five hours, in a week, in a month. This asks where a
plugin inside a session can read how much of each limit is used, without the harness's sign-in file, and whether
the figures are those that the harness itself shows.

- **On:** macOS; Claude Code 2.1.358 with Haiku 5.5; Codex CLI 0.180.0; Grok Build 1.0.121. Each was signed in
  to a member's subscription.
- **Claude Code:** two terminal sessions and a headless one, of one turn each, with a probe plugin that has every
  candidate source. The driver is
  [`run.py`](../../scripts/experiments/E6-where-subscription-limits-can-be-read/run.py). The older versions
  2.1.200, 2.1.250, 2.1.286 and 2.1.287 ran the same probe by hand, not signed in, each with an empty configuration
directory of its own. In every run the outer session's `CLAUDE*` variables were taken out: one of them,
`CLAUDE_CODE_ENABLE_FUNCTION_HOOKS`, can turn modules on.
- **Codex CLI and Grok Build:** by hand.
- The figures are a member's own, so this page says only whether they were equal.

A **hooks module** is a JavaScript or TypeScript file of a plugin that Claude Code loads and calls at its own
events. `hooks/hooks.json` names it under `modules`, beside the command hooks. Claude Code calls such a plugin a
"mod".

## The answers for Claude Code

| # | Source | Session (5 hours) | Week | Week for one model | Monthly spend | What it needs |
| --- | --- | --- | --- | --- | --- | --- |
| 1 | The input of a command hook (of the four that ran) | no | no | no | no | |
| 2 | A hook's environment variables | no | no | no | no | |
| 3 | The session's transcript | no | no | no | no | See row 7. |
| 4 | The input of a member's status line, `rate_limits` | yes | yes | no | no | The member's own setting. |
| 5 | A `statusLine` in the plugin's `settings.json` | never ran | | | | |
| 6 | **A hooks module: `$.session.usage()` and the event `session.measure`, `rateLimits`** | **yes** | **yes** | no | no | No setting of the member's. |
| 7 | `claude -p /usage` | yes | yes | yes | yes | Starts Claude Code once more. Its transcript has the figures in a record, `usageReport`. |
| 8 | A module that runs the command `usage` | yes | yes | yes | not in the text | The answer is a text for a person. In a terminal the command is a screen, so a member would probably see it open (not measured). |

- **The figures are the harness's.** In the terminal session, the module's newest percentages and reset times were
  those of the status line. The `/usage` screen of the same minute had the same week, and one point more for the
  five hours. Assumption: the screen asks the vendor when it opens. The types say that the other two have what the
  last answer to a call reported.
- **When a module has them.** Not at the session's start: the list is empty until the first answer. After a turn
  the event `session.measure` had them, in the terminal and headless. The types say that it also comes when a
  limit moves by a whole point.
- **A limit in a module** has `kind` (`five_hour`, `seven_day`), `percentUsed` (0 to 100) and `resetsAt` (ISO 8601).
- **An older Claude Code ignores the module, and the plugin's command hooks go on.** The module ran on 2.1.286 and
  2.1.287, and not on 2.1.200 and 2.1.250. The changelog names modules first at
  2.1.287. The log of 2.1.250 says
that a "rollout flag" (`tengu_plugin_hooks_modules`) is off,
  "from the default (a cold GrowthBook cache, no payload yet)". So a signed-in 2.1.250 may differ: not measured. Assumption: the vendor can turn
modules on and off with it.

## The answers for Codex CLI and Grok Build

| Harness | Source | What it gave |
| --- | --- | --- |
| Codex CLI | The session's file, which a `Stop` hook gets as `transcript_path` | **The week.** Its `token_count` records have `rate_limits`, with `used_percent`, `window_minutes` (10080) and `resets_at`. The percentage and the time were those of Codex's `/status` screen. |
| Grok Build | The session's files, 20 sessions | No member whose name says a limit. |
| Grok Build | The status line | No limit. Grok's own guide says that its input has none. |
| Grok Build | `grok usage --json`, the command that its guide names for this | "can't show your plan's usage here yet. Run /usage inside grok instead." The guide says that it answers only where Grok's background service runs the session. |

## What follows for Tally

- For Claude Code, a hooks module in Tally's plugin gives the session and the week. It asks nothing of the
  member, reads no sign-in file and calls no address.
- The week for one model and the monthly spend have no source that fits: rows 7 and 8 start a program or a command
  that the member did not ask for. A page has to say that they are missing.
- With an older Claude Code there are no limits, and Tally counts as before.
- A limit is the account's and not the session's: the newest figure of any session is the one that holds.
- Codex CLI's week can be read by a hook when Tally counts Codex sessions, which is step 7 of the plan's later steps.

## Not measured

A signed-in session with an installed plugin: the probe came with `--plugin-dir`. (Step 17's live check later saw
an installed plugin's module load and get the event, in a session that was not signed in.) The first version whose
module has the limits. A member with an API key, or behind a gateway: the documentation says that they have no such
limits, or a spend limit. The hooks
`PreToolUse`, `SubagentStop` and `Notification`, which did not run, and `StopFailure`, which the probe did not have. A limit that starts again while a session is idle. Two accounts on one machine. A Codex limit of five hours:
none was seen. Linux. None of the interfaces but
the status line is in the pages of Claude Code's documentation that were read, so each can change with any
release.

## The form that Tally can use

One more headless run on the same day had a module that hears `session.measure` alone. When `changed` had
`rateLimits`, it started the plugin's own `bin/tally hook Limits` with the list on stdin. The program got the two
limits and nothing else, one time for the turn. It had Claude Code's own environment. The types say that a module
can add variables to it, and they name no way to leave one out.
