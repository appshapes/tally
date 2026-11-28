# E5. From which commit a Claude Code install takes a plugin's files

Work item 542, step 5 of [the plan](../../.context/plans/tally-plan.md). Run on 2026-11-28 by the owner's
session `reviewer-session-usage-rjae`, before the step's text was written.

**Why.** Brigade's marketplace names its plugin by a relative path on the default branch. An install then
takes the plugin's files from the default branch as it stands when the member installs or updates, and only
the binary from the release. On 2026-11-27 that gave installs of Brigade the skills of unreleased work
(Brigade's work items 537 and 543). Tally is to be released for the first time, so it can start with a way
that has no such gap. This asks which ways there are and what each does.

- **On:** Claude Code 2.1.332, macOS. No model was called: `claude plugin marketplace add`, `update`,
  `claude plugin install` and `claude plugin update` only.
- **With:** four branches in this repository, private at that time, reached over ssh, that held nothing but a
  throwaway marketplace with one plugin, `probe`: one skill whose last line is `rev: A`, `B`, `C` or `D`, and
  a `plugin.json` with a version. Each marketplace was added in a Claude Code configuration directory of its
  own (`CLAUDE_CONFIG_DIR`), so no member's configuration was touched.
- **Read after each step:** the version and the commit that Claude Code recorded in `installed_plugins.json`,
  and the `rev:` line of the skill in its cache.
- The steps were run by hand, in the order below.
  [`run.sh`](../../scripts/experiments/E5-how-an-install-takes-a-plugins-files/run.sh) holds them as one
  script; it was checked with `sh -n` and shellcheck and not run again as a whole. The branches and the
  configuration directories were removed afterwards.

## The answers

| # | Question | Answer | What showed it |
| --- | --- | --- | --- |
| 1 | Can a marketplace be added at a branch? | Yes: `claude plugin marketplace add <owner>/<repo>#<branch>`. Claude Code records the `ref`, and clones that branch. | `known_marketplaces.json`: `{"source": "github", "repo": ..., "ref": "experiment/e5-stable"}`. The install: version 0.1.0, commit A, `rev: A`. |
| 2 | Does a commit on another branch reach that install? | No. | Commit B on the dev branch alone; after `marketplace update` and `plugin update`: "already at the latest version (0.1.0)", still commit A. |
| 3 | When the branch moves to a commit with a new version? | The install takes that commit's files. | The stable branch moved to commit C, version 0.2.0: "updated from 0.1.0 to 0.2.0", commit C, `rev: C`. |
| 4 | When the branch moves and the version is the same? | **Nothing changes.** An update is found by the version, not by the commit. | The stable branch moved to commit D, still 0.2.0: "already at the latest version (0.2.0)", still commit C. |
| 5 | Can an entry pin the plugin to a commit **of the marketplace's own repository**? | **Yes.** `"source": {"source": "git-subdir", "url": <this repository>, "path": "probe", "sha": <commit A>}`. The install has that commit's files, not the files of the branch that holds the marketplace file. | A branch whose own `probe` is `rev: D`, with its entry pinned to commit A: the install is version 0.1.0, commit A, `rev: A`. Claude Code's documentation describes `git-subdir` for "some other repository" and does not say this. |
| 6 | When the pin moves to a commit with a new version? | The install takes that commit's files. | The entry pinned to commit C: "updated from 0.1.0 to 0.2.0", commit C, `rev: C`. |
| 7 | When the pin moves and the version is the same? | Nothing changes, as in 4. | The entry pinned to commit D: "already at the latest version (0.2.0)", still commit C. |
| 8 | Does an install that was made from a relative entry move to a pin? | **Yes, at an ordinary update, with nothing new done by the member.** | An install from `"source": "./probe"` at 0.1.0. Then the same marketplace's entry became a pin to commit C (0.2.0), while the branch's own `probe` said 0.3.0 and `rev: TIP`. After `marketplace update` and `plugin update`: version 0.2.0, commit C, `rev: C`. |
| 9 | Do these commands need a signed-in Claude Code? | No. They ran in three new configuration directories. | All of the above. |

## What follows

- A marketplace whose entry pins the plugin to the commit of the last release gives every install that
  release's files, and nothing of what the default branch holds since. A member adds the marketplace with no
  branch and nothing to remember. Tally's marketplace is made so (the plan's point 47).
- The pin has to be written by a commit that comes after the release, because a commit cannot name itself.
  Until that commit is on the default branch, members stay on the release before: the version at the pinned
  commit has not changed.
- Every release has to change the version in `plugin.json`: answers 4 and 7.
- A marketplace at a release branch works too (answers 1 to 4). It asks each member to type the branch, and
  a member who leaves it out gets the default branch. It was not chosen.
- For Brigade's work item 543 this answers what was not known: answers 5 and 8. Not measured for it: a
  public repository over https, which is the form its entry would have; an update that Claude Code makes by
  itself at a session's start; an install with no network; the time of the second clone.

## Not measured

A public repository. `autoUpdate`. Claude Code's `/plugin` screens: only the command line was used. A
version of Claude Code other than 2.1.332.
