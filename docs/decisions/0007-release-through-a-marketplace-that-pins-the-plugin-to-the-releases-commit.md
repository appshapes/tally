# 0007. Release Tally through a marketplace of its own that pins the plugin to the release's commit

- **Status:** Accepted
- **Date:** 2026-11-29
- **Supersedes:** none
- **Corrected:** 2026-11-29: four statements of this record said more than is true, or were wrong. The
  Decision section keeps its words, and this entry says what holds. "It makes that one request for each
  version": it is one download, in which `curl` follows GitHub's answer to a second address. "It sends no
  fact of the member or of a session": the download's address names the release's version, the machine's
  system and its processor type; `curl` sends its own name and version; and GitHub sees the machine's
  network address, as for each download. Nothing of a session goes out, no count, and no name of a member or
  of a work item. "It runs the file only when its SHA-256 is the one that `plugin/bin/checksums.txt` of the
  installed commit has for that name": the launcher checks the file when it fetches it; a binary that is in
  its place already runs with no second check, and a developer's binary runs with none. "A ruleset for the
  release tags" is not among the things that are still the owner's to do: the ruleset
  `protect-release-tags` is there since 2026-11-27, as `docs/agent/repository/gates.md` says.

## Context

Until this decision, Tally ran only from a checkout, with Go on the machine. Work item 542 asks for a release
that others can install. The owner ruled on four things for it on 2026-11-28, each asked by itself. The
question and the option that he chose are a comment on work item 542. His choices, in the words put to him:

- When it is built: "After 540 and 541". A member who installs Tally then reads numbers that say what they
  leave out.
- What the repository is at the first release: "Public at the first release". So the launcher fetches the
  binary with no sign-in. To make the repository public is the owner's own action.
- Whether Tally is listed in Brigade's marketplace: "Not listed". Tally has a marketplace of its own in its
  repository, and nothing in Brigade changes.
- When Tally runs on Windows: "When a Windows member asks". The first release says macOS and Linux.

Brigade's marketplace names its plugin by a relative path on the default branch. An install then takes the
plugin's files from the default branch as it stands at that moment, and only the binary from the release. On
2026-11-27 that gave installs of Brigade the skills of work that was not released. Experiment E5 measured
which ways an install of Claude Code has, and what each does.

One rule of `docs/agent/repository/invariants.md` said: "an installed Tally runs only when a hook runs: no
timer, no watcher, no background process." A launcher that never makes a session's start wait for the network
starts its one download in the background. So the rule and the launcher were at odds by the letter.

## Decision

**A release reaches a member through Tally's own marketplace, and the marketplace's entry is a pin.**
`.claude-plugin/marketplace.json` has the name `tally`, the owner `appshapes` and one plugin, `tally`. The
plugin's source is the directory `plugin` of this repository at one commit: the commit of the last release
(`"source": "git-subdir"`, the repository's `https` address, `"path": "plugin"`, and the commit's full sha).
A member adds the marketplace with no branch, `appshapes/tally`, and installs `tally@tally`. The install has
the files of that release, and nothing of what `master` holds since.

**Only the release's last step writes the file.** `scripts/marketplace.sh` has its form.
`scripts/release-pin.sh` writes it for the commit of the release's tag, after the release is published, and
pushes it: `make release` runs that as its line 6, and `make release-pin` runs it by itself. It never moves
the pin back to a release before. A commit cannot name itself, so the pin is written by a commit after the
release. Until that commit is on `master`, members
stay on the release before. `make checksums-check` holds the committed file to the script's form, byte for
byte, and to the commit of a release's tag.

**Every release changes the version** in `plugin/bin/VERSION` and in `plugin.json`: Claude Code finds an
update by the version, and not by the commit.

**The plugin has no binary in it. Its launcher fetches the release's binary and checks it.**
`plugin/bin/tally` is a POSIX `sh` script. It fetches one file, `tally_<version>_<os>_<arch>`, from this
repository's release `v<version>`, with `curl`, over `https` alone. It runs the file only when its SHA-256 is
the one that `plugin/bin/checksums.txt` of the installed commit has for that name. It makes that one request
for each version, and one more only after a fetch that did not put the binary in its place. It sends no fact
of the member or of a session.

**A cold start does not wait.** When the hook of a session's start runs and the binary is not on the machine,
the launcher starts the fetch in the background, with its three streams on `/dev/null`, and prints the start
line that the binary prints for a session that is on nothing. Every other hook on a cold cache prints nothing
and exits 0. A command on a cold cache fetches, and then runs. When the launcher cannot go on, a hook exits 0
with no output, and a command prints one line that begins `tally: `.

**The rule says what the launcher does.** In the commit of this record, the text of one bullet of
`invariants.md`, its two sentences, is replaced by these four sentences, word for word, and no other word of
that file changes: "**A team that does not install it incurs nothing**, and an installed Tally runs only when
a hook runs: no timer, no watcher, and no background process but one. When the hook of a session's start runs
and the release's binary is not yet on the machine, the launcher fetches it in the background. Once the
binary is there, nothing of Tally runs in the background. An idle session runs none of its code, but for that
one fetch."

