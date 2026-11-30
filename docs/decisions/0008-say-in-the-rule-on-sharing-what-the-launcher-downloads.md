# 0008. Say in the rule on sharing that Tally shares nothing, and what its launcher downloads

- **Status:** Accepted
- **Date:** 2026-11-30
- **Supersedes:** none

## Context

The seventh rule of `docs/agent/repository/invariants.md` said: "**Sharing is off unless a member turns it
on.** With it off, Tally writes only in its own data directory and sends nothing anywhere." It is the owner's
rule of 2026-11-27 (ADR 0001, line 7 of its Decision).

Two parts of those words did not say what Tally does:

- **"Sends nothing anywhere."** The plugin has no binary in it (ADR 0007). Its launcher downloads the
  release's binary from this repository's releases on GitHub. The download's address names the release's
  version, the machine's system and its processor type; `curl` sends its own name and version; and GitHub
  sees the machine's network address. Nothing of a session goes out. The README says this under "What goes
  out, and what does not".
- **"Unless a member turns it on."** Tally has no switch for sharing. A total that a team shares is a later
  step, which the owner ruled out for now on 2026-11-28 (the plan's section 8, point 1).

The README links the rules as "What it must never do". The owner makes the repository public at the first
release. A stranger then reads a rule that says "sends nothing anywhere" and a README that says what a
download sends.

The question was put to the owner on 2026-11-28 (a comment of 21:41 UTC on work item 542; ADR 0007 names it
as not decided). The read of the repository before it is public found the same sentence, as the one thing that
must change first (its report of 2026-11-29, a comment of 2026-11-30, 01:57 UTC, on work item 542).

## Decision

The rule's bullet becomes, word for word: "**Tally shares nothing with the team.** It writes only in its own
data directory, and it sends nothing of a session anywhere. Its launcher makes one download of the release's
binary from GitHub; the README says what that download shows."

The owner ruled it on 2026-11-30: of three options he chose "A", which was "Take the draft as it is". The
question with its options, and his answer, are a comment of that day on work item 542.

ADR 0001 keeps its Decision. Its line 7 says that sharing is off unless a member turns it on. That stays the
rule for a step that builds sharing: such a step changes this bullet again, at the owner's word.

## Alternatives considered

- **The owner's own words for the bullet** (option B). He took the draft.
- **Leave the bullet as it is** (option C). The rule then says more than is true, on the page that the README
  names for what Tally never does.

## Evidence

- **The launcher's download** is described in the README, in the plan's point 47 and in ADR 0007. The review
  of Step 5c read those words against the launcher's script, and Step 5c.1 corrected the statements that
  said more than is true (ADR 0007's entry of 2026-11-29). No download from GitHub has run yet: the first
  release is its first run.
- **No switch for sharing exists.** The commands are `tally` with no word, `on`, `off`, `report`, `version`
  and `hook` (`cmd/tally/main.go`). None of them is a switch for sharing.
- **"It writes only in its own data directory"**: none measured for this record. These words are the same
  as in the bullet before.
- **Two readers found the sentence by themselves** in the read before public: a Claude agent, and Frank's
  session on Gemini Neon. Neither saw the other's answer.

## Consequences

- The rules and the README say the same thing about what leaves a member's machine.
- The bullet names GitHub and the README. A change of where the binary comes from, or of what the README says
  on the download, changes this bullet also, and that is the owner's.
- "One download" is short for what the README says in full: one download for each version, and one more only
  after a fetch that did not put the binary in its place.
- The bullet no longer says that a member can turn sharing on. A step that builds sharing writes that back, at
  the owner's word.
- ADR 0004 says in its Consequences that a report by roadmap item and by tag comes "with no new number kept
  and nothing sent anywhere". That sentence is about the report, which sends nothing, and it keeps its text.
  It is no statement on the launcher, which came later.
- The first sentence of `invariants.md` says that the first seven rules are the owner's of 2026-11-27 (ADR
  0001). The words of the second are of ADR 0007, and the words of the seventh are of this record. This
  record does not change that sentence: the plan's section 1, point 3, leaves each sentence of that page to
  the owner. It is put to him as a question of its own.

## References

- Work item 542: the question of 2026-11-28 (21:41 UTC), the report of the read before public, and the
  comment of 2026-11-30 with the question as it was put and the owner's answer.
- `docs/agent/repository/invariants.md`, the seventh bullet.
- `README.md`, "What the launcher fetches, and from where" and "What goes out, and what does not".
- ADR 0001 (the rule), ADR 0007 (the launcher), and the plan's section 8, point 9.
