#!/bin/sh
# usage: scripts/checksums-check.sh   (make checksums-check; `make check` runs it)
#
# Holds the files that name a release to one release (the plan's point 47, "`make checksums-check`"):
# plugin/bin/VERSION, plugin/.claude-plugin/plugin.json, plugin/bin/checksums.txt and, when it is there, the
# marketplace file. The launcher trusts the checksums file: when it fetches a binary, it keeps the file only
# when it matches a line of it. A binary that is in its place already runs with no second check.
# And a member's install takes the plugin's files from the commit that the marketplace file names.
#
#   1. VERSION and plugin.json hold one version.
#   2. At 0.0.0, which is no release, the checksums file is empty.
#   3. At any other version the file has that version's four lines, in the order of the names. When this clone
#      knows the tag v<version>, the file is that tag's, byte for byte: a release's checksums never change after
#      its tag. When the clone does not know the tag, a fresh `make cross` of that version gives the file: that
#      is the release's own commit, before its tag. So a clone with no tags fails after a release, as soon as
#      the source changes. The line then says to fetch the tags.
#   4. When `.claude-plugin/marketplace.json` is there: it is what `scripts/marketplace.sh` prints for the
#      commit that it names, byte for byte, and that commit is the commit of a tag `v*` that this clone knows.
#      When that tag is not the one of plugin/bin/VERSION, the check prints one line that begins `behind:`, with
#      the two versions, and passes: that is the state between a release's tag and its last step, and after a
#      release whose workflow failed.
#
# This script reads nothing of the network.
# It prints its `ok` line, after a `behind:` line when there is one, and exits 0; or it prints one line on
# stderr and exits 1. POSIX sh.
set -eu

die() { printf 'checksums-check: %s\n' "$1" >&2; exit 1; }

version_file=plugin/bin/VERSION
plugin_json=plugin/.claude-plugin/plugin.json
committed=plugin/bin/checksums.txt
market=.claude-plugin/marketplace.json

for f in go.mod "$version_file" "$plugin_json" "$committed"; do
  [ -f "$f" ] || die "run this from the repository's root: there is no $f here"
done

# Two files of this run, each in a place of its own: a pipe to cmp would hide a command that failed.
of_tag=
of_form=
trap '[ -z "$of_tag" ] || rm -f "$of_tag"; [ -z "$of_form" ] || rm -f "$of_form"' EXIT

version=$(cat "$version_file")
case $version in
  ''|*[!0-9.]*) die "$version_file does not hold one version <n>.<n>.<n>: '$version'" ;;
esac
printf '%s\n' "$version" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$' || die "$version_file does not hold one version <n>.<n>.<n>: '$version'"
manifest=$(sed -nE 's/^[[:space:]]*"version":[[:space:]]*"([^"]*)".*/\1/p' "$plugin_json")
[ "$manifest" = "$version" ] || die "$version_file holds $version and $plugin_json holds '$manifest': the two hold one version"

tag="v$version"
if [ "$version" = 0.0.0 ]; then
  [ ! -s "$committed" ] || die "$committed is not empty at the version 0.0.0, which is no release"
  ok="0.0.0, no release, and $committed is empty"
else
  # The file's form: four lines, `<64 hex digits>  <file name>`, in the order of the names.
  want_names="tally_${version}_darwin_amd64 tally_${version}_darwin_arm64 tally_${version}_linux_amd64 tally_${version}_linux_arm64"
  have_names=$(sed -nE 's/^[0-9a-f]{64}  (tally_[A-Za-z0-9._]+)$/\1/p' "$committed" | tr '\n' ' ' | sed 's/ $//')
  lines=$(wc -l < "$committed" | tr -d ' ')
  if [ "$lines" != 4 ] || [ "$have_names" != "$want_names" ]; then
    die "$committed does not have the four lines of $version, each '<64 hex digits>  <file name>', in the order of the names"
  fi
  if git rev-parse --quiet --verify "refs/tags/$tag" >/dev/null 2>&1; then
    of_tag=$(mktemp "${TMPDIR:-/tmp}/tally-checksums.XXXXXX") || die "cannot make a file for the tag's checksums"
    git show "$tag:$committed" > "$of_tag" 2>/dev/null || die "the tag $tag has no $committed: it is no release of this repository"
    cmp -s "$of_tag" "$committed" || die "$committed is not the file of the tag $tag: a release's checksums never change after its tag"
    ok="$committed is the file of the tag $tag"
  else
    make cross version="$version" >/dev/null || die "make cross version=$version failed"
    cmp -s dist/checksums.txt "$committed" || die "$committed is not what a fresh build of $version gives, and this clone does not know the tag $tag. If $version is released, fetch the tags: git fetch --tags origin. If it is not, the file is wrong"
    ok="a fresh build of $version gives $committed (this clone knows no tag $tag)"
  fi
fi

# ---- 4. the marketplace file ----------------------------------------------------------------------------------
# A symbolic link is no file of a release, also one that names no file or a right file in another place.
if [ -e "$market" ] || [ -L "$market" ]; then
  form="$market is not the file that a release writes (scripts/marketplace.sh): one plugin, tally, at this repository's https address, with the path plugin and one commit of 40 characters"
  if [ -L "$market" ] || [ ! -f "$market" ]; then
    die "$form"
  fi
  sha=$(sed -nE 's/^[[:space:]]*"sha":[[:space:]]*"([0-9a-f]{40})"$/\1/p' "$market")
  # A file with no such line, or with two, has not one commit.
  case $sha in
    ''|*[!0-9a-f]*) die "$form" ;;
  esac
  of_form=$(mktemp "${TMPDIR:-/tmp}/tally-marketplace.XXXXXX") || die "cannot make a file for the marketplace file's form"
  sh "$(dirname "$0")/marketplace.sh" "$sha" > "$of_form" 2>/dev/null || die "$form"
  cmp -s "$of_form" "$market" || die "$form"
  # The sha of an annotated tag's own object is no commit, and `--points-at` takes it also.
  [ "$(git cat-file -t "$sha" 2>/dev/null)" = commit ] || die "$market names $sha, which is no commit that this clone has: only a release writes that file. If the release is made, fetch origin: git fetch --tags origin"
  # Only a tag of a release: v<n>.<n>.<n>, and never v0.0.0, which is the version of no release.
  tags=$(git tag -l 'v*' --points-at "$sha" 2>/dev/null | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' | grep -Fxv v0.0.0) || tags=
  [ -n "$tags" ] || die "$market names the commit $sha, and no tag v* that this clone knows is on that commit: only a release writes that file. If the release is made, fetch the tags: git fetch --tags origin"
  if ! printf '%s\n' "$tags" | grep -Fxq "$tag"; then
    at=$(printf '%s\n' "$tags" | head -n 1)
    echo "behind: the marketplace is at ${at#v}, and $version_file holds $version: members get ${at#v} until the release's last step moves the marketplace (make release-pin)"
  fi
  ok="$ok; $market names the commit of a release's tag"
fi

echo "checksums-check: ok: $ok"
