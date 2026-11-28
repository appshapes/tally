# Gates: what runs before a push

- **The gate is `make check`**, and `make push` runs it. It holds that the rule files, the plan and the decisions
  are in place and that no tracked file holds a conflict marker, it runs `sh -n` and `shellcheck -s sh` on the
  plugin's launcher, and it runs `go vet ./...` and `go test -race ./...`.
  Whatever a later step adds to build, test or lint goes into `make check`, so one target is always the whole
  gate.
- **CI** is `.github/workflows/ci.yml`: one job, `check`, which runs `make check`. A ruleset on `master` requires
  that job once it has been green; the owner or the owner's reviewing session sets it. A job that is added or
  renamed changes the ruleset in the same piece of work.
- **GitHub's rules on this repository**, set on 2026-11-27: `master` cannot be force-pushed or deleted
  (ruleset `protect-master`); a tag `v*` cannot be changed or deleted (ruleset `protect-release-tags`); rebase
  merging is off.
- **A release** is the owner's to call. Never tag by hand.
