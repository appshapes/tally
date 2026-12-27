#!/bin/sh
# What the release's scripts share. They read it with `.`; it is not run by itself, and it changes nothing.
# `scripts/marketplace.sh`, `scripts/release.sh`, `scripts/release-pin.sh` and `scripts/release-ci-check.sh`
# read it. POSIX sh.
#
# `board_step` prints through `say`, which each script that calls it has.
# shellcheck shell=sh

# The repository that the marketplace file names, and that a release is made from. It is in this one place:
# the marketplace file's address is made from it, and a release refuses an origin that is another repository.
# shellcheck disable=SC2034  # the scripts that read this file use it
marketplace_repo=appshapes/tally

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

# higher <x> <y>: the version x is higher than the version y. Each is <n>.<n>.<n>, and a number is compared as
# a number: 0.0.10 is higher than 0.0.9.
higher() {
  x1=${1%%.*}
  x23=${1#*.}
  x2=${x23%%.*}
  x3=${x23#*.}
  y1=${2%%.*}
  y23=${2#*.}
  y2=${y23%%.*}
  y3=${y23#*.}
  [ "$x1" -gt "$y1" ] && return 0
  [ "$x1" -lt "$y1" ] && return 1
  [ "$x2" -gt "$y2" ] && return 0
  [ "$x2" -lt "$y2" ] && return 1
  [ "$x3" -gt "$y3" ]
}

# release_above <version>: prints the version of one release's tag of this clone that is higher than the
# version, or nothing. A release's tag is `v<n>.<n>.<n>`, and never `v0.0.0`, which is the version of no
# release. The caller fetches origin's tags first, so that the tags of this clone are origin's.
release_above() {
  for known in $(git tag -l 'v*' | sed -nE 's/^v([0-9]+\.[0-9]+\.[0-9]+)$/\1/p'); do
    [ "$known" != 0.0.0 ] || continue
    if higher "$known" "$1"; then
      printf '%s' "$known"
      return 0
    fi
  done
}

# board_step <prefix> <version> <work item>: the board's step, the last thing that a release prints (ADR 0009,
# ADR 0012).
# It is printed and never run: whoever cut the release writes it on the Brigade Board by hand, and no script
# of a release needs `brigade`. Which work a release carried is in the work items' landing comments, which a
# person or a session reads. The gates rule file holds the whole of the step: the order, and what each
# command is refused over. The prefix stands before the first line's words: a dry run's `DRY_RUN=1: `, or
# nothing.
board_step() {
  say "${1}after the release, by hand, once work item $3 is in Done: write the release on the board, one command at a time (docs/agent/repository/gates.md, \"A release is written on the board\"):"
  say "     brigade release Tally   (the releases, with the one to come)"
  say "     brigade release rename Tally <the one to come> $2   (when $2 is not there, and the one to come has another number and never came out)"
  say "     brigade release add Tally $2   (when $2 is not there, and none is to come)"
  say "     brigade release show Tally $2   (the work items that it has already)"
  say "     brigade work-item list --list done --tag tally"
  say "     brigade work-item release <n> Tally $2   (each one whose work is in the tag v$2 and that the release does not have yet, $3 too)"
  say "     brigade work-item release <n> Tally $2 --not   (before the next line, each one that the release has and whose work is not in the tag)"
  say "     brigade release publish Tally $2"
  say "     brigade release add Tally <next>   (the release to come after $2, unless one is to come already)"
  say "     brigade work-item release <n> Tally <next>   (each one in Done whose work ships and is not in the tag)"
  say "     brigade work-item close <n> done   (each one whose landing comment says that nothing ships)"
  say "     brigade roadmap --project Tally"
  say "     brigade work-item close <roadmap item> done   (each one to settle, when all work under it is closed or out, and no part of its goal is without a work item)"
}
