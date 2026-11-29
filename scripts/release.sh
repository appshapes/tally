#!/bin/sh
# usage: work_item=<n> scripts/release.sh <version>   (make release version=<n>.<n>.<n> work_item=<n>)
#        DRY_RUN=1 work_item=<n> scripts/release.sh <version>
#
# The steps of a release of Tally (the plan's point 47, "The release's steps"). A release is the owner's to
# call. The model is Brigade's `scripts/release-prep.sh` at its release 0.62.0: the order and the refusals,
# without its other packages, goreleaser, the release notes and the override of a red run.
#
#   1. It refuses, with one line, and changes nothing: a version that is no <n>.<n>.<n>, or that is 0.0.0; a
#      tree that is not clean, untracked files too; a branch other than `master`; a `master` that is not
#      origin's; a tag v<version> that is there, here or on origin; no section `## [<version>]` in
#      CHANGELOG.md; no green run of ci.yml on the commit (a run in progress is waited for).
#   2. It writes the version into plugin/bin/VERSION and plugin.json, builds the four binaries
#      (`make cross version=<version>`), and writes plugin/bin/checksums.txt.
#   3. `make push message="<work item>: Release <version>"`. It waits for a green run of ci.yml on that
#      commit. When line 2 changed nothing, because a run before this one stopped after this push, it commits
#      nothing and goes on from the wait.
#   4. `git tag -a v<version> -m v<version>` on that commit, and `git push origin v<version>`.
#   5. It waits until release.yml has published the release.
#   6. It writes the marketplace file with that commit, and
#      `make push message="<work item>: Point the marketplace at <version>"`: `scripts/release-pin.sh`. From
#      then on members get the release. `make release-pin version=<version> work_item=<n>` is this line by
#      itself, for a release that stopped before it.
#
# With DRY_RUN=1 it does line 2 in a copy of the tree, prints the checksums, and prints lines 3 to 6. It reads
# nothing of the network and changes nothing in the tree. A refusal of line 1 that a look at this clone gives is
# printed, with what a run that is no dry run does, and the dry run goes on.
#
# A release that stopped (point 47, "A release that stopped"): the line that a stop prints begins
# `release: STOPPED` and says which stop it is and what comes next.
#
# Two numbers a caller or a test may set, in seconds: RELEASE_PUBLISH_WAIT_SECONDS (how long line 5 waits,
# 1800) and RELEASE_CI_POLL_SECONDS (15), which `scripts/release-ci-check.sh` reads also.
#
# Every line it prints of its own begins `release: `. The lines of its line 6 are those of
# `scripts/release-pin.sh`, and begin `release-pin: `. POSIX sh.
set -eu

say() { printf 'release: %s\n' "$1"; }
die() { printf 'release: %s\n' "$1" >&2; exit 1; }

here=$(dirname "$0")
plugin_json=plugin/.claude-plugin/plugin.json
version_file=plugin/bin/VERSION
committed=plugin/bin/checksums.txt

v=${1:-}
work_item=${work_item:-}
case ${DRY_RUN:-0} in
  ''|0|no|false) dry_run=0 ;;
  *)             dry_run=1 ;;
esac

# A refusal of line 1. A dry run prints it and goes on.
refuse() {
  [ "$dry_run" = 1 ] || die "$1"
  say "DRY_RUN=1: a run that is no dry run refuses here: $1"
}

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

# back puts the two version files and the checksums back as the commit has them, in the index and in the tree.
back() {
  git checkout HEAD -- "$version_file" "$plugin_json" "$committed" 2>/dev/null
}

# stop_before_the_commit <what failed>: a failure of line 2 or 3 before the release commit. The three files go
# back, so that the same command can run again in a clean tree.
stop_before_the_commit() {
  back || die "STOPPED: $1, before the release commit, and no tag is made. The version files and the checksums could not be put back: look at git status"
  die "STOPPED: $1, before the release commit, and no tag is made. The version files and the checksums are as the commit has them. Mend what failed, and run the same command again"
}

