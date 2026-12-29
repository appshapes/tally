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
  workflow is a rehearsal and publishes nothing. After its last step the command prints the board's step
  (the bullet "A release is written on the board" below).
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
    a refusal, which changed nothing: mend what it names, and run `make release-pin`. A stop prints no
    board's step. When the line of `release-pin` says that the marketplace is at `<v>`, or after that
    `git push`, the release is done: once the tree is clean and `master` is origin's,
    `make release-pin version=<v> work_item=<n>` once more changes nothing and prints the step.
- **A release is written on the board** ([ADR 0009](../../decisions/0009-close-finished-work-with-a-release.md),
  [ADR 0012](../../decisions/0012-keep-the-next-release-on-the-board.md); the rules are in
  [conventions.md](conventions.md)). `make release` prints this step after its last line, and
  so does `make release-pin` by itself. Neither runs any of it, and no script of a release needs `brigade`.
  Whoever cut the release does it by hand, one command at a time, once the marketplace is at the release
  and the release's own work item is in Done. That work item's landing comment names this step as what is
  still open: the board publishes no release while a work item that names it is not done, so the step
  cannot come before the move to Done.

  ```sh
  brigade release Tally                           # the releases the board has, with the one to come
  brigade release rename Tally <to come> <v>      # when <v> is not there, and <to come> never came out
  brigade release add Tally <v>                   # when <v> is not there, and none is to come
  brigade release show Tally <v>                  # the work items that it has already
  brigade work-item list --list done --tag tally  # the work items in Done
  brigade work-item show <n>                      # each one's landing comment
  git merge-base --is-ancestor <commit> v<v> && echo in   # is its commit in the release's tag?
  brigade work-item release <n> Tally <v>         # each one it carries and does not have yet, its own too
  brigade work-item release <n> Tally <v> --not   # before `publish`: each one it has that is not in the tag
  brigade release publish Tally <v>               # it is out
  brigade release add Tally <next>                # the release to come, unless one is to come already
  brigade work-item release <n> Tally <next>      # each one in Done whose work ships and is not in the tag
  brigade work-item close <n> done                # each one whose landing comment says that nothing ships
  brigade roadmap --project Tally                 # the roadmap items: look at each one under `to settle`
  brigade work-item show <roadmap item>           # how each work item under it stands, and when it is reached
  brigade work-item close <roadmap item> done     # when all work under it is closed or out (the fourth note)
  brigade release show Tally <v>                  # read it back: out since when, and what it carried
  ```

  - *The order matters.* `publish` is refused (`unfinished`) while a work item that names the release is not
    done: finish it, or take it out with `--unfinished none`. It goes into a release again when it lands
    again. Naming a work item for a release that is not on the board yet is refused too, and for one that is
    out.
  - *What a release carries.* "The next release" in a landing comment can be a later one than this: work
    that landed after the tag is not in it, and stays in Done for the release after. A landing puts its work
    item into the release to come, so most of them are there before the cut, and the tag decides which of
    them stay. A cut that takes another number renames the release to come, so the board has the number that
    holds, and a landing comment can have the one before. A landing comment from before 2026-12-27 does not
    say what ships: read what the work item changed.
  - *What the release carried leaves the lists by itself*, and nobody closes it. A work item that was
    forgotten goes in afterwards with `brigade release carried Tally <v> <n>`. A second `publish` carries
    nothing more. One that did not come out in it takes three commands, or it never leaves the lists:
    `brigade release carried Tally <v> <n> --not`, `brigade work-item release <n> Tally <v> --not`, and
    `brigade work-item release <n> Tally <next>`.
  - *A roadmap item is judged from its own page.* `brigade roadmap` counts a work item in Done as done, so
    its count is not the test. `brigade work-item show <roadmap item>` prints each work item under it with
    its list, and the word after the comma tells: `done` or `dropped` has ended, also with
    `out in Tally <v>` behind it. Anything else has not ended, such as `(Done)` with no word after it, and
    holds the roadmap item open. The board would close it all the same and say nothing. Before the close,
    read when the roadmap item says it is reached against the work items under it:
    [conventions.md](conventions.md) says what follows when a part of it has no work item.
  - *The board's questions.* These commands usually print several questions about requirements. The close of a
    roadmap item asks about every requirement that it serves. A command prints only its first eight
    questions: `brigade project show Tally` has them all, with the words `in doubt since` or `nobody has said
    whether it holds`. They are the owner's ([conventions.md](conventions.md), "The project Tally"), and in a
    release they go in one message after the last close. The commands that write an answer down are
    `brigade requirement mark Tally <label> <answer>` for a `to say:` or an `in doubt:`, and
    `brigade release confirm Tally <v> <label>` for a yes to what was said ahead of the release.
  - *A release that is not out.* A release whose `release.yml` failed is not published: nothing of it is
    written on the board. The number of its tag never comes out: rename the release to come to the next version
    at once. A release that came out and was forgotten here gets its whole step later, before the next
    cut's step, which would rename it and so lose it. Its `publish` line names the day:
    `brigade release publish Tally <v> --published <YYYY-MM-DD>`.
  - *Never run this step to try it.* Its first real run was for the release 0.1.0, on 2026-12-27, and each
    command of the block above did what this bullet says. The lines for the release to come are newer (work
    item 697): in the step of 0.1.1, on 2026-12-28, `release add <next>` had its first run in a release.
    `rename`, `--not` and the line that puts a work item into `<next>` were not needed, and had no run in a
    release yet. Where a later run shows it wrong, correct it.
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
