# Invariants: what Tally is, what it reads, what it never does

The first seven are the owner's rules of 2026-11-27 ([ADR 0001](../../decisions/0001-keep-time-and-tokens-per-work-item-in-a-plugin-beside-brigade.md)).
The words of the second are of [ADR 0007](../../decisions/0007-release-through-a-marketplace-that-pins-the-plugin-to-the-releases-commit.md),
the words of the seventh are of [ADR 0008](../../decisions/0008-say-in-the-rule-on-sharing-what-the-launcher-downloads.md),
the sentence on clock hours in the fourth is of [ADR 0013](../../decisions/0013-write-a-usage-page-with-tokens-by-hour-and-claude-codes-own-cost.md),
and the sentences on the subscription's limits are of [ADR 0014](../../decisions/0014-read-the-subscriptions-limits-through-a-hooks-module.md).
A change to any rule here is the owner's alone: [conventions.md](conventions.md) says who the owner is, and
who it was on 2026-11-27.

- **Tally is not Brigade.** It adds nothing to Brigade and changes no Brigade output: nothing of it shows in
  `brigade sessions`, on the board's page or in a Brigade skill. It calls the `brigade` command line as
  released, and it works without Brigade: a work item is then a number the session names.
- **A team that does not install it incurs nothing**, and an installed Tally runs only when a hook runs: no
  timer, no watcher, and no background process but one. When the hook of a session's start runs and the
  release's binary is not yet on the machine, the launcher fetches it in the background. Once the binary is
  there, nothing of Tally runs in the background. An idle session runs none of its code, but for that one
  fetch, and for the hand-over of a limit of the member's subscription that changed.
- **A session can work on several work items at once.**
- **It keeps numbers that are added to.** For each work item, the time spent and the tokens are sums. No start
  time, no stop time and no span is kept. For each session, the tokens are also kept as sums by the clock hour
  of the call's record, and these name no work item. Of the limits of the member's subscription it keeps the
  newest value of each, with when it was read and when the limit starts again, and no earlier value. Idle time
  is not work: only the time of a turn counts.
- **It reads at the end of a turn**, never on a clock. The subscription's limits come when Claude Code reports that
  they changed.
- **No price table.** Tally reports tokens. It shows a cost only where the harness itself states one, and says
  whose figure it is.
- **Tally shares nothing with the team.** It writes only in its own data directory, and it sends nothing of a
  session anywhere. Its launcher makes one download of the release's binary from GitHub;
  [the README](../../../README.md) says what that download shows.
- **It measures; the model does not estimate.** Every count of time and tokens comes from the harness's own
  records. A report may also show how many work items the board has, taken from `brigade` as released and
  marked as the board's. The session says which work items a turn was for, and nothing else.
- **What it reads.** The transcript that a hook was handed, and the subagent files of the same session beside
  it, each for that session's own counts and for no other's. A session's hooks and commands read its own.
  `tally report` reads an ended session's once more when it has grown. And the limits of the member's
  subscription: Claude Code hands an event to Tally's hooks module, and Tally takes nothing else from it. It keeps
  the limit of five hours and the one of the week. Never a harness's auth file, never
  `$CLAUDE_CONFIG_DIR/sessions/*.key`, never a transcript that no hook was handed. Never hardcode `~/.claude`:
  use `CLAUDE_CONFIG_DIR`, and `~/.claude` only when it is unset.
- **Its files are private.** Mode 0600 in a directory of mode 0700, written whole and atomically, no symlink
  followed, a size cap on everything it reads.
- **Secrets.** None in the repository, on a command line, in a log or on a work item.
- **A hook's stdout is the harness's.** Nothing is printed there but what the harness reads; diagnostics go to
  stderr. A hook never fails a turn: on an error it exits 0 and leaves the count for the next event.
- **Never spawn with a shell** in shipped code: an argument array, with an allow-listed environment. One
  exception: Tally's hooks module starts Tally's own launcher, and nothing else, with an argument array and Claude
  Code's whole environment, because Claude Code lets a module add a variable and not leave one out.
