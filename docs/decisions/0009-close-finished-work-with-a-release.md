# 0009. Close finished work with a release, and write the release on the board

- **Status:** Accepted; superseded in part by 0012
- **Date:** 2026-12-27
- **Supersedes:** none

## Context

Until this ADR Tally's rule was one sentence of the conventions rule file: "Closing a work item is the
owner's." The plan names closing among what is the owner's alone (its section 1, point 3). Nothing said when
the owner would close, so finished work stayed on the lists: work item 542 has been in Done since 2026-11-30,
and work item 595 since 2026-12-24.

On 2026-12-27 the owner had a project made for Tally on the team's Brigade Board, after the one for Telder.
The project holds what Tally must do as requirements (`R1` to `R40`), a mark on each that says whether it
holds, the releases, and the roadmap. The board can say which finished work a release carried, and that work
then leaves the lists with no close.

The owner was asked the same day whether Tally takes the two rules on closing that the owner had given Telder
earlier that day, and who builds the repository's side. The rules as they were put: "a release closes the Done
work it carried and the Done work that ships nothing, and a roadmap item with nothing left closes at a
release." The owner chose them, written as an ADR, and that the advisor session of Tally builds the work
(decision fbc4ebf7 on work item 659). The choices turned down were to have a worker session build it, and to
keep every close the owner's.

Two facts weighed. A Tally release is a tag that `make release` pushes from a developer's machine, a workflow
publishes it, and the script's last line moves the marketplace: a workflow's runner has no board. And which
work a release carries is written in words, in each work item's landing comment.

## Decision

1. **A finished work item moves to Done and stays open there until a release of Tally.** Its landing comment
   says in words what ships: that a release carries its work, the one it went out in or the next, or that
   nothing ships. Work ships when it changes what a member's install gets: a file under `plugin/`, or the
   program and its build.
2. **Whoever cuts a release writes it on the board** once the marketplace is at it: the release, the finished
   work it carried, and that it is out. It carried only work that is in its tag. That work leaves the lists
   with it.
   The finished work that ships nothing is closed then too. Work that also waits on another repository's
   release stays.
3. **A roadmap item is closed at a release** when nothing of it is left on the lists and every work item under
   it is closed or went out with a release. Every part of a goal has a work item under its roadmap item. When
   a part has none, the owner is told and the roadmap item stays open until the owner has answered.
4. **Outside a release, closing is the owner's word**, for a work item and for a roadmap item.
5. **What holds is the owner's to say.** A session marks and confirms no requirement of its own accord, not
   even when the work for it is done or its release is out. Every question that the board asks about a
   requirement goes to the owner as it stands. When the owner has answered, a session writes that answer on
   the board as the owner's. No release waits for one.
6. **The release's scripts print the board's step at their end and run none of it.** They need no board and
   no `brigade`. A release that ends in a stop prints no step.

The rule is in [the conventions rule file](../agent/repository/conventions.md). The commands and their order
are in [the gates rule file](../agent/repository/gates.md), "A release is written on the board".

## Alternatives considered

- **Leave every close to the owner**, the rule until 2026-12-27. Turned down by the owner. Finished work
  waits on the lists for a word that nothing asks for.
