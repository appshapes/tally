# Tally: the execution log

Where the work stands. A commit that finishes a piece of work adds its row here, in the same commit. The plan
is [tally-plan.md](tally-plan.md).

| Row | What was done | State | Model | Commit |
| --- | --- | --- | --- | --- |
| T-1 | **The repository is started: the rules, the plan and the first decision** (work item 538, ADR 0001, 2026-11-27; the owner's session `reviewer-session-usage-rjae`, at the owner's word). **Owner's rulings** of 2026-11-27: time and tokens per work item are a plugin of its own beside Brigade; the name is Tally and the repository `appshapes/tally`; a session can work on several work items at once; a time-spent number that is added to; a team that does not install it incurs nothing; no price table; sharing off unless a member turns it on. **What it is**: `CLAUDE.md` and `AGENTS.md` with three rule files (conventions, invariants, gates); ADR 0001 with the template and the index; the plan with its steps and their done criteria; a Makefile whose `check` is the gate and whose `push` refuses a message that does not begin with a work item's number; the team file, so that a session here is on the team's board; the licence, the changelog and this log. On GitHub: `master` as the default branch, the team `appshapes-developers` as admin, rebase merging off, a ruleset that forbids a force-push or a deletion of `master`, and one that forbids changing or deleting a tag `v*`. **Checked**: `make check`. **Open**: step 0 of the plan. | done | Fable 5.2 | this row's commit |
