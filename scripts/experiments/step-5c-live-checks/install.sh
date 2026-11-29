#!/bin/sh
# Step 5c of Tally's plan: a rehearsal of an install, with no release.
#
# usage: install.sh <a scratch directory outside the repository> <the full sha of a commit of origin's master>
#
# It needs push access to this repository, and `claude` on PATH. It calls no model and starts no session: it
# runs `claude plugin marketplace add` and `claude plugin install` only, in a Claude Code configuration
# directory of its own under the scratch directory (`CLAUDE_CONFIG_DIR`), so the member's own configuration
# is not touched.
#
# What it does:
#   1. In a clone of its own, it makes the branch `rehearsal/542-step-5c` from origin's master, with a
#      marketplace file whose entry pins the directory `plugin` at the commit. The file is the one that
#      `scripts/marketplace.sh` prints, with the repository's ssh address in the place of the `https` one:
#      the repository is private, so Claude Code cannot fetch it with no sign-in. It pushes the branch.
#   2. It adds that marketplace, at that branch, and installs `tally@tally`.
#   3. It prints the commit that Claude Code recorded for the install, and compares each file of the
#      installed plugin with the file of the commit.
#   4. It runs each hook of the installed plugin's launcher, with a home directory of its own: at the version
#      0.0.0 each exits 0, prints nothing and writes nothing.
#   5. It deletes the branch on origin. The scratch directory stays for a look, and the caller removes it.
#
# It ends with 0 when each line holds, and with 1 and the line that does not hold. POSIX sh.
set -eu

scratch=$1
commit=$2
here=$(cd "$(dirname "$0")" && pwd)
repo_url=$(git -C "$here" config --get remote.origin.url)
branch=rehearsal/542-step-5c
fail() { printf 'install: FAULT: %s\n' "$1" >&2; exit 1; }

mkdir -p "$scratch"
git clone -q "$repo_url" "$scratch/repo"
cd "$scratch/repo"
git merge-base --is-ancestor "$commit" origin/master || fail "$commit is no commit of origin's master"
git checkout -q -b "$branch" origin/master
mkdir -p .claude-plugin
sh scripts/marketplace.sh "$commit" | sed 's#https://github.com/appshapes/tally.git#git@github.com:appshapes/tally.git#' > .claude-plugin/marketplace.json
git add -A
git commit -q -m "542: Rehearse an install with a marketplace file on a scratch branch that is removed afterwards"
git push -q origin "$branch"
echo "1. the branch $branch is pushed, with a marketplace file that pins plugin at $commit"

cfg=$scratch/config
cc() {
  env -i HOME="$HOME" PATH="$PATH" SSH_AUTH_SOCK="${SSH_AUTH_SOCK:-}" CLAUDE_CONFIG_DIR="$cfg" claude "$@" 2>&1 | tail -n 1
}
echo "2. $(cc plugin marketplace add "appshapes/tally#$branch")"
echo "2. $(cc plugin install tally@tally)"

recorded=$(python3 -I - "$cfg" <<'PY'
import json, os, sys
plugins = json.load(open(os.path.join(sys.argv[1], "plugins", "installed_plugins.json"))).get("plugins", {})
for name, entries in plugins.items():
    for e in entries:
        print(name, e.get("version"), e.get("gitCommitSha"), e.get("installPath"))
PY
)
echo "3. Claude Code recorded: $recorded"
# The four words of the one line: no path here has a space.
# shellcheck disable=SC2086
set -- $recorded
[ "$#" -eq 4 ] || fail "not one install is recorded"
[ "$1" = tally@tally ] || fail "the install is '$1', and not tally@tally"
[ "$3" = "$commit" ] || fail "the install's commit is '$3', and the pinned commit is $commit"
installed=$4
[ -d "$installed" ] || fail "the install's directory is not there: $installed"
git ls-tree -r --name-only "$commit" plugin | while read -r path; do
  file=${path#plugin/}
  git show "$commit:$path" | cmp -s - "$installed/$file" || { echo "install: FAULT: $file of the install is not the file of the commit" >&2; exit 1; }
  echo "3. the same as the commit's: $file"
done
[ -x "$installed/bin/tally" ] || fail "the installed launcher cannot be run"

home=$scratch/home
mkdir -p "$home"
for hook in SessionStart UserPromptSubmit Stop SubagentStop SessionEnd; do
  out=$(printf '{}' | env -i HOME="$home" PATH="$PATH" sh "$installed/bin/tally" hook "$hook" 2>&1) || fail "hook $hook did not exit 0"
  [ -z "$out" ] || fail "hook $hook printed: $out"
done
left=$(find "$home" -mindepth 1 | head -n 1)
[ -z "$left" ] || fail "a hook wrote in its home directory: $left"
echo "4. at the version $(cat "$installed/bin/VERSION") each of the five hooks exits 0, prints nothing and writes nothing"

git push -q origin --delete "$branch"
echo "5. the branch $branch is deleted on origin"