# ci_green <sha>: ci.yml has a green run on the commit. The check's lines of progress go to stdout as they come.
# When it stops, what it said comes back in $ci_said, and this script puts it into its own one line.
ci_green() {
  exec 3>&1
  if ci_said=$(sh "$here/release-ci-check.sh" "$1" 2>&1 >&3); then
    exec 3>&-
    return 0
  fi
  exec 3>&-
  ci_said=$(printf '%s' "$ci_said" | tail -n 1)
  ci_said=${ci_said#release-ci: }
  return 1
}

# ---- 1. the refusals ----------------------------------------------------------------------------------------
# `scripts/release-version.sh` holds the version: the release workflow runs the same check.
why=$(sh "$here/release-version.sh" "$v" 2>&1) || die "$why (usage: make release version=<n>.<n>.<n> work_item=<n>)"
limit=${RELEASE_PUBLISH_WAIT_SECONDS:-1800}
poll=${RELEASE_CI_POLL_SECONDS:-15}
# `scripts/release-ci-check.sh` holds that the poll is at least 1, before any wait of this script.
for n in "$limit" "$poll"; do
  case $n in
    ''|*[!0-9]*) die "RELEASE_PUBLISH_WAIT_SECONDS and RELEASE_CI_POLL_SECONDS are whole numbers of seconds (got '$n')" ;;
  esac
done
case $work_item in
  ''|*[!0-9]*) die "work_item is the number of the release's work item on the board, and it is '$work_item' (usage: make release version=<n>.<n>.<n> work_item=<n>)" ;;
esac
for f in go.mod CHANGELOG.md "$version_file" "$plugin_json" "$committed"; do
  [ -f "$f" ] || die "run this from the repository's root: there is no $f here"
done
git rev-parse --git-dir >/dev/null 2>&1 || die "this is no git repository"
repo=$(origin_repo)
[ -n "$repo" ] || refuse "origin's address names no GitHub repository (git config remote.origin.url): a release reads the runs and the release there"
GH_REPO=$repo
export GH_REPO

[ -z "$(git status --porcelain --untracked-files=normal)" ] || refuse "the tree is not clean (git status shows changed or untracked files): commit them or take them away first"
branch=$(git branch --show-current)
[ "$branch" = master ] || refuse "a release is made on master, and this is the branch '$branch'"
if [ "$dry_run" = 1 ]; then
  say "DRY_RUN=1: a run that is no dry run fetches origin here, with its tags, and refuses when master is not origin's or the tag v$v is on origin"
else
  # git's own lines stay out: a refusal is one line. Every tag of origin is here after the second fetch, so
  # the look for the tag below finds a tag that is here or on origin.
  git fetch --quiet origin master 2>/dev/null || die "cannot fetch origin's master"
  git fetch --quiet --tags origin 2>/dev/null || die "cannot fetch origin's tags: origin does not answer, or a tag here is on another commit than origin's tag of that name (  git fetch --tags origin says which)"
  theirs=$(git rev-parse --quiet --verify origin/master 2>/dev/null) || die "this clone has no origin/master to hold master to"
  [ "$(git rev-parse HEAD)" = "$theirs" ] || die "master is not origin's master: pull or push first, so that ci.yml has a run of the commit this release starts from"
fi
if git rev-parse --quiet --verify "refs/tags/v$v" >/dev/null; then
  refuse "the tag v$v is there already: a release tag is never changed, so the next release is the next version"
fi
# The heading's own text at the start of a line, and no pattern: in a pattern a dot stands for any character.
awk -v heading="## [$v]" 'index($0, heading) == 1 { found = 1 } END { exit !found }' CHANGELOG.md || refuse "CHANGELOG.md has no section '## [$v]': write the release's section first"
start=$(git rev-parse HEAD)
if [ "$dry_run" = 1 ]; then
  say "DRY_RUN=1: a run that is no dry run reads ci.yml's run on $start here, waits for one in progress, and refuses unless it is green"
else
  ci_green "$start" || die "no green run of ci.yml on the commit this release starts from, and nothing is changed: $ci_said"
