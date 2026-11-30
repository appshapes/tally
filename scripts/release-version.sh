#!/bin/sh
# usage: scripts/release-version.sh <value>
#
# Holds that a value is the version of a release: <n>.<n>.<n>, each number with no zero before it and of nine
# digits at most, and not 0.0.0. `scripts/release.sh` runs it for
# the version it is given, and the release workflow runs it for the version of its tag or of its input. So one
# check holds both, and a test runs it.
#
# The first look is at the whole value: grep reads a line at a time, and a value of two lines whose one line is
# a version is no version.
#
# It prints nothing and exits 0, or it prints one line on stderr, with the value on that line only when the
# value is one line of digits and dots, and exits 1. POSIX sh.
set -eu

v=${1:-}
case $v in
  ''|*[!0-9.]*) echo "not a version <n>.<n>.<n>: it is empty, or it has a character that no version has" >&2; exit 1 ;;
esac
printf '%s\n' "$v" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$' || { echo "not a version <n>.<n>.<n>: '$v'" >&2; exit 1; }
# A number of at most nine digits: the scripts compare the numbers of two versions, and a shell does not
# compare a number that is longer than its own.
printf '%s\n' "$v" | grep -Eq '^[0-9]{1,9}\.[0-9]{1,9}\.[0-9]{1,9}$' || { echo "not a version <n>.<n>.<n>: a number of '$v' has more than nine digits" >&2; exit 1; }
# A number of more than one digit does not start with a zero: 0.0.01 would be a second release with the
# numbers of 0.0.1, and 0.0.00 would pass the look for 0.0.0 below.
if printf '%s\n' "$v" | grep -Eq '(^|\.)0[0-9]'; then
  echo "not a version <n>.<n>.<n>: a number of more than one digit of '$v' starts with a zero" >&2
  exit 1
fi
[ "$v" != 0.0.0 ] || { echo "0.0.0 is the version of no release: it cannot be released" >&2; exit 1; }
