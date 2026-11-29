#!/bin/sh
# usage: scripts/release-ci-check.sh <full commit sha>
#
# Says what `ci.yml` made of a commit, for a release to stand on. `scripts/release.sh` and the release workflow
# call it. The model is Brigade's script of that name at its release 0.62.0, without its override: a release of
# Tally never goes on over a red run or a missing one.
#
#   a run in progress    is waited for, and then read
#   a green run          exit 0: the release goes on
#   a red run            exit 1
#   no run at all        exit 1
#   a run still going    exit 1 after the limit
#
# "Green" is the run's own conclusion, `success`. The newest run of the workflow on the commit is the one read,
# so a run that was started again counts as it stands now.
#
# It reads with `gh`, which must be logged in on the machine that releases; in a workflow, GH_TOKEN is the
# workflow's own token, with `actions: read`. When GitHub cannot be asked five times in a row, the script stops:
# a release never goes on blind.
#
# Three numbers a caller or a test may set, in seconds: RELEASE_CI_APPEAR_SECONDS (how long to wait for a run to
# appear, 120), RELEASE_CI_WAIT_SECONDS (how long to wait for a run to end, 1800) and RELEASE_CI_POLL_SECONDS
# (15, at least 1: both waits are counted in polls).
#
# The repository is the one that origin's address names, and each call of `gh` gets that name: a GH_REPO of the
# caller's environment does not count. In the release workflow, origin is the workflow's own repository.
#
# Every line it prints begins `release-ci: `. POSIX sh.
set -eu

say() { printf 'release-ci: %s\n' "$1"; }
die() { printf 'release-ci: %s\n' "$1" >&2; exit 1; }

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

workflow=ci.yml
sha=${1:-}
appear=${RELEASE_CI_APPEAR_SECONDS:-120}
limit=${RELEASE_CI_WAIT_SECONDS:-1800}
poll=${RELEASE_CI_POLL_SECONDS:-15}

case $sha in
  ''|*[!0-9a-f]*) die "usage: scripts/release-ci-check.sh <full commit sha>   (got '$sha')" ;;
esac
# gh finds a run by the whole sha alone: a short one finds nothing, and that would read here as "no run".
[ "${#sha}" -eq 40 ] || die "pass the full commit sha of 40 characters, not '$sha': gh finds no run by a short one"
for n in "$appear" "$limit" "$poll"; do
  case $n in
    ''|*[!0-9]*) die "RELEASE_CI_APPEAR_SECONDS, RELEASE_CI_WAIT_SECONDS and RELEASE_CI_POLL_SECONDS are whole numbers of seconds (got '$n')" ;;
  esac
done
[ "$poll" -ge 1 ] || die "RELEASE_CI_POLL_SECONDS is at least 1: the waits are counted in polls"
command -v gh >/dev/null 2>&1 || die "gh is not on PATH: a release reads $workflow's run with it, logged in"
repo=$(origin_repo)
[ -n "$repo" ] || die "origin's address names no GitHub repository (git config remote.origin.url): the runs of $workflow are read there"
GH_REPO=$repo
export GH_REPO

# The newest run of the workflow on the commit as one line, "<id> <status> <conclusion> <url>", or nothing.
lookup() {
  gh run list --repo "$repo" --workflow "$workflow" --commit "$sha" --limit 20 \
    --json databaseId,status,conclusion,url \
    --jq 'sort_by(.databaseId) | last | select(. != null) | [(.databaseId | tostring), .status, (if (.conclusion // "") == "" then "-" else .conclusion end), .url] | join(" ")'
}

waited_for_a_run=0
waited_for_its_end=0
told_waiting=""
failed_in_a_row=0
while :; do
  if ! line=$(lookup); then
    failed_in_a_row=$((failed_in_a_row + 1))
    [ "$failed_in_a_row" -lt 5 ] || die "could not ask GitHub for $workflow's runs on $sha, five times in a row (is gh logged in, is the network up?)"
    say "gh could not list $workflow's runs on $sha; asking again in ${poll}s"
    sleep "$poll"
    continue
  fi
  failed_in_a_row=0
  if [ -z "$line" ]; then
    [ "$waited_for_a_run" -lt "$appear" ] || die "$workflow has no run on $sha"
    if [ "$told_waiting" != none ]; then
      say "$workflow has no run on $sha yet; waiting up to ${appear}s for one"
      told_waiting=none
    fi
    sleep "$poll"
    waited_for_a_run=$((waited_for_a_run + poll))
    continue
  fi
  IFS=' ' read -r id status conclusion url <<EOF
$line
EOF
  [ "$status" != completed ] || break
  [ "$waited_for_its_end" -lt "$limit" ] || die "$workflow on $sha: run $id is still $status after ${limit}s ($url)"
  if [ "$told_waiting" != "$id" ]; then
    say "$workflow on $sha: run $id is $status; waiting for it to end ($url)"
    told_waiting=$id
  fi
  sleep "$poll"
  waited_for_its_end=$((waited_for_its_end + poll))
done

[ "$conclusion" = success ] || die "$workflow on $sha: $conclusion (run $id, $url)"
say "$workflow on $sha: success (run $id, $url)"
