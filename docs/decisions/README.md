# Decisions

One file for each decision, `NNNN-short-title.md`, copied from [0000-template.md](0000-template.md) with the
next number and listed below, in the same change as the code, the rule or the page it explains.

- A file is never Proposed. A decision that waits on someone is a work item on the Brigade Board tagged
  `decision`, in the template's sections; the file is written when it is decided.
- Its Status is `Accepted`, `Accepted; superseded in part by NNNN`, `Superseded by NNNN` or `Rejected`.
- Once it is on `master` it keeps its text. Its Status line changes when a later ADR supersedes it, and a fact
  that was wrong when it was written is corrected under a dated header entry,
  `- **Corrected:** YYYY-MM-DD: <what was wrong, and what the ADR says now>`. The title and the Decision section
  never change, and an ADR is never removed or renamed: a change of mind is a new ADR.

## The decisions

- [0001. Keep time and tokens per work item in a plugin beside Brigade](0001-keep-time-and-tokens-per-work-item-in-a-plugin-beside-brigade.md)
- [0002. Count a turn's time by Tally's own clock, less the time it waited for the member](0002-count-a-turns-time-less-the-waits-for-the-member.md)
- [0003. Tell the model about Tally in one line at the session's start](0003-tell-the-model-about-tally-at-the-sessions-start.md)
- [0004. Read the board's listing and roadmap for a report in groups](0004-read-the-board-for-a-report-in-groups.md)
- [0005. Show the board's counts in a report, marked as the board's](0005-show-the-boards-counts-in-a-report.md)
- [0006. Keep Claude Code's own total for a session, and show it beside the counts](0006-keep-claude-codes-own-total-for-a-session.md)
- [0007. Release Tally through a marketplace of its own that pins the plugin to the release's commit](0007-release-through-a-marketplace-that-pins-the-plugin-to-the-releases-commit.md)
- [0008. Say in the rule on sharing that Tally shares nothing, and what its launcher downloads](0008-say-in-the-rule-on-sharing-what-the-launcher-downloads.md)
- [0009. Close finished work with a release, and write the release on the board](0009-close-finished-work-with-a-release.md)
- [0010. Make Frank the owner of Tally](0010-make-frank-the-owner-of-tally.md)
- [0011. Read the ended roadmap items too for a report in groups](0011-read-the-ended-roadmap-items-for-a-report-in-groups.md)
- [0012. Keep the next release on the board, and put finished work into it](0012-keep-the-next-release-on-the-board.md)
- [0013. Write a usage page, with tokens by hour and Claude Code's own cost](0013-write-a-usage-page-with-tokens-by-hour-and-claude-codes-own-cost.md)
- [0014. Read the subscription's limits through a hooks module, and show them on the usage page](0014-read-the-subscriptions-limits-through-a-hooks-module.md)