fi
# ---- with DRY_RUN=1: line 2 in a copy of the tree, and lines 3 to 6 as text ----------------------------------
if [ "$dry_run" = 1 ]; then
  work=$(mktemp -d "${TMPDIR:-/tmp}/tally-release-dry-run.XXXXXX") || die "cannot make a directory for the copy of the tree"
  # The directory is one that mktemp made, and this run removes it at its end.
  trap 'rm -rf "$work"' EXIT
  # dash does not run its EXIT trap when a signal ends it: so a signal ends this shell by `exit`.
  trap 'exit 1' HUP INT TERM
  copy=$work/tree
  mkdir "$copy" || die "DRY_RUN=1: cannot make a directory for the copy of the tree"
  # The tree as it is: the tracked files, and the untracked ones that git does not ignore, each only when the
  # tree has it. A tracked file that is gone from the tree is still in git's list, and tar fails on it.
  # Each part of the copy is a command of its own: a pipe hides the failure of its left side.
  git ls-files -z --cached --others --exclude-standard > "$work/listed" || die "DRY_RUN=1: cannot list the files of the tree"
  # shellcheck disable=SC2016
  xargs -0 sh -c 'for f; do if [ -e "$f" ] || [ -L "$f" ]; then printf "%s\0" "$f"; fi; done' sh < "$work/listed" > "$work/files" || die "DRY_RUN=1: cannot list the files of the tree"
  tar --null -T "$work/files" -cf "$work/tree.tar" 2>/dev/null || die "DRY_RUN=1: cannot copy the tree"
  tar -xf "$work/tree.tar" -C "$copy" 2>/dev/null || die "DRY_RUN=1: cannot copy the tree"
  # Each line of the subshell ends it by itself: `set -e` does not hold inside a subshell that is the left
  # side of `||`, and a `cd` that failed would else write the version into the tree itself. 3 is a version that
  # did not go into plugin.json: a run that is no dry run stops there also.
  in_copy=0
  (
    cd "$copy" || exit 1
    sed -i.bak -E "s/^([[:space:]]*\"version\":[[:space:]]*)\"[^\"]*\"/\1\"$v\"/" "$plugin_json" || exit 1
    rm -f "$plugin_json.bak"
    [ "$(sed -nE 's/^[[:space:]]*"version":[[:space:]]*"([^"]*)".*/\1/p' "$plugin_json")" = "$v" ] || exit 3
    printf '%s\n' "$v" > "$version_file" || exit 1
    make cross version="$v" >/dev/null || exit 1
  ) || in_copy=$?
  case $in_copy in
    0) ;;
    3)
      # The version that the file holds, wherever it stands in the file.
      holds=$(sed -nE 's/.*"version":[[:space:]]*"([^"]*)".*/\1/p' "$copy/$plugin_json" | head -n 1)
      die "DRY_RUN=1: the version $v did not go into $plugin_json in the copy of the tree: the file holds the version '$holds'. \"version\" must start a line of its own. A run that is no dry run stops here also" ;;
    *) die "DRY_RUN=1: line 2 failed in the copy of the tree" ;;
  esac
  say "DRY_RUN=1: 2. the version $v in $version_file and $plugin_json, the four binaries, and these lines for $committed:"
  cat "$copy/dist/checksums.txt"
  say "DRY_RUN=1: 3. make push message=\"$work_item: Release $v\", and a wait for a green run of ci.yml on that commit"
  say "DRY_RUN=1: 4. git tag -a v$v -m v$v on that commit, and git push origin v$v"
  say "DRY_RUN=1: 5. a wait until release.yml has published the release v$v with its five files"
  say "DRY_RUN=1: 6. make push message=\"$work_item: Point the marketplace at $v\", with this file as .claude-plugin/marketplace.json, where the sha is that commit's:"
  # The form of the file, from the script that writes it: the commit of a release is not known in a dry run.
  # No pipe from the script: a pipe hides the failure of its left side.
  form=$(sh "$here/marketplace.sh" 0000000000000000000000000000000000000000) || die "DRY_RUN=1: cannot make the marketplace file's form"
  printf '%s\n' "$form" | sed 's/0000000000000000000000000000000000000000/<the commit of the release>/'
  say "DRY_RUN=1: nothing is changed in the tree, and no tag is made"
  exit 0
fi

# ---- 2. the version, the binaries, the checksums -------------------------------------------------------------
# A failure from here to the release commit puts the three files back, and says so: `set -e` alone would end
# the script with no line of its own, and with a tree that the next run refuses.
sed -i.bak -E "s/^([[:space:]]*\"version\":[[:space:]]*)\"[^\"]*\"/\1\"$v\"/" "$plugin_json" || stop_before_the_commit "the version could not be written into $plugin_json"
rm -f "$plugin_json.bak"
manifest=$(sed -nE 's/^[[:space:]]*"version":[[:space:]]*"([^"]*)".*/\1/p' "$plugin_json")
[ "$manifest" = "$v" ] || stop_before_the_commit "the version did not go into $plugin_json (it reads '$manifest': \"version\" must start a line of its own)"
printf '%s\n' "$v" > "$version_file" || stop_before_the_commit "the version could not be written into $version_file"
make cross version="$v" || stop_before_the_commit "the build failed (make cross version=$v)"
cp dist/checksums.txt "$committed" || stop_before_the_commit "the checksums could not be written into $committed"
say "2. $version_file and $plugin_json hold $v, and $committed has the four binaries' lines"

# ---- 3. the release commit, and its run ----------------------------------------------------------------------
if [ -n "$(git status --porcelain --untracked-files=normal)" ]; then
  if ! make push message="$work_item: Release $v"; then
    # A tree that is not clean: no commit is made. `make push` can have staged the files before it failed.
    [ -z "$(git status --porcelain --untracked-files=normal)" ] || stop_before_the_commit "make push failed"
    die "STOPPED: the release commit is made and is not on origin, and no tag is made. Push it with git push, and run the same command again"
  fi
  say "3. the release commit is pushed"
