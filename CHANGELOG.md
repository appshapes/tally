# Changelog

A section opens with who must act: what each of the three has to do when the release reaches them, or
`nothing`.

## [Unreleased]

Nothing yet.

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