The owner handed that one question to Frank's reviewing session. His words: "if this is in Brigade then go
with your recommendation, if this is in Tally then hand to Frank's session". It is in Tally. Frank decided it
on 2026-11-28: "Amend the sentence (Recommended)". Four comments of that day on work item 542 hold it: the
question and its three options (21:21 UTC), the owner's words (21:31 UTC), Frank's choice with the first words
(21:34 UTC), and the words as they are here (21:38 UTC). Every other change to a rule of `invariants.md` stays
the owner's alone.

**Not decided here.** The first release, the public repository and a ruleset for the release tags are the
owner's. A second question on a rule, about the words "sends nothing anywhere" in the bullet on sharing, was
put to the owner on 2026-11-28 (a comment of 21:41 UTC on work item 542) and has no answer. That bullet does
not change in this commit.

## Alternatives considered

- **An entry with a relative path, as Brigade's has.** A member's install then takes the plugin's files from
  the default branch, and gets work that is not released. It lost for that reason: it is the fault that this
  decision starts from.
- **A marketplace at a release branch**, which moves only at a release. It works (E5, answers 1 to 4). It asks
  each member to type the branch, and a member who leaves it out gets the default branch. It lost.
- **A listing in Brigade's marketplace.** Every Brigade member would see Tally, and Brigade's repository would
  change at each release of Tally. The owner ruled: "Not listed".
- **A binary in the plugin's files.** Four platforms' binaries in each commit of a release, or one platform
  alone. Brigade's launcher fetches a checked binary, and that way was taken.
- **For the rule's sentence**, the two options that lost. "No background download": the launcher fetches
  inside the hook of a session's start and gives up after a few seconds, so each session start waits on a slow
  connection. "Keep the words, build as planned": the rule then reads differently from what Tally does.

## Evidence

- **Experiment E5** (`docs/experiments/E5-how-an-install-takes-a-plugins-files.md`, 2026-11-28, Claude Code
  2.1.332, macOS). An entry of the kind `git-subdir` can pin the plugin to a commit of the marketplace's own
  repository, and the install then has that commit's files (answer 5). When the pin moves to a commit with a
  new version, an update takes that commit's files (answer 6). When the pin moves and the version is the
  same, nothing changes (answers 4 and 7). The commands need no signed-in Claude Code (answer 9).
- **The build is the same on each machine.** `make cross version=0.0.1` gave the same four checksums on
  macOS, in a Linux container, and on GitHub's runner (2026-11-29, the rehearsals of Step 5b and Step 5b.1:
  the workflow's runs 46289676992 and 46298869012).
- **The review of Step 5a** (2026-11-28) held the rule's new words against the built launcher: they say what
  it does. It also measured two things that a reader of the rule should know. Claude Code does not wait for
  the fetch. And the fetch can go on after its session has ended: a headless session's end does not stop it.
  So the one background process can run with no session of that member, for two minutes at most (the plan's
  section 3 and point 47, line 9).
- **A signal to the launcher in its download, or in the middle of its cleanup,** leaves no lock and no new
  file, in bash 3.2 and in dash (the plan's Step 5a.1, line 5, with its drivers under
  `scripts/experiments/step-5a-live-checks/`). Point 47's line 9 lists the limits that stay: among them, two
  short moments in which a signal still leaves the lock, for ten minutes.
- **Not measured**: an install from a public repository over `https`, which is the form of the file that a
  release writes; an update that Claude Code makes by itself at a session's start; an install with no
  network.

## Consequences

- A member gets a release's files and nothing else. A change on `master` reaches members with the next
  release.
- A release has one step more, after it is published: the commit that moves the pin. Between the tag and that
  commit, `make checksums-check` prints a line that begins `behind:` and passes.
- A release whose workflow failed publishes nothing, and its tag stays. The next try is the next version.
- A member needs `curl`, and a network at the first session after an install or an update.
- The binary of each version that was installed stays in `~/.local/state/tally/bin` until the member removes
  it.
- The rule now names one background process. A second one needs a new decision.
- What would make us look at this again: a Claude Code that refuses a `git-subdir` entry, or that finds an
  update by the commit; a member on Windows; a wish to install with no network.

## References

- Work item 542, with the owner's rulings of 2026-11-28 and the four comments on the rule's words.
- The plan, `.context/plans/tally-plan.md`: section 4, point 47; section 5, Steps 5a to 5c; section 8,
  point 8.
- `docs/agent/repository/invariants.md`, the bullet "A team that does not install it incurs nothing".
- `docs/agent/repository/gates.md`, the bullets on a release.
- `scripts/marketplace.sh`, `scripts/release-pin.sh`, `scripts/release.sh`, `scripts/checksums-check.sh`,
  `.github/workflows/release.yml`, `plugin/bin/tally`.
- Experiment E5, and Brigade's work items 537 and 543 for the fault that a relative entry gave.
