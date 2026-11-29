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
# or one that comes after it.
#
# The pin is written by a commit that comes after the release, because a commit cannot name itself. Until
# that commit is on `master`, members stay on the release before.
#
# When the file has that commit already, it changes nothing, says so, and exits 0: so the same command can
# run again after a stop.
#
# Every line it prints of its own begins `release-pin: `. POSIX sh.
set -eu

say() { printf 'release-pin: %s\n' "$1"; }
die() { printf 'release-pin: %s\n' "$1" >&2; exit 1; }

here=$(dirname "$0")
market=.claude-plugin/marketplace.json
v=${1:-}
work_item=${work_item:-}

# origin_repo prints the GitHub repository that origin's address names, `<owner>/<name>`, or nothing. It reads
# the address as the clone's configuration has it. Each call of `gh` gets that name: `gh` by itself takes a
# repository from GH_REPO of the caller's environment, or from any remote of the clone.
origin_repo() {
  url=$(git config --get remote.origin.url 2>/dev/null) || return 0
  case $url in
    git@github.com:*) url=${url#git@github.com:} ;;
    https://github.com/*) url=${url#https://github.com/} ;;
    ssh://git@github.com/*) url=${url#ssh://git@github.com/} ;;
    *) return 0 ;;
  esac
  url=${url%/}
  url=${url%.git}
  case $url in
    ''|/*|*/|*/*/*|*[!A-Za-z0-9._/-]*) return 0 ;;
    */*) printf '%s' "$url" ;;
  esac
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
GH_REPO=$repo
export GH_REPO
command -v gh >/dev/null 2>&1 || die "gh is not on PATH: the release is read with it, logged in"

[ -z "$(git status --porcelain --untracked-files=normal)" ] || die "the tree is not clean (git status shows changed or untracked files): commit them or take them away first"
branch=$(git branch --show-current)
[ "$branch" = master ] || die "the marketplace is moved on master, and this is the branch '$branch'"
# git's own lines stay out: a refusal is one line.
git fetch --quiet origin master 2>/dev/null || die "cannot fetch origin's master"
git fetch --quiet --tags origin 2>/dev/null || die "cannot fetch origin's tags: origin does not answer, or a tag here is on another commit than origin's tag of that name (git fetch --tags origin says which)"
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
  git merge-base --is-ancestor "$now" "$commit" 2>/dev/null || die "the marketplace names the commit $now, and the commit of the tag v$v, $commit, does not come after it: the marketplace is never moved back to a release before"
fi

# ---- the marketplace file, and its commit ---------------------------------------------------------------------
want=$(sh "$here/marketplace.sh" "$commit") || die "cannot make the marketplace file for the commit $commit"
if [ -f "$market" ] && [ "$(cat "$market")" = "$want" ]; then
  say "the marketplace is at $v already (the commit $commit): nothing is changed"
  exit 0
fi
mkdir -p "$(dirname "$market")" || die "cannot make the directory of $market"
printf '%s\n' "$want" > "$market" || die "cannot write $market"
if ! make push message="$work_item: Point the marketplace at $v"; then
  if [ -n "$(git status --porcelain --untracked-files=normal)" ]; then
    # No commit is made: the file goes back to what the commit holds, in the index and in the tree. A file
    # that the commit does not have is taken away.
    git rm --quiet --cached --force --ignore-unmatch "$market" >/dev/null 2>&1 || true
    git checkout HEAD -- "$market" 2>/dev/null || rm -f "$market"
    die "STOPPED: make push failed, and the marketplace is not moved: members stay on the release before. $market is as the commit has it. Mend what failed, and run make release-pin version=$v work_item=$work_item"
  fi
  die "STOPPED: the commit that moves the marketplace to $v is made and is not on origin: members stay on the release before. Push it with git push"
fi
say "the marketplace is at $v (the commit $commit): from now on members get the release"
