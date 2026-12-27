#!/bin/sh
# usage: work_item=<n> scripts/release-pin.sh <version>   (make release-pin version=<n>.<n>.<n> work_item=<n>)
#
# Line 6 of the release's steps (the plan's point 47): it writes the marketplace file with the commit of the
# release v<version>, and pushes that with `make push message="<work item>: Point the marketplace at
# <version>"`. From then on members get the release. `scripts/release.sh` runs it as its last line, and it runs
# by itself for a release that stopped before it.
#
# It refuses, with one line, and changes nothing, unless: the version is <n>.<n>.<n> and not 0.0.0; the tree
# is clean, untracked files too; the branch is `master`, and it is origin's; the tag v<version> is on origin,
# with its commit in `master`; and the release v<version> is published with its five files. It also refuses
# to move the marketplace back: when the file names a commit already, the release's commit is that commit
# or one that comes after it. And it refuses a version that is lower than the version of the marketplace's
# commit, and an origin that is not the repository that the marketplace file names.
#
# A stop after it began to write, a signal too, prints one line that says only what the script knows. Before
# the marketplace's commit: the file is back as the commit has it, or it could not be put back and is as this
# script wrote it. With a clean tree at the commit that the script started from: nothing is changed. After the
# marketplace's commit: origin has it, and members get the release; or origin does not have it, and the commit
# is to push; or origin does not answer, and the line says that this is not known.
#
# The pin is written by a commit that comes after the release, because a commit cannot name itself. Until
# that commit is on `master`, members stay on the release before.
#
# When the file has that commit already, it changes nothing, says so, and exits 0: so the same command can
# run again after a stop.
#
# At each of its two good ends it prints the board's step last (`board_step` of `scripts/release-lib.sh`, ADR
# 0009), and runs none of it. `scripts/release.sh` prints that step itself, after its own last line, and says
# so with RELEASE_PIN_IN_RELEASE=1: this script then leaves the step out, so that a release prints it one time.
# A stop prints no step, also one that comes after the marketplace is moved: the same command once more then
# finds the marketplace at the release, changes nothing, and prints it.
#
# Every line it prints of its own begins `release-pin: `. POSIX sh.
set -eu

say() { printf 'release-pin: %s\n' "$1"; }
die() { printf 'release-pin: %s\n' "$1" >&2; exit 1; }

here=$(dirname "$0")
# shellcheck source=scripts/release-lib.sh
. "$here/release-lib.sh"
market=.claude-plugin/marketplace.json
v=${1:-}
work_item=${work_item:-}

# board prints the board's step, unless `scripts/release.sh` runs this script and prints the step itself.
board() {
  [ "${RELEASE_PIN_IN_RELEASE:-0}" = 1 ] || board_step "" "$v" "$work_item"
}

# ---- the refusals ---------------------------------------------------------------------------------------------
why=$(sh "$here/release-version.sh" "$v" 2>&1) || die "$why (usage: make release-pin version=<n>.<n>.<n> work_item=<n>)"
case $work_item in
  ''|*[!0-9]*) die "work_item is the number of the release's work item on the board, and it is '$work_item' (usage: make release-pin version=<n>.<n>.<n> work_item=<n>)" ;;
esac
for f in go.mod plugin/bin/VERSION "$here/marketplace.sh"; do
  [ -f "$f" ] || die "run this from the repository's root: there is no $f here"
done
git rev-parse --git-dir >/dev/null 2>&1 || die "this is no git repository"
repo=$(origin_repo)
[ -n "$repo" ] || die "origin's address names no GitHub repository (git config remote.origin.url): the release is read there"
[ "$repo" = "$marketplace_repo" ] || die "origin is the repository $repo, and the marketplace file names $marketplace_repo: the marketplace is moved from a clone of that repository only"
# A push address of its own would send each push to another place than the repository that the script reads.
[ -z "$(git config --get remote.origin.pushurl 2>/dev/null)" ] || die "origin has a push address of its own (git config remote.origin.pushurl): a release pushes to the repository that it reads"
GH_REPO=$repo
export GH_REPO
command -v gh >/dev/null 2>&1 || die "gh is not on PATH: the release is read with it, logged in"

[ -z "$(git status --porcelain --untracked-files=normal)" ] || die "the tree is not clean (git status shows changed or untracked files): commit them or take them away first"
branch=$(git branch --show-current)
[ "$branch" = master ] || die "the marketplace is moved on master, and this is the branch '$branch'"
# git's own lines stay out: a refusal is one line.
# This is the script's one fetch. It needs no tag of this clone: it asks origin for the tag below.
git fetch --quiet origin master 2>/dev/null || die "cannot fetch origin's master"
theirs=$(git rev-parse --quiet --verify origin/master 2>/dev/null) || die "this clone has no origin/master to hold master to"
[ "$(git rev-parse HEAD)" = "$theirs" ] || die "master is not origin's master: pull or push first"

# The tag as origin has it. An annotated tag has a second line on origin, with `^{}` at its name's end, which
# names the tag's commit.
on_origin=$(git ls-remote origin "refs/tags/v$v" "refs/tags/v$v^{}" 2>/dev/null) || die "cannot ask origin for the tag v$v"
commit=$(printf '%s\n' "$on_origin" | awk 'index($2, "^{}") { print $1 }')
[ -n "$commit" ] || commit=$(printf '%s\n' "$on_origin" | awk 'NR == 1 { print $1 }')
[ -n "$commit" ] || die "origin has no tag v$v: there is no release $v to point the marketplace at"
git merge-base --is-ancestor "$commit" origin/master 2>/dev/null || die "the commit of the tag v$v, $commit, is not in origin's master: the marketplace names a commit of master only"

