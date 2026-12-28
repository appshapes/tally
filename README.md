# Tally

Time and tokens for each work item, counted from your own coding sessions. Tally is a plugin that stands beside
[Brigade](https://github.com/appshapes/brigade): a team installs it if it wants it, and a team that does not
install it has none of it.

**Status: released, for Claude Code on macOS and Linux.** [Install](#install) has the two commands, and
[the changelog](CHANGELOG.md) says what each release holds. [The execution log](.context/plans/tally-execution-log.md)
says how each step of the plan was built and checked. Each release, and every later step, waits for the
owner's word.

- What Tally is, and why it is not part of Brigade:
  [the first decision](docs/decisions/0001-keep-time-and-tokens-per-work-item-in-a-plugin-beside-brigade.md).
- What it must never do: [the rules](docs/agent/repository/invariants.md).
- How it is built, step by step: [the plan](.context/plans/tally-plan.md).
- An agent starts at [CLAUDE.md](CLAUDE.md), or at [AGENTS.md](AGENTS.md) in a harness that reads no imports.

## Install

A member installs Tally from this repository's own marketplace.

In a terminal, on macOS or Linux:

```sh
claude plugin marketplace add appshapes/tally
claude plugin install tally@tally
```

Then start a new Claude Code session. A session that runs already does not have the plugin.

- **What you get.** The plugin's files of the last release, and nothing that this repository holds since.
- **What the launcher fetches, and from where.** The plugin has no binary in it. Its launcher, a small `sh`
  script, fetches the release's binary for your machine from this repository's releases on GitHub, with
  `curl`: one file, for `arm64` or `amd64`. It makes that one download for each version, and one more only
  after a fetch that did not put the binary in its place. In a download, `curl` follows GitHub's answer to
  a second address.
- **When the file is checked.** The launcher checks the file when it fetches it, with `shasum` or
  `sha256sum`, against the checksums that the plugin holds, and keeps only a file that matches. A binary
  that is in its place already runs with no second check.
- **What goes out, and what does not.** The download's address names the release's version, your machine's
  system and its processor type. `curl` sends its own name and version. GitHub sees your machine's network
  address, as for each download. Nothing of a session goes out, no count, and no name of a member or of a
  work item.
- **The first session after an install or an update** fetches the binary at its start, in the background,
  and does not wait for it. It counts from the first prompt that comes when the binary is there: that is its
  first prompt, but for a fetch that is slower than the member.
- **What it needs.** macOS or Linux, Claude Code, `curl`, which a plain Linux may not have, and `shasum` or
  `sha256sum`. Windows has no Tally. Brigade is not needed: without it, a work item is only a number, and a
  report has no groups by roadmap item or by tag.
- **To see that it runs.** In a new session, type `! tally version`: it prints `tally` and the version.
  When Tally does not run, the command prints one line that begins `tally: ` and says why.
- **When Claude Code asks you to allow a `tally` command**, you can allow them all (`Bash(tally *)`), so
  that no `tally` command waits for you.
- **To update:** `claude plugin marketplace update tally`, then `claude plugin update tally@tally`, then a
  new session. An update comes with a release, and with nothing else.
- **To remove it:** `claude plugin uninstall tally@tally`, then `claude plugin marketplace remove tally`.
  The binary of each version that was installed stays in `~/.local/state/tally/bin`, in a directory of its
  own, until you remove it. What Tally counted stays in `~/.local/state/tally/` also.

Three limits that a member meets:

- **A checkout that is not joined to its team** gets no answer from Brigade. The sums of its sessions then
  have no id of a work item, and a report adds them by number alone.
- **The groups need a session.** `tally report --by roadmap` and `--by tag` read the board of the session's
  team. Outside a session they print the rows with no groups, and say so.
- **Not every session has a total of Claude Code's own.** A session has none while it runs, when it ended
  with no record, and when Tally did not count it from its start. A report says how many have none.

## Use it from a checkout of this repository

A developer uses Tally from a checkout, in Claude Code on macOS or Linux, with Go on the machine:

```sh
make plugin-dev
```

This builds `bin/tally`, points the plugin's launcher at it, and starts Claude Code with the plugin of the
checkout. `make dev-on` does the first two alone, for a session that is started another way, and
`make dev-off` takes the pointer away again.

## Use it

A session with Tally counts its turns by itself, and its model runs the first four of these commands when it
takes a work item or stops work on one; a member can type each of them too:

```text
tally on 346 349        this session works on 346 and 349 from now on
tally off 346           it no longer works on 346
tally                   what this session works on, and what it has added to each
tally report            every work item this machine has added to: time and tokens
tally report --by tag   the same in groups: `--by roadmap`, `--by tag` (both with the board's counts) or `--by model`
tally report --page     writes a page for the browser and prints its path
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

`tally report --page` writes one HTML file, `~/.local/state/tally/report.html`. Open it in a browser. It shows
your machine's tokens, a table by model, Claude Code's own cost, how much of your subscription's limits is used,
and the tokens of the last 24 hours and of the last 30 days. It has the numbers of the moment when the command
ran, and it loads nothing from the network. The cost is the figure that Claude Code states for whole sessions.
Tally works out no cost. Tokens that were counted before Tally kept hours are in the totals and in no hour, and
the page says how many they are.

The page shows two limits of your Claude Code subscription: the one of five hours and the one of the week. The
percentages are Claude Code's own, from the last time that one of your sessions reported a change, and the page
says when that was. When a limit has started again since, the page says so and shows no percentage. The week for one
model and the monthly spend are not there, because Claude Code does not give them to a plugin: type `/usage` in a
session to see them. An older Claude Code may not run the part of the
plugin that gets them. In our tests, which were not signed in, 2.1.250 did not run it and 2.1.286 did.

When Claude Code asks you to allow a `tally` command, you can allow them all (`Bash(tally *)`), so that no
`tally` command waits for you. What Tally counts stays on your machine, in `~/.local/state/tally/`.
