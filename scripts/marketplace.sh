#!/bin/sh
# usage: scripts/marketplace.sh <the full sha of a release's commit>
#
# Prints the marketplace file of Tally, `.claude-plugin/marketplace.json`, for a release's commit (the plan's
# point 47, "The marketplace file"). The file has the name `tally`, the owner `appshapes` and one plugin,
# `tally`. The plugin's entry is a pin: the directory `plugin` of this repository at that one commit. So an
# install has the files of the release, and nothing of what `master` holds since (experiment E5).
#
# Only the release's last step writes the file, with this script: `scripts/release-pin.sh`. And
# `scripts/checksums-check.sh` holds the committed file to what this script prints for the file's own commit,
# byte for byte. So this script is the one place that has the file's form.
#
# The address is the `https` address of the repository that `scripts/release-lib.sh` names, whatever the
# clone's origin is: a member's Claude Code fetches the plugin from it with no sign-in.
#
# It prints the file and exits 0, or one line on stderr and exits 1. POSIX sh.
set -eu

here=$(dirname "$0")
# shellcheck source=scripts/release-lib.sh
. "$here/release-lib.sh"

sha=${1:-}
case $sha in
  ''|*[!0-9a-f]*) echo "marketplace: usage: scripts/marketplace.sh <the full sha of a release's commit>" >&2; exit 1 ;;
esac
[ "${#sha}" -eq 40 ] || { echo "marketplace: a commit is the full sha of 40 characters, and this one has ${#sha}" >&2; exit 1; }

cat <<EOF
{
  "name": "tally",
  "owner": {
    "name": "appshapes"
  },
  "plugins": [
    {
      "name": "tally",
      "source": {
        "source": "git-subdir",
        "url": "https://github.com/$marketplace_repo.git",
        "path": "plugin",
        "sha": "$sha"
      }
    }
  ]
}
EOF