# A published release answers by its tag: a draft does not, and the call then fails. `false 5` is published,
# with its five files.
state=$(gh api "repos/$repo/releases/tags/v$v" --jq '[(.draft | tostring), (.assets | length | tostring)] | join(" ")' 2>/dev/null) || state=
[ "$state" = "false 5" ] || die "the release v$v is not published with its five files on $repo: the marketplace is moved only to a published release"

# The marketplace is never moved back. A member's Claude Code finds an update by the version, so a pin at an
# older release would leave each member where they are, with a marketplace that names less than they have.
if [ -f "$market" ]; then
  now=$(sed -nE 's/^[[:space:]]*"sha":[[:space:]]*"([0-9a-f]{40})"$/\1/p' "$market")
  case $now in
    ''|*[!0-9a-f]*) die "$market is not the file that a release writes: make check says what is wrong with it" ;;
  esac
  # The version of the marketplace's commit is the one that its own plugin/bin/VERSION holds. A lower
  # version, also from a later commit, is no release to move to: a member's Claude Code finds an update by a
  # higher version alone, so each member would stay where they are.
  at=$(git show "$now:plugin/bin/VERSION" 2>/dev/null) || at=
  sh "$here/release-version.sh" "$at" 2>/dev/null || die "$market names the commit $now, which this clone does not have, or whose plugin/bin/VERSION holds no version of a release: make check says what is wrong with it"
  ! higher "$at" "$v" || die "the marketplace is at the release $at, and $v is a lower version: the marketplace is never moved to a lower version"
  git merge-base --is-ancestor "$now" "$commit" 2>/dev/null || die "the marketplace names the commit $now, and the commit of the tag v$v, $commit, does not come after it: the marketplace is never moved back to a release before"
fi

# ---- the marketplace file, and its commit ---------------------------------------------------------------------
want=$(sh "$here/marketplace.sh" "$commit") || die "cannot make the marketplace file for the commit $commit"
if [ -f "$market" ] && [ "$(cat "$market")" = "$want" ]; then
  say "the marketplace is at $v already (the commit $commit): nothing is changed"
  board
  exit 0
fi
# back puts the marketplace file back to what the commit holds, in the index and in the tree. Only a file that
# the commit does not have is taken away: a file of the commit that git cannot put back stays as this script
# wrote it, and `back` then fails.
back() {
  if git cat-file -e "HEAD:$market" 2>/dev/null; then
    git checkout HEAD -- "$market" 2>/dev/null
  else
    git rm --quiet --cached --force --ignore-unmatch "$market" >/dev/null 2>&1 && rm -f "$market"
  fi
}

# stopped <what stopped it>: the script stopped after it began to write. It says only what it knows.
#   - The commit has the file as this script wrote it: the marketplace's commit is made, and origin says
#     whether it has it. The look is at the file of the commit, and not at the tree or at the commit's name:
#     the pull of `make push` can bring a commit of origin, and a tree can hold another file.
#   - Else no commit of the file is made. A clean tree at the commit that the script started from: nothing is
#     changed. Any other state: the file goes back.
# It ignores the three signals first. A signal to a group does not reach each process at one moment: it can
# end `make` before it comes to this shell, which is then here already. And in bash 3.2, the `sh` of macOS, a
# `$(...)` of this function that is alive when the signal comes runs the trap also (measured in Step 5c.2:
# 137 of 400 runs of a loop). With the signals ignored, one process prints one line.
stopped() {
  trap '' HUP INT TERM
  if [ "$(git show "HEAD:$market" 2>/dev/null)" = "$want" ]; then
    # Origin says whether it has the commit: a push can come to its end after a signal, or after an error.
    git fetch --quiet origin master 2>/dev/null || die "STOPPED: $1. The commit that moves the marketplace to $v is made, and origin does not answer: it is not known whether origin has the commit. Look with git status, and push the commit with git push when origin does not have it"
    if git merge-base --is-ancestor HEAD origin/master 2>/dev/null; then
      die "STOPPED: $1, after the commit that moves the marketplace to $v came to origin: the marketplace is at $v, and members get the release"
    fi
    die "STOPPED: $1. The commit that moves the marketplace to $v is made, and origin's master does not have it: members stay on the release before. Look with git status, and push it with git push"
  fi
  if [ "$(git rev-parse HEAD)" = "$theirs" ] && [ -z "$(git status --porcelain --untracked-files=normal)" ]; then
    die "STOPPED: $1. Nothing is changed, and the marketplace is not moved: members stay on the release before. Mend what failed, and run make release-pin version=$v work_item=$work_item"
  fi
  back || die "STOPPED: $1, and the marketplace is not moved: members stay on the release before. $market could not be put back, and is as this script wrote it: look at git status, put the file back, and run make release-pin version=$v work_item=$work_item"
  die "STOPPED: $1, and the marketplace is not moved: members stay on the release before. $market is as the commit has it. Mend what failed, and run make release-pin version=$v work_item=$work_item"
}

# A signal from here on: `stopped` ignores a second one, and says what the first one left. The trap stays to
# the script's end: a signal after the push then gets the line that says that members get the release.
trap 'stopped "a signal ended release-pin"' HUP INT TERM
mkdir -p "$(dirname "$market")" || die "cannot make the directory of $market"
printf '%s\n' "$want" > "$market" || stopped "$market could not be written"
make push message="$work_item: Point the marketplace at $v" || stopped "make push failed"
say "the marketplace is at $v (the commit $commit): from now on members get the release"
board
