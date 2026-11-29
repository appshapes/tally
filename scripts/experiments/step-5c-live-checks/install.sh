#!/bin/sh
# Step 5c of Tally's plan: a rehearsal of an install, with no release.
#
# usage: install.sh <a scratch directory, as an absolute path, that is not there yet> <the full sha of a commit of origin's master>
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
#   2. It adds that marketplace, at that branch, and installs `tally@tally`. A `claude` command that fails
#      stops the driver.
#   3. It prints the commit that Claude Code recorded for the install. It holds that the install has the
#      files of the commit's `plugin` directory and no file more, and that each is the commit's, byte for byte.
#      A directory with no file in it is a fault also, but for `.in_use`, which Claude Code makes for itself.
#   4. With a home directory of its own, it runs the installed launcher: `version`, and each hook. At the
#      version 0.0.0, `version` prints the line of a plugin that is not released, which shows that the
#      launcher came to its look at the version; and each hook exits 0, prints nothing and writes nothing.
#   5. It deletes the branch on origin. It does that also when it ends early, after the push: at a line
#      that does not hold, and at a signal. The scratch directory stays for a look, and the caller removes it.
#
# It ends with 0 when each line holds, and with 1 and the line that does not hold. POSIX sh.
set -eu

fail() { printf 'install: FAULT: %s\n' "$1" >&2; exit 1; }

