# 0012. Keep the next release on the board, and put finished work into it

- **Status:** Accepted
- **Date:** 2026-12-27
- **Supersedes:** 0009 in part (that a release comes onto the board only when it is cut, and that a landed work
  item names its release in words alone)

## Context

The team's Brigade Board has a page for the project Tally. The page says which release is out and which comes
next, as "Released: … Next: …". The board knows the next release only when somebody enters it, and it knows what
that release is to carry only when somebody puts the work items into it.

ADR 0009 did neither. A release came onto the board when it was cut. Until then a finished work item stood in
Done, and its landing comment said "the next release" in words. So the page named no next release.

On 2026-12-27 Rjae, who owns Brigade and the team's board, decided for the repositories of `appshapes` that the
rule asks for both (decision d1e1e307 on the project Brigade): "Option 1, but the rule should exist for all
`appshapes` repos (except Muster, which is not going to be maintained)." Tally's owner is Frank (ADR 0010), so for
Tally the rule needed Frank's word. Frank gave it the same day: "Yes, do it now (Recommended)" (decision d443e306
on work item 697).

## Decision

1. **The next release always stands on the board as one to come.** Whoever cuts a release publishes it there and
   then adds the next one.
2. **It has the number that it is expected to take**: the next patch version, unless the owner has named another.
   The number is an expectation and calls no release. A cut that takes another number renames the release.
3. **A landing puts its work item into the release that carries the work**, when the work item goes to Done and
   not before. Work that ships nothing goes into none. Unfinished work whose commits a release happens to carry
   puts nothing on the board.
4. **The tag still decides what a release carried.** Before the release is published on the board, a work item
   whose work is not in the tag comes out of it, and goes into the next one.
5. **The release's scripts print the new lines with the board's step, and run none of them.** That stays as ADR
   0009 has it, and so does every other point of its decision.

## Alternatives considered

- **Keep ADR 0009 as it was.** It turned down naming the release when a work item lands, because the version is
  chosen at the cut and the board refuses a release that it does not have. Both reasons are answered: the release
  to come is on the board, and `brigade release rename` gives it another number. Frank turned this down.
- **Take the rule later.** Work item 672 was in Done already and waited for the next release. Frank turned this
  down.
- **Have the release script add the next release.** ADR 0009 says why no script of a release calls `brigade`:
  a release needs no board. Rjae's work item asks for the same: the script names the step and runs nothing new.
- **Have the script print the next number.** The script would compute a number that the owner can change. It
  prints `<next>`, and the conventions rule file says which number that is.

## Evidence

- On the team's board, with Brigade 0.67.0, on 2026-12-27: `brigade release add Tally 0.1.1` and
  `brigade work-item release 672 Tally 0.1.1` did what the rule needs. `brigade release Tally` then printed 0.1.1
  as not out, with one work item to go out. Work item 672, which is done, stayed in Done.
- `TestReleasePrintsTheBoardsStepAndRunsNoneOfIt` and `TestReleaseWithNoBrigadeOnThePath` hold the new lines, and
  that no script calls `brigade`.
- `brigade release rename` and `brigade work-item release --not` were read in Brigade's usage lines and were not
  run for Tally. They run for the first time at a cut that needs them.

## Consequences

- The project's page says what comes next and what it carries, with no reading of landing comments.
- Each landing of work that ships has one command more, and the board's step has six lines more. No gate checks
  that they were run.
- A landing comment can name a number that a cut then changes. The board has the number that holds.
- A work item that is opened again while it is in the release to come stops `brigade release publish`
  until it is finished or taken out. It goes into a release again when it lands again.
- Revisit if the release to come is often wrong on the board, or if the board learns by itself which release
  carries a work item.

## References

- Work item 697 on the Brigade Board, with Frank's decision d443e306, and Rjae's decision d1e1e307 on the project
  Brigade.
- [The conventions rule file](../agent/repository/conventions.md), "The board's releases are kept ahead", has the
  rule. [The gates rule file](../agent/repository/gates.md), "A release is written on the board", has the commands
  and their order.
- `scripts/release-lib.sh`, whose `board_step` prints the step.