else
  # A run before this one stopped after its push: the tree holds the release already.
  say "3. nothing to commit: this commit holds the release $v already, and origin has it"
fi
release_commit=$(git rev-parse HEAD)
ci_green "$release_commit" || die "STOPPED: the run of ci.yml on the release commit is not green, and no tag is made ($ci_said). For a test that fails now and then: run the job again, and then this command again. For a fault: take the release commit back with git revert and make push, mend the fault, and release again under the same version"
say "3. ci.yml is green on the release commit $release_commit"

# ---- 4. the tag ----------------------------------------------------------------------------------------------
git tag -a "v$v" -m "v$v" "$release_commit"
if ! git push origin "v$v"; then
  # The push failed, or its answer was lost: origin says which. An annotated tag has a second line on origin,
  # with `^{}` at its name's end, which names the tag's commit.
  if on_origin=$(git ls-remote origin "refs/tags/v$v" "refs/tags/v$v^{}" 2>/dev/null); then
    tag_commit=$(printf '%s\n' "$on_origin" | awk 'index($2, "^{}") { print $1 }')
    [ -n "$tag_commit" ] || tag_commit=$(printf '%s\n' "$on_origin" | awk 'NR == 1 { print $1 }')
  else
    tag_commit=unknown
  fi
  case $tag_commit in
    "$release_commit")
      say "4. the push of the tag v$v gave an error, and origin has the tag on the release commit: the release goes on" ;;
    unknown)
      git tag -d "v$v" >/dev/null
      die "STOPPED: the tag v$v could not be pushed, and origin does not answer: the tag's state on origin is not known, and the tag is taken away here. Look with git ls-remote origin refs/tags/v$v. When origin has no such tag, run the same command again. When origin has it, release.yml runs for it: look at that run" ;;
    '')
      # The tag is here and not on origin: it goes away here, so that the same command can run again.
      git tag -d "v$v" >/dev/null
      die "STOPPED: the tag v$v could not be pushed, and it is taken away here: origin has no tag, and nothing is published. Run the same command again" ;;
    *)
      git tag -d "v$v" >/dev/null
      die "STOPPED: the tag v$v could not be pushed: origin has a tag v$v on the commit $tag_commit, and the release commit is $release_commit. This run did not make that tag, and the tag is taken away here. A release tag is never changed: the next try is the next version" ;;
  esac
fi
say "4. the tag v$v is pushed: release.yml builds the binaries again, holds them to $committed, and publishes"

# ---- 5. the release is published -----------------------------------------------------------------------------
failed="STOPPED: the tag v$v is pushed and release.yml failed: nothing is published, and the marketplace is not moved, so members stay where they were. The tag stays. The next try is the next version. A draft of v$v can stay on GitHub when the run's runner was lost: look at the releases of $repo, and delete a draft there"
waited=0
while :; do
  # A published release answers by its tag: a draft does not. `false 5` is published, with its five files.
  state=$(gh api "repos/$repo/releases/tags/v$v" --jq '[(.draft | tostring), (.assets | length | tostring)] | join(" ")' 2>/dev/null) || state=
  [ "$state" != "false 5" ] || break
  # Only a run that the push of the tag started: a rehearsal by hand on the same commit is no run of the tag.
  run=$(gh run list --repo "$repo" --workflow release.yml --event push --commit "$release_commit" --limit 20 --json databaseId,status,conclusion \
    --jq 'sort_by(.databaseId) | last | select(. != null) | [.status, (if (.conclusion // "") == "" then "-" else .conclusion end)] | join(" ")' 2>/dev/null) || run=
  case $run in
    "completed success") ;;
    "completed "*) die "$failed" ;;
  esac
  [ "$waited" -lt "$limit" ] || die "STOPPED: the tag v$v is pushed, and the release is not published after ${limit}s. Look at release.yml's run. When it failed: nothing is published, and the next try is the next version"
  sleep "$poll"
  waited=$((waited + poll))
done
say "5. the release v$v is published with its five files"

# ---- 6. the marketplace ----------------------------------------------------------------------------------------
# The line of release-pin comes first, and says why it stopped and what mends it.
work_item=$work_item sh "$here/release-pin.sh" "$v" || die "STOPPED: the release v$v is published, and the marketplace is not moved: members stay on the release before. The line of release-pin before this one says why. When that is mended, run make release-pin version=$v work_item=$work_item"
say "6. the marketplace is at $v: the release is done"
