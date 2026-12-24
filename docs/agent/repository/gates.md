# Gates: what runs before a push

- **The gate is `make check`**, and `make push` runs it. It holds that the rule files, the plan and the decisions
  are in place and that no tracked file holds a conflict marker, it runs `sh -n` and `shellcheck -s sh` on the
  plugin's launcher and on the repository's own shell scripts, it runs `make checksums-check`, and it runs
  `go vet ./...` and `go test -race ./...`.
  Whatever a later step adds to build, test or lint goes into `make check`, so one target is always the whole
  gate.
- **The gate passes wherever it runs**, inside a coding session too (work item 595). A test that gives a
  program a PATH of its own, with nothing of the caller's PATH behind it, takes each tool it puts there or
  stands in for from the system's folders (`realTool` in `cmd/tally/launcher_test.go`), and from the PATH of
  whoever runs the tests only where those folders hold none: a session's PATH can have a stand-in of its own
  first, as Claude Code's has before `rm`, and a stand-in cannot find the tool behind it on a PATH of one
  directory. A test that keeps the caller's whole PATH behind its stand-ins, as the release's tests do, may
  take the tool from it. `go test` gives each package 20 minutes (`go_test_timeout` in the Makefile), because a
  machine that several sessions load at once took more than Go's ten for what CI does in three. A test that
  hangs is ended by `go test`, which names it, never by a job's limit: CI passes `go_test_timeout=8m`, and its
  job's limit stays above that, with the sum in a comment beside it.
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
- **A release stands on a green run.** The script reads `ci.yml`'s run on the commit it starts from, and
  on the release commit before it tags; it waits for a run in progress, and stops over a red run or none.
  The workflow asks again for the tag's commit. Nothing lets a release go on over a red run.
- **A release that stopped** prints a line that begins `release: STOPPED` and says which stop it is. There
  are three main stops, and each has its way on.
  - *The run on the release commit is red, and no tag is made.* For a test that fails now and then: run the
    job again, then the same command again. For a fault: take the release commit back with `git revert` and
    `make push`, mend the fault, and release again under the same version.
  - *The tag is pushed and `release.yml` failed.* Nothing is published, and the marketplace is not moved:
    members stay where they were. The tag stays, because a release tag is never changed or deleted. The next
    try is the next version.
  - *The release is published and `release-pin` stopped.* The line of `release-pin` comes before the
    release's own line. When it begins `release-pin: STOPPED`, it says where the marketplace is and what
    comes next: `make release-pin version=<v> work_item=<n>`, the release's last step by itself, or a
    `git push` of a marketplace commit that is made and that origin does not have. Any other line of it is
    a refusal, which changed nothing: mend what it names, and run `make release-pin`.
- **The marketplace file**, `.claude-plugin/marketplace.json`, names the commit of the last release: a
  member's install takes the plugin's files from that commit (ADR 0007). Never write it by hand: only the
  release's last step writes it, with `scripts/marketplace.sh`. `make checksums-check` holds it to that
  script's form and to the commit of a release's tag. A line that begins `behind:` is no failure: it is the
  state between a release's tag and its last step.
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
