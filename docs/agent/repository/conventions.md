# Conventions: git, commits, work items, the plan, decisions

- **Branch and history.** Work on `master`. Merges only: never `git rebase`, never `git pull --rebase`, never a
  force-push. Integrate with `make pull` (`git pull --no-edit`). A merge conflict is the session's to resolve,
  in place: keep what both sides meant, run the gate, and name each file that conflicted and how it was
  resolved in the merge commit's message. Never `git merge --abort` to escape one.
- **Commit messages** are `<work item>: <Imperative summary>`, the number being the work item's on the team's
  Brigade Board. Commit and push with `make push message="<work item>: …"`, which refuses another form. It
  stages every change in the checkout: read `git status` first.
- **Work items.** Tally's work is on the Brigade Board of the team `appshapes`, with the tag `tally`. Read and
  change a work item with `brigade work-item`. Start one with the Brigade package's `work-item-start` skill.
  Finish it with one comment that says where the work landed, how each done criterion was checked and what is
  still open, then move it to Done. Closing a work item is the owner's. Never put a secret, a credential or a
  customer's name on a work item.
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
  the owner's word. Tally uses what Brigade's released command line gives.
- **The team's folder.** This repository is on the Brigade team `appshapes`: `.brigade.json` is its team file.
  The folder `.brigade/` is shared with every teammate's checkout of this repository by file sync, and git
  ignores it. `.brigade/state/` holds each session's state entry, which Brigade's hooks write. A review's
  findings and a hand-over between sessions go in `.brigade/review/<work item>/`. Never put a secret there: a
  teammate's machine reads and writes everything in it.
- **Scratch** goes in `.ignored/` (gitignored) or the session's scratchpad, never in the repository root.
- **Dates** are absolute (`2026-11-27`), never relative. The word is "work item".
