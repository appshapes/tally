# Changelog

A section opens with who must act: what each of the three has to do when the release reaches them, or
`nothing`.

## [Unreleased]

Nothing yet.

## [0.1.1] - 2026-12-28

**Who must act**

- **Team Member:** nothing. A member who wants the update runs `claude plugin marketplace update tally`, then
  `claude plugin update tally@tally`, and starts a new session.
- **Team Admin:** nothing.
- **Project Owner:** nothing.

This release adds a usage page:

- **`tally report --page` writes a page for the browser and prints its path.** The page shows this machine's
  tokens, a table by model, Claude Code's own cost, how much of the subscription's limits is used, and the tokens
  of the last 24 hours and of the last 30 days.
- **Tally now keeps the tokens of each session by clock hour, and the cost that Claude Code states for the
  session.** Both stay on the member's machine. They begin with this release: the page says how many tokens are in
  no hour, and how many sessions have no cost.
- **Tally now keeps the newest value of two limits of a member's Claude Code subscription**: the one of five hours and
  the one of the week. Claude Code hands them to a hooks module, a small JavaScript file in the plugin, and Tally
  keeps them on the member's machine. An older Claude Code may not run the module: Tally then has no
  limits, and counts as before. In our tests, which were not signed in, 2.1.250 did not run it and 2.1.286 did.

It also corrects `tally report --by roadmap` for finished roadmap items:

- **A finished roadmap item has its block, with its title, its time and its work items.** Until now the block
  had no title. When the roadmap item was closed, there was no block, and the time on its work items stood in
  `under no roadmap item`.
- **Time that was counted on a finished roadmap item itself is no longer in `not on this board`.** It is in that
  roadmap item's block, and by tag in the block `roadmap items`.
- **The report by roadmap item takes longer.** Tally asks Brigade one time more for each finished roadmap item,
  about 0.2 seconds each. The other reports take as long as before.

## [0.1.0] - 2026-12-27

**Who must act**

- **Team Member:** nothing. A member who wants Tally installs it: [the README](README.md#install) has the two
  commands.
- **Team Admin:** nothing.
- **Project Owner:** nothing.

This is the first release. It holds:

- **The plugin `tally` for Claude Code**, on macOS and Linux. It counts the time and the tokens of each work
  item from a member's own sessions. Nothing of it runs by itself: it runs when a hook runs, or when the
  session's model or a member runs a `tally` command, with no timer, no watcher, and no background process
  but one. When the hook of a session's start runs and the release's binary is not yet on the machine, the
  launcher fetches it in the background. That download's address names the release's version, the machine's
  system and its processor type; `curl` sends its own name and version; and GitHub sees the machine's network
  address, as for each download. Nothing of a session goes out, no count, and no name of a member or of a
  work item.
- **The commands** `tally on`, `tally off`, `tally`, `tally report` and `tally version`. A report can
  group by roadmap item, tag or model. By roadmap item and by tag it also shows the board's counts of work
  items. `tally report` alone also shows Claude Code's own total, for the sessions that have one.
- **The launcher**, `plugin/bin/tally`. At a session's start, or at a member's first command, it fetches the
  release's binary for the machine, and checks it against the checksums in the plugin when it fetches it. It
  makes that one download for each version, and one more only after a fetch that did not put the binary in
  its place.
- **The release's binaries**: four files, for `darwin` and `linux`, `arm64` and `amd64`, with their
  checksums. A build of the same source and version gives the same bytes on each machine.
