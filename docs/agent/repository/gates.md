# Gates: what runs before a push

- **The gate is `make check`**, and `make push` runs it. It holds that the rule files, the plan and the decisions
  are in place and that no tracked file holds a conflict marker, it runs `sh -n` and `shellcheck -s sh` on the
  plugin's launcher and on the repository's own shell scripts, it runs `make checksums-check`, and it runs
  `go vet ./...` and `go test -race ./...`.
  Whatever a later step adds to build, test or lint goes into `make check`, so one target is always the whole
  gate.
- **CI** is `.github/workflows/ci.yml`: one job, `check`, which runs `make check`. A ruleset on `master` requires
  that job once it has been green; the owner or the owner's reviewing session sets it. A job that is added or
  renamed changes the ruleset in the same piece of work.
- **GitHub's rules on this repository**, set on 2026-11-27: `master` cannot be force-pushed or deleted
  (ruleset `protect-master`); a tag `v*` cannot be changed or deleted (ruleset `protect-release-tags`); rebase
  merging is off.
- **A release** is the owner's to call. Never tag by hand. Its steps are `make release version=<v>
  work_item=<n>` (`scripts/release.sh`), and `.github/workflows/release.yml` publishes for the tag that the
  script pushes. `DRY_RUN=1` builds in a copy of the tree and prints the other steps. Started by hand, the
  workflow is a rehearsal and publishes nothing.
- **The release's pins.** Never write `plugin/bin/VERSION`, the version of `plugin.json` or
  `plugin/bin/checksums.txt` by hand: `scripts/release.sh` writes the three. `make checksums-check` holds them
  to one release: at `0.0.0` the checksums file is empty; at a release it is the file of the tag `v<version>`,
  or, in the release's own commit before its tag, what a fresh `make cross` gives. A clone with no tags fails
  that check after a release: fetch them (`git fetch --tags origin`). CI's checkout fetches the whole history
  and the tags for that reason.
- **The release's build** is `make cross version=<v>`: four files in `dist/` and `dist/checksums.txt`. The
  bytes depend on the source and the version alone, so a change to the build's flags, or to the `go` line of
  `go.mod`, changes them: make such a change before a release's commit, never between a release's commit and
  its tag.
