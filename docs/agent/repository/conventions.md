# Conventions: the owner, git, commits, work items, the plan, decisions

- **The owner of Tally is Frank**, since the word of Rjae, who was its owner until then: 2026-12-27, 18:08 UTC
  (decision a91eb758 on the project Tally; [ADR 0010](../../decisions/0010-make-frank-the-owner-of-tally.md)).
  "The owner" in these rule files, in the plan and in the decisions is Frank, whenever the sentence was
  written. It is Rjae only where a text tells what the owner ruled, said, did or was asked before that word,
  and what Rjae ruled stands until Frank changes it. A ruling that these rule files date before 2026-12-27
  is Rjae's, and so is the one of that day on work item 659. A session of Frank's asks Frank in its own
  conversation. Any other session asks on the work item, with
  `brigade decision --to <Frank's label> --card <work item>` and the question on stdin. The board's
  questions of one step, which go in one message (the bullet "The project Tally"), are one such question.
  Decision a91eb758 gives Frank's address beside Frank's name: on 2026-12-27 it was Frank's label on the
  roster. Frank's answer on the board closes the question. An answer that came another way is written down
  as Frank's word, with the answer on stdin: `brigade decision --close <id> --given-by <Frank's label>`.
  No decision on Tally goes to Rjae. What is not
  Tally's stays Rjae's: every other repository of `appshapes`, "current and future" in Rjae's words, with
  Brigade among them; the team's board and its server, but for Tally's project and work items there, which
  are Frank's; and the GitHub organization.
- **Branch and history.** Work on `master`. Merges only: never `git rebase`, never `git pull --rebase`, never a
  force-push. Integrate with `make pull` (`git pull --no-edit`). A merge conflict is the session's to resolve,
  in place: keep what both sides meant, run the gate, and name each file that conflicted and how it was
  resolved in the merge commit's message. Never `git merge --abort` to escape one.
- **Commit messages** are `<work item>: <Imperative summary>`, the number being the work item's on the team's
  Brigade Board. Commit and push with `make push message="<work item>: …"`, which refuses another form. It
  stages every change in the checkout: read `git status` first.
- **Work items.** Tally's work is on the Brigade Board of the team `appshapes`, with the tag `tally` and in
  the project Tally (the next bullet): `brigade work-item add --tag tally --project Tally`, the title on
  stdin, adds one in Wanting. Read and change a work item with `brigade work-item`. Start one with the
  Brigade package's `work-item-start` skill. To finish one, first remove its scratch, as the bullet on
  scratch below says, and keep from it what the comment has to show. Then write one comment that says where
  the work landed, how each done criterion was checked and what is still open, and that says in words what
  ships: that the release `<version>` carries the work, one that is out or the one to come, or that nothing
  ships. Then move it to Done, and after that put work that ships into its release (the bullet "The board's
  releases are kept ahead"). Done is not closed: a release closes it (the bullet on that below). Never put a
  secret, a credential or a customer's name on a work item.
- **The project Tally** on the board (work item 659) says what Tally must do: `brigade project show Tally`
  prints its requirements (`R1` and on), what is out of scope, and its roadmap. A new work item goes under
  the roadmap item it belongs to, where one fits (`brigade roadmap put <number> <roadmap item>`), and says
  which requirement it serves, where it serves one (`brigade work-item serves <number> Tally <label>`).
  **What holds is the owner's to say** (ADR 0009): a session marks and confirms no requirement of its own
  accord, not even as `still-so`. Every question that a `brigade` command prints about a requirement goes to
  the owner as it stands, whatever its form: a line that begins `to say:` or `in doubt:`, or what was said
  ahead of a release and is confirmed by nobody. So does the question whether a roadmap item has ended, when
  it comes outside a release. The questions of one step go in one message, and neither the work nor a
  release waits for the answers: the board keeps what nobody has answered. When the owner has answered, a
  session writes that answer down as the owner's, with the command that the board's question names. A change
  to what Tally does that a requirement's words no longer fit is said before the build starts, and the
  requirement changes only at the owner's word.
- **A release is written on the board, and closes the finished work** (the owner's ruling of 2026-12-27 on
  work item 659, ADR 0009). A work item stays open in Done until a release of Tally. Whoever cut the release
  then writes it on the board. The Done work that ships and whose commits are in the release's tag leaves the
  lists with it, the release's own work item among it. The Done work whose landing comment says that nothing
  ships is closed. Work ships when it changes what a member's install gets: a file under `plugin/`, or the
  program and its build. A work item that also carries another repository's tag, while part of its work waits
  on that repository's release, stays. A roadmap item of the project with nothing left on the lists is closed
  last, once every work item under it is closed or went out with a release. That rests on every part of a goal
  having a work item under its roadmap item: a session that sees a part with none says so to the owner, and
  leaves the roadmap item open until the owner has answered. The commands and their order are in
  [gates.md](gates.md), "A release is written on the board". Outside a release, closing is the owner's word.
- **The board's releases are kept ahead** (the owner's word of 2026-12-27, decision d443e306 on work item
  697, ADR 0012), so that the project's page says which release comes next and what it carries. Whoever cuts
  a release publishes it on the board and then adds the next one as one to come, under the number it is
  expected to take: the next patch version (`0.1.1` after `0.1.0`), unless the owner has named another. A cut
  that takes another number renames it. Neither calls a release: that stays the owner's. A landing puts its
  work item into the release that carries the work, `brigade work-item release <number> Tally <version>`,
  when the work item goes to Done and not before. Work that ships nothing goes into none, and unfinished
  work whose commits a release happens to carry puts nothing on the board. When no release is to come, the
  landing adds it (`brigade release add Tally <version>`). Three cases differ. The release's own work item
  goes in with the board's step, after a rename, and not at its landing. Work that a published release already
  carried goes in with `brigade release carried Tally <version> <number>`. Work that also waits on another
  repository's release goes into that release too, so that Tally's does not take it off the lists.
- **The plan** is `.context/plans/tally-plan.md`. Work it one step at a time, in its order. A step is finished
  when each of its done criteria was shown on the running thing, with the output in the work item's comment: a
  green build proves nothing by itself. `.context/plans/tally-execution-log.md` gets one row for each finished
  piece of work, in the same commit.
- **When the plan is silent, unclear or wrong, stop and ask.** Do not design around it and do not guess. Ask
  the owner, or the owner's reviewing session named on the work item, and wait for the answer. A change to a
  rule of [invariants.md](invariants.md) is the owner's alone.
- **Reviews.** An agent reviews every piece of work before it is pushed, and the owner's reviewing session
  reads its commit after. What a review finds is fixed before the next step starts.
- **Decisions** are ADRs in `docs/decisions/`; its README has the rules. A decision that changes a rule of
  invariants.md, what leaves a member's machine, or what Tally asks of Brigade needs an ADR and the owner.
- **Brigade.** Never change `appshapes/brigade` for Tally's sake, and never open a pull request there, without
  the word of Brigade's owner (the first bullet). A session that finds Tally in need of such a change says so
  to Frank, who asks Brigade's owner. Tally uses what Brigade's released command line gives.
- **The team's folder.** This repository is on the Brigade team `appshapes`: `.brigade.json` is its team file.
  The folder `.brigade/` is shared with every teammate's checkout of this repository by file sync, and git
  ignores it. `.brigade/state/` holds each session's state entry, which Brigade's hooks write. A review's
  findings and a hand-over between sessions go in `.brigade/review/<work item>/`. Never put a secret there: a
  teammate's machine reads and writes everything in it.
- **Scratch** goes in `.ignored/` (gitignored) or the session's scratchpad, never in the repository root. A
  work item's scratch in `.ignored/` is named for its number: `.ignored/<number>/`, or a name that starts
  with `<number>.` or `<number>-`. It does not outlast its work item, and nothing is built on it (the owner's
  word of 2026-12-24, work item 593):
  - *Nothing depends on a path in `.ignored/`.* A new machine starts with it empty: no plan, rule, page,
    script or code comment sends a reader to a file there, and no script needs a file that an earlier run
    left there. A script may write its output there, and what it wrote is the scratch of the work item that
    ran it.
  - *What has to outlast the work item is moved out before the work item is finished.* A check worth running
    again becomes a test or a script, and is committed. A document that a person reads goes to
    `.context/plans/` or to `docs/`. A review's findings and a hand-over stay in
    `.brigade/review/<work item>/`, where the bullet on the team's folder puts them.
  - *Finishing the work item removes the rest.* Each entry is removed by its literal absolute path, in an
    `rm` command of its own, so that a person and a harness's check on deletions can read what goes: no
    variable, no wildcard, and no `cd` before it. A git worktree is removed with `git worktree remove`. A
    session removes its own scratch, and never another running session's. Build output (the root's `bin/`,
    and `dist/`) is not scratch.
- **Dates** are absolute (`2026-11-27`), never relative. The word is "work item".
