# Gates: what runs before a push

- **The gate is `make check`**, and `make push` runs it. Today it holds that the rule files, the plan and the
  decisions are in place and that no file holds a conflict marker. It grows with the code: the commit that
  adds the first code adds its build, its tests and its lint to `make check`, so one target is always the
  whole gate.
- **CI.** There is none until there is code. The commit that adds the first code adds `.github/workflows/ci.yml`,
  which runs `make check`. Its job names then go into a ruleset on `master` that requires them, in the same
  piece of work; that ruleset is the owner's to set.
- **GitHub's rules on this repository**, set on 2026-11-27: `master` cannot be force-pushed or deleted
  (ruleset `protect-master`); a tag `v*` cannot be changed or deleted (ruleset `protect-release-tags`); rebase
  merging is off.
- **A release** is the owner's to call. Never tag by hand.