[ "$#" -eq 2 ] || fail "usage: install.sh <a scratch directory, as an absolute path> <the full sha of a commit of origin's master>"
# The launcher takes a home directory that is an absolute path alone: with another one it ends at once, and
# the look at the hooks would hold nothing.
case $1 in
  /*) ;;
  *) fail "the scratch directory is no absolute path: $1" ;;
esac
[ ! -e "$1" ] || fail "the scratch directory is there already: $1"
scratch=$1
commit=$2
here=$(cd "$(dirname "$0")" && pwd)
repo_url=$(git -C "$here" config --get remote.origin.url) || fail "this checkout has no origin"
branch=rehearsal/542-step-5c
pushed=0

# The branch goes away at each end of the driver, from the moment before its push: a push can give an error
# after origin took the branch. A branch that origin does not have is no fault. A branch that stays is one,
# and the driver then ends with 1.
tidy() {
  trap '' HUP INT TERM
  if [ "$pushed" = 1 ]; then
    pushed=0
    if git -C "$scratch/repo" push -q origin --delete "$branch" 2>/dev/null; then
      echo "5. the branch $branch is deleted on origin"
    elif there=$(git -C "$scratch/repo" ls-remote --heads origin "$branch") && [ -z "$there" ]; then
      echo "5. origin has no branch $branch"
    else
      printf 'install: FAULT: the branch %s could not be deleted on origin: delete it by hand\n' "$branch" >&2
      exit 1
    fi
  fi
}
trap 'tidy' EXIT
trap 'tidy; exit 1' HUP INT TERM

mkdir -p "$scratch"
git clone -q "$repo_url" "$scratch/repo"
cd "$scratch/repo"
git merge-base --is-ancestor "$commit" origin/master || fail "$commit is no commit of origin's master"
git checkout -q -b "$branch" origin/master
mkdir -p .claude-plugin
sh scripts/marketplace.sh "$commit" > "$scratch/marketplace.json"
sed 's#https://github.com/appshapes/tally.git#git@github.com:appshapes/tally.git#' "$scratch/marketplace.json" > .claude-plugin/marketplace.json
grep -q '"url": "git@github.com:appshapes/tally.git"' .claude-plugin/marketplace.json || fail "the marketplace file has no ssh address"
git add -A
git commit -q -m "542: Rehearse an install with a marketplace file on a scratch branch that is removed afterwards"
pushed=1
git push -q origin "$branch"
echo "1. the branch $branch is pushed, with a marketplace file that pins plugin at $commit"

# cc runs one `claude` command in the configuration directory of the rehearsal. Its output goes to a file: so
# its exit code is the command's own, and neither a pipe nor an `echo` hides a command that fails.
cfg=$scratch/config
cc() {
  if ! env -i HOME="$HOME" PATH="$PATH" SSH_AUTH_SOCK="${SSH_AUTH_SOCK:-}" CLAUDE_CONFIG_DIR="$cfg" claude "$@" > "$scratch/claude.out" 2>&1; then
    tail -n 5 "$scratch/claude.out" >&2
    fail "the command failed: claude $*"
  fi
  echo "2. $(tail -n 1 "$scratch/claude.out")"
}
cc plugin marketplace add "appshapes/tally#$branch"
cc plugin install tally@tally

python3 -I - "$cfg" > "$scratch/recorded" <<'PY'
import json, os, sys
plugins = json.load(open(os.path.join(sys.argv[1], "plugins", "installed_plugins.json"))).get("plugins", {})
for name, entries in plugins.items():
    for e in entries:
        print(name, e.get("version"), e.get("gitCommitSha"), e.get("installPath"))
PY
recorded=$(cat "$scratch/recorded")
echo "3. Claude Code recorded: $recorded"
# The four words of the one line: no path here has a space.
# shellcheck disable=SC2086
set -- $recorded
[ "$#" -eq 4 ] || fail "not one install is recorded"
[ "$1" = tally@tally ] || fail "the install is '$1', and not tally@tally"
[ "$3" = "$commit" ] || fail "the install's commit is '$3', and the pinned commit is $commit"
installed=$4
[ -d "$installed" ] || fail "the install's directory is not there: $installed"

# The files of the commit's `plugin` directory, and the files of the install: the two lists are the same, so
# the install has no file more and no file less. Each list is made by a command of its own.
git ls-tree -r --name-only "$commit" plugin > "$scratch/of-the-commit.raw" || fail "cannot list the files of the commit"
sed 's#^plugin/##' "$scratch/of-the-commit.raw" | LC_ALL=C sort > "$scratch/of-the-commit"
[ -s "$scratch/of-the-commit" ] || fail "the commit has no file under plugin"
(cd "$installed" && find . -type f -o -type l) > "$scratch/of-the-install.raw" || fail "cannot list the files of the install"
sed 's#^\./##' "$scratch/of-the-install.raw" | LC_ALL=C sort > "$scratch/of-the-install"
cmp -s "$scratch/of-the-commit" "$scratch/of-the-install" || fail "the install does not have the files of the commit, and those alone: $(tr '\n' ' ' < "$scratch/of-the-install")"
while read -r file; do
  git show "$commit:plugin/$file" > "$scratch/one-file" || fail "cannot read $file of the commit"
  cmp -s "$scratch/one-file" "$installed/$file" || fail "$file of the install is not the file of the commit"
  echo "3. the same as the commit's: $file"
done < "$scratch/of-the-commit"
# Claude Code 2.1.332 makes one directory of its own in the install, `.in_use`, with no file in it: the first
# run of this driver's corrected form found it. It is no file of the plugin. Each other directory with no file
# in it is a fault.
(cd "$installed" && find . -mindepth 1 -type d -empty) > "$scratch/empty-directories.raw" || fail "cannot list the directories of the install"
grep -Fxv ./.in_use "$scratch/empty-directories.raw" > "$scratch/empty-directories" || true
[ ! -s "$scratch/empty-directories" ] || fail "the install has a directory with no file in it: $(head -n 1 "$scratch/empty-directories")"
if grep -Fxq ./.in_use "$scratch/empty-directories.raw"; then
  echo "3. the install has one directory more, with no file in it: .in_use, which is Claude Code's own"
fi
echo "3. the install has these $(wc -l < "$scratch/of-the-commit" | tr -d ' ') files and no file more"
[ -x "$installed/bin/tally" ] || fail "the installed launcher cannot be run"

home=$scratch/home
mkdir -p "$home"
version=$(cat "$installed/bin/VERSION")
if [ "$version" = 0.0.0 ]; then
  said=$(env -i HOME="$home" PATH="$PATH" sh "$installed/bin/tally" version 2>&1) && fail "the launcher's version command did not fail at 0.0.0"
  [ "$said" = "tally: not released: run make dev-on in a checkout of the repository" ] || fail "the launcher's version command said: $said"
  echo "4. at 0.0.0 the installed launcher's version command says: $said"
fi
for hook in SessionStart UserPromptSubmit Stop SubagentStop SessionEnd; do
  printf '{}' > "$scratch/hook-input"
  env -i HOME="$home" PATH="$PATH" sh "$installed/bin/tally" hook "$hook" < "$scratch/hook-input" > "$scratch/hook-output" 2>&1 || fail "hook $hook did not exit 0"
  [ ! -s "$scratch/hook-output" ] || fail "hook $hook printed: $(cat "$scratch/hook-output")"
done
find "$home" -mindepth 1 > "$scratch/in-the-home"
[ ! -s "$scratch/in-the-home" ] || fail "the launcher wrote in its home directory: $(head -n 1 "$scratch/in-the-home")"
echo "4. at the version $version each of the five hooks exits 0, prints nothing and writes nothing"
