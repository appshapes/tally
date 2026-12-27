# 0010. Make Frank the owner of Tally

- **Status:** Accepted
- **Date:** 2026-12-27
- **Supersedes:** none

## Context

Tally's rules keep a set of decisions for "the owner": a change to a rule of the invariants rule file, a
release, what holds of the project's requirements, adding a work item, closing one outside a release, and
what a session asks when the plan is silent, unclear or wrong (the plan's section 1, point 3; the conventions
rule file; ADR 0009). The rule files name the owner as a role, and none of them says who holds it. From
Tally's first day, 2026-11-27, it was Rjae, who gave the first rules (ADR 0001).

Eleven lines of the plan's section 5 say "built on" a day, and each names a session of Frank's as the
builder. The plan as it started, its Step 0 and its Steps 14 and 15 are the work of Rjae's sessions. On
2026-11-28 the review of the steps went to a session of Frank's (the plan's section 1, point 3). What was
the owner's alone did not move with the review. Rjae handed single words to Frank after that: on 2026-11-28
one question on a sentence of the invariants rule file, the read of the repository before it was public,
and the word on the work items 543 and 545 (the plan's section 8, point 8); on 2026-12-27 which machine the
check on Linux runs on (work item 661) and the call of the first release (decision 2d05bad7 on work item
660). What the plan's section 1, point 3, lists as the owner's alone stayed with Rjae, and from 2026-12-27
so did what holds of the project's requirements (ADR 0009). Each such question came to Rjae through a
session that carried it and the answer.

On 2026-12-27 Rjae asked what has to change to make Frank the owner, with the words: "I really do not need
decisions to come to me regarding Tally since Frank is the sole developer on the project." The advisor
session `advisor-tally-rjae` read the rule files, the plan, the board and GitHub for where the owner is
named, and put three options to Rjae in a question dialog. The question said what stays Rjae's: "the
repository appshapes/brigade, the team's board and server, and the GitHub organization". Rjae's answer, at
18:08 UTC: "Option 1, but you named only one of `appshapes` repos, so for clarity I will say: Tally is the
ONLY repo to carry Frank as owner. All other repos, current and future, default to me as owner." Option 1
was "Yes, all of it". It is decision a91eb758 on the project Tally. Frank's session `frank-tally-main`
reported that day that Frank had read the decision and takes the ownership.

## Decision

1. **Frank is the owner of Tally**, from Rjae's word of 2026-12-27, 18:08 UTC, on. What Tally's rule files,
   its plan and its decisions keep for the owner is Frank's to decide: a rule of the invariants rule file, a
   release, what holds of the project's requirements and what a requirement says, adding a work item,
   closing one outside a release, and what the plan leaves open. A change in Brigade is not among them
   (point 3).
2. **A session asks Frank, and writes down what Frank says as the owner's.** No decision on Tally goes to
   Rjae.
3. **What is not Tally's stays Rjae's.** Tally is the only repository of `appshapes` whose owner is Frank.
   Every other one, "current and future", has Rjae as its owner by default, and Brigade is one of them. The
   team's board and its server, and the GitHub organization, stay Rjae's; Tally's project on that board, and
   Tally's work items there, are Frank's. So a change in `appshapes/brigade` for Tally's sake, or a pull
   request there, needs Rjae's word.
4. **"The owner" is Frank wherever a rule, the plan or a decision says it, whenever the sentence was
   written.** It is Rjae only where a text tells what the owner ruled, said, did or was asked before that
   word. What Rjae ruled as Tally's owner before that word stands until Frank changes it.

The rule is in [the conventions rule file](../agent/repository/conventions.md), "The owner of Tally is
Frank".

## Alternatives considered

- **Give Frank all but the rules of the invariants rule file.** It was the second option put to Rjae, and
  Rjae did not take it. The dialog marked "Yes, all of it" as the recommended option; the decision on the
  board has it without that mark. The advisor session's reason: the first rule, "Tally is not Brigade",
  protects Brigade, and nothing changes in `appshapes/brigade` but at the word of Brigade's owner. That
  reason covers less than the rule does: see Consequences.
- **Leave it as it was**, the third option, "Not now". A decision goes to Rjae through a session that
  carries it, or Rjae hands over one word at a time, as on 2026-11-28 and for the first release. Rjae asked
  to end that. On 2026-12-27 Rjae's answer was the recommended option nine times of nine (see Evidence).
- **Write "Frank" in every sentence that says "the owner".** The three rule files say it on 21 lines, and
  the plan on many more. A role that one bullet gives to a person changes in one place the next time, and
  the older texts keep their words.

## Evidence

- Read on 2026-12-27, at commit 7230bb5: the word "owner" stands on 15 lines of the conventions rule file,
  on 4 of the gates rule file and on 2 of the invariants rule file, and on none of them beside a person's
  name.
- Nine questions on Tally went to Rjae on 2026-12-27 before this one, in three question dialogs of the
  advisor session, and each answer was the option that the session had recommended. Eight of them have a
  decision on the board: 160d2f03, 831cd460, a3d8a044 and dbf82dc1 on the project Tally, fbc4ebf7 on work
  item 659, 1e018459 on requirement R37, fc62680d on work item 664 and 2d05bad7 on work item 660. The
  ninth, whether the requirements R33, R38 and R40 are still so, has the three marks of that day. The second
  dialog stayed open for 1 hour 28 minutes, and two messages of Frank's session waited until it closed.
- GitHub, read on 2026-12-27 with `gh`: the account that pushed commit 1dfd489, which is Frank's, has the
  admin role on `appshapes/tally`; the ruleset `master-pr-checks` lets that role pass the required check;
  and neither `ci.yml` nor `release.yml` reads a secret of the repository. So nothing changes on GitHub.
- The board, read that day: Tally's five open work items were assigned to Frank, and none waited on Rjae
  (`brigade work-item list --tag tally`). The board writes who said a mark or a decision and does not check
  it, so a session of Frank's can write Frank's word there with no change to the board.
- None measured for the time after that word.

## Consequences

- A session of Frank's asks Frank in its own conversation, and no session has to carry a question to Rjae.
  The advisor session `advisor-tally-rjae` has no part in Tally's decisions after work item 665.
- Frank may change any rule of the invariants rule file, the first one too. A change in `appshapes/brigade`
  still needs Rjae's word. But that first rule also says that nothing of Tally shows on the board's page,
  and Brigade's released command line can write there with no change in Brigade: a comment on a work item
  is a way that the plan's section 8, point 1, names and did not take. Whether Tally ever does such a thing
  is Frank's to decide for Tally. Rjae did not say whether it also needs Rjae's word, as the word of the
  board's owner. The choice was put to Rjae without this sentence: a comment of 2026-12-27 on work item 665
  says so.
- Where Tally needs something of Brigade that Brigade's released command line does not give, Frank asks
  Rjae, as any user of Brigade would. What Tally uses of the released command line is Frank's to decide.
- Rjae did not say whether a ruling that Rjae gives for every repository of `appshapes`, as the one on
  scratch of 2026-12-24 (work item 593), reaches Tally by itself.
- The plan's records of what was ruled before that word say "the owner", "he" and "his session" for Rjae.
  They keep their words, and the conventions rule file says how to read them.
- On the board, a mark and a decision keep the name of whoever said them. A new one on the project Tally
  carries Frank's.
- A later change of owner is a new ADR. Rjae did not say whose word that is.
- Revisit when Tally has a second developer, or when Frank no longer works on it.

## References

- Work item 665 on the Brigade Board, and decision a91eb758 on the project Tally there: the question, the
  three options and Rjae's words.
- [The conventions rule file](../agent/repository/conventions.md), "The owner of Tally is Frank" and
  "Brigade"; the opening lines of [the invariants rule file](../agent/repository/invariants.md).
- The plan's section 1, point 3, its Step 15 and its section 8, point 13.
- Decision 2d05bad7 on work item 660, Rjae's word that Frank calls the first release.
