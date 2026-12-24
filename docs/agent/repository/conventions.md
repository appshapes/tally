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
  To finish one, first remove its scratch, as the bullet on scratch below says, and keep from it what the
  comment has to show. Then write one comment that says where the work landed, how each done criterion was
  checked and what is still open, and move it to Done. Closing a work item is the owner's. Never put a
  secret, a credential or a customer's name on a work item.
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