- **Close a work item when it moves to Done.** The owner judged for Brigade on 2026-12-13 that Done has a use
  of its own: it shows what is finished and waits for a release (Brigade's ADR 0046).
- **Have the release script run the board's step.** It would have to judge from a landing comment what the
  release carries, and a wrong close is quiet. It would also need `brigade` on the machine and a session of
  the team, which a release does not need, and the release's own work item is not in Done when the
  script ends, over which the board refuses to publish.
- **Have the release workflow run it.** The runner has no board, and giving it one would put a member's
  credential there.
- **Print the step from `make release` alone.** `make release-pin` is the release's last line by itself, for
  a release that stopped before it. A release that ends that way would then never print the step. So both
  print it, and a release prints it one time: `scripts/release.sh` tells `scripts/release-pin.sh` that it
  prints the step itself.
- **Print the step at a stop that leaves the marketplace moved.** `release-pin` can stop after its commit
  came to origin: a signal, or a push that failed after origin took it. Members then get the release, and no
  script printed the step. A stop prints one line, from a function that ignores further signals, and in a
  release both scripts stop there: each would have to learn the case. The gates rule file says in its place
  to run `make release-pin` once more, which then changes nothing and prints the step.
- **Keep the close of a roadmap item the owner's word.** A goal with one work item under it could close
  before the goal is reached. The owner chose consistency with Telder and Brigade. The condition in point 3
  answers the reason for it, and a close can be undone with `brigade work-item reopen`.
- **Name the release on the board when a work item lands.** The version is chosen when the release is cut, and
  the board refuses a release that it does not have. The landing comment says it in words in its place.
- **Repeat the commands in this ADR.** Its Decision never changes, and the board's commands do.

## Evidence

- None measured for Tally on the team's board: Tally has no release, and nothing of the step was run there
  in this work. Tally's first release is the first real run.
- The same step was run for real one time, for Telder's release 0.7.1 on 2026-12-27 (Telder's work item
  654). Telder's page of that day, corrected by that run, is the model for the commands and for what each is
  refused over (`docs/developer/release/cut-a-release.md` at commit 9abf07e of `appshapes/telder`).
- Each command that the scripts print, or that the two rule files name, was held against the usage line of
  its command (Brigade 0.67.0, 2026-12-27): `brigade release`, `brigade work-item`, `brigade roadmap`,
  `brigade requirement` and `brigade project`.
- `TestReleasePrintsTheBoardsStepAndRunsNoneOfIt` runs a release to its end, `make release-pin` by itself and
  a dry run, in one scratch repository: each prints the step one time, as its last lines or, in a dry run,
  before its own last line. A stand-in for `brigade` that fails and records every call is first on the PATH
  of every other test of a scratch repository, and none records a call.
- `TestReleaseWithNoBrigadeOnThePath` runs a release, `scripts/release-pin.sh` by itself and a dry run with
  no `brigade` on the PATH at all, and each comes to its end with the step. With one line that makes a
  script need `brigade`, the test fails.

## Consequences

- Done shows what is finished and not yet released, and the project's page says what each release carried.
- Work that ships nothing stays in Done until a release, however long that is. Tally has had no release: the
  work items 542, 595 and 659 stay in Done until the first one.
- A landing comment from before 2026-12-27 does not say what ships. Whoever cuts the first release reads what
  such a work item changed.
- The owner gets a message with the board's questions after nearly every release. Unanswered, they stay on
  the project's page.
- Whoever cuts a release reads the landing comments of the work in Done. No gate checks that the step was
  done: a release that skips it leaves the work for the next one.
- A goal closes only as well as its work items cover it, which a person or a session has to read. No gate
  checks it.
- The plan's section 1, point 3, named closing a work item among what is the owner's alone. Outside a release
  that holds; at a release this ADR takes its place.
- Revisit if releases are so rare that Done fills with work that ships nothing, or if the board learns to read
  which release carries a work item without a person. Correct the gates rule file where the first real run
  shows it wrong.

## References

- Work item 659 on the Brigade Board, with the owner's ruling (decision fbc4ebf7), and the project Tally
  there, with the owner's decisions of the same day on its page, its answers and its goals (160d2f03,
  831cd460 and a3d8a044).
- Telder's ADR 0002 and its work item 645, with the owner's two rulings for Telder (decisions 280a53ca and
  1fca80c6), in `docs/decisions/` of `github.com/appshapes/telder`.
- Brigade's ADR 0046 (a release closes the Done work items it carries) and ADR 0070 (keep a project's PRD on
  the board, apart from its roadmap), in `docs/decisions/` of `github.com/appshapes/brigade`.
- `scripts/release-lib.sh`, whose `board_step` prints the step; `scripts/release.sh` and
  `scripts/release-pin.sh`, which call it.
