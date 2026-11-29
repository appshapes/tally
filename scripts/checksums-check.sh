#!/bin/sh
# usage: scripts/checksums-check.sh   (make checksums-check; `make check` runs it)
#
# Holds the three files that name a release to one release (the plan's point 47, "`make checksums-check`"):
# plugin/bin/VERSION, plugin/.claude-plugin/plugin.json and plugin/bin/checksums.txt. The launcher trusts the
# checksums file: it runs only a binary that matches a line of it.
#
#   1. VERSION and plugin.json hold one version.
#   2. At 0.0.0, which is no release, the checksums file is empty.
#   3. At any other version the file has that version's four lines, in the order of the names. When this clone
#      knows the tag v<version>, the file is that tag's, byte for byte: a release's checksums never change after
#      its tag. When the clone does not know the tag, a fresh `make cross` of that version gives the file: that
#      is the release's own commit, before its tag. So a clone with no tags fails after a release, as soon as
#      the source changes. The line then says to fetch the tags.
#
# The marketplace file's rules are the plan's Step 5c. This script reads nothing of the network.
# It prints one line and exits 0, or one line on stderr and exits 1. POSIX sh.
set -eu

die() { printf 'checksums-check: %s\n' "$1" >&2; exit 1; }

version_file=plugin/bin/VERSION
plugin_json=plugin/.claude-plugin/plugin.json
committed=plugin/bin/checksums.txt

for f in go.mod "$version_file" "$plugin_json" "$committed"; do
  [ -f "$f" ] || die "run this from the repository's root: there is no $f here"
done

version=$(cat "$version_file")
case $version in
  ''|*[!0-9.]*) die "$version_file does not hold one version <n>.<n>.<n>: '$version'" ;;
esac
printf '%s\n' "$version" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$' || die "$version_file does not hold one version <n>.<n>.<n>: '$version'"
manifest=$(sed -nE 's/^[[:space:]]*"version":[[:space:]]*"([^"]*)".*/\1/p' "$plugin_json")
[ "$manifest" = "$version" ] || die "$version_file holds $version and $plugin_json holds '$manifest': the two hold one version"

if [ "$version" = 0.0.0 ]; then
  [ ! -s "$committed" ] || die "$committed is not empty at the version 0.0.0, which is no release"
  echo "checksums-check: ok: 0.0.0, no release, and $committed is empty"
  exit 0
fi

# The file's form: four lines, `<64 hex digits>  <file name>`, in the order of the names.
want_names="tally_${version}_darwin_amd64 tally_${version}_darwin_arm64 tally_${version}_linux_amd64 tally_${version}_linux_arm64"
have_names=$(sed -nE 's/^[0-9a-f]{64}  (tally_[A-Za-z0-9._]+)$/\1/p' "$committed" | tr '\n' ' ' | sed 's/ $//')
lines=$(wc -l < "$committed" | tr -d ' ')
if [ "$lines" != 4 ] || [ "$have_names" != "$want_names" ]; then
  die "$committed does not have the four lines of $version, each '<64 hex digits>  <file name>', in the order of the names"
fi

tag="v$version"
if git rev-parse --quiet --verify "refs/tags/$tag" >/dev/null 2>&1; then
  # The file of the tag, in a place of its own: a pipe to cmp would hide a `git show` that failed.
  of_tag=$(mktemp "${TMPDIR:-/tmp}/tally-checksums.XXXXXX") || die "cannot make a file for the tag's checksums"
  trap 'rm -f "$of_tag"' EXIT
  git show "$tag:$committed" > "$of_tag" 2>/dev/null || die "the tag $tag has no $committed: it is no release of this repository"
  cmp -s "$of_tag" "$committed" || die "$committed is not the file of the tag $tag: a release's checksums never change after its tag"
  echo "checksums-check: ok: $committed is the file of the tag $tag"
  exit 0
fi

make cross version="$version" >/dev/null || die "make cross version=$version failed"
cmp -s dist/checksums.txt "$committed" || die "$committed is not what a fresh build of $version gives, and this clone does not know the tag $tag. If $version is released, fetch the tags: git fetch --tags origin. If it is not, the file is wrong"
echo "checksums-check: ok: a fresh build of $version gives $committed (this clone knows no tag $tag)"
