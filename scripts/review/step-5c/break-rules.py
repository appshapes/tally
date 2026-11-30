#!/usr/bin/env python3
"""Review of Steps 5c.1 and 5c.2: break one rule in a copy of the tree, and run the tests of cmd/tally.
usage: break-rules.py <this checkout> <a new work directory> [<name> ...]
It copies the tree as it is, without .git. Four copies run at a time. A line `EVERY TEST PASSES` is a rule that
no test holds. It writes only inside the work directory, and the tests' own temporary directories."""
import os
import shutil
import subprocess
import sys
from concurrent.futures import ThreadPoolExecutor

PIN = "scripts/release-pin.sh"
REL = "scripts/release.sh"
LIB = "scripts/release-lib.sh"
CHK = "scripts/checksums-check.sh"
VER = "scripts/release-version.sh"

RULES = [
    # scripts/release-pin.sh
    ("pin-no-fetch-of-master", PIN, "git fetch --quiet origin master 2>/dev/null || die \"cannot fetch origin's master\"", ":"),
    ("pin-reads-the-clones-tag", PIN,
     "on_origin=$(git ls-remote origin \"refs/tags/v$v\" \"refs/tags/v$v^{}\" 2>/dev/null) || die \"cannot ask origin for the tag v$v\"",
     "on_origin=$(git rev-parse --verify --quiet \"refs/tags/v$v^{commit}\" 2>/dev/null) || on_origin="),
    ("pin-takes-a-file-with-no-sha", PIN,
     "''|*[!0-9a-f]*) die \"$market is not the file that a release writes: make check says what is wrong with it\" ;;",
     "''|*[!0-9a-f]*) ;;"),
    ("pin-takes-a-lower-version", PIN, "! higher \"$at\" \"$v\" || die", "true || die"),
    ("pin-takes-another-repository", PIN, "[ \"$repo\" = \"$marketplace_repo\" ] || die", "true || die"),
    ("pin-takes-a-push-address", PIN, "[ -z \"$(git config --get remote.origin.pushurl 2>/dev/null)\" ] || die", "true || die"),
    ("pin-no-trap-for-TERM", PIN, "trap 'stopped \"a signal ended release-pin\"' HUP INT TERM", "trap 'stopped \"a signal ended release-pin\"' HUP INT"),
    ("pin-no-trap-for-INT", PIN, "trap 'stopped \"a signal ended release-pin\"' HUP INT TERM", "trap 'stopped \"a signal ended release-pin\"' HUP TERM"),
    ("pin-signal-not-ignored", PIN, "stopped() {\n  trap '' HUP INT TERM", "stopped() {\n  :"),
    ("pin-trap-ends-before-the-last-line", PIN,
     "make push message=\"$work_item: Point the marketplace at $v\" || stopped \"make push failed\"\n",
     "make push message=\"$work_item: Point the marketplace at $v\" || stopped \"make push failed\"\ntrap - HUP INT TERM\n"),
    ("pin-takes-a-clean-tree-for-a-commit", PIN, "  if [ \"$(git show \"HEAD:$market\" 2>/dev/null)\" = \"$want\" ]; then",
     "  if [ -z \"$(git status --porcelain --untracked-files=normal)\" ]; then"),
    ("pin-no-line-for-nothing-changed", PIN,
     "  if [ \"$(git rev-parse HEAD)\" = \"$theirs\" ] && [ -z \"$(git status --porcelain --untracked-files=normal)\" ]; then", "  if false; then"),
    ("pin-stop-does-not-put-back", PIN, "  back || die \"STOPPED: $1, and the marketplace is not moved", "  true || die \"STOPPED: $1, and the marketplace is not moved"),
    ("pin-back-removes-a-file-of-the-commit", PIN, "    git checkout HEAD -- \"$market\" 2>/dev/null\n  else",
     "    git checkout HEAD -- \"$market\" 2>/dev/null || rm -f \"$market\"\n  else"),
    ("pin-origin-must-end-at-the-commit", PIN, "    if git merge-base --is-ancestor HEAD origin/master 2>/dev/null; then",
     "    if [ \"$(git rev-parse HEAD)\" = \"$(git rev-parse --quiet --verify origin/master 2>/dev/null)\" ]; then"),
    ("pin-origin-that-does-not-answer", PIN, "    git fetch --quiet origin master 2>/dev/null || die \"STOPPED: $1. The commit that moves",
     "    git fetch --quiet origin master 2>/dev/null || true || die \"STOPPED: $1. The commit that moves"),
    # scripts/release.sh
    ("release-no-trap-for-INT", REL, "trap 'on_signal' HUP INT TERM", "trap 'on_signal' HUP TERM"),
    ("release-no-trap-for-HUP", REL, "trap 'on_signal' HUP INT TERM", "trap 'on_signal' INT TERM"),
    ("release-signal-not-ignored", REL, "on_signal() {\n  trap '' HUP INT TERM", "on_signal() {\n  :"),
    ("release-takes-a-version-not-higher", REL, "[ -z \"$above\" ] || refuse", "true || refuse"),
    ("release-takes-another-repository", REL, "if [ -n \"$repo\" ] && [ \"$repo\" != \"$marketplace_repo\" ]; then", "if false; then"),
    ("release-leaves-the-tag-here", REL, "  git tag -d \"v$v\" >/dev/null 2>&1 || true", "  true"),
    ("release-signal-does-not-ask-origin", REL, "      [ \"$tag_commit\" != \"$release_commit\" ] || die", "      true || die"),
    ("release-back-leaves-the-bak-file", REL, "  rm -f \"$plugin_json.bak\"\n  git checkout HEAD", "  git checkout HEAD"),
    ("release-takes-a-push-address", REL, "[ -z \"$(git config --get remote.origin.pushurl 2>/dev/null)\" ] || refuse", "true || refuse"),
    ("release-signal-does-not-put-back", REL, "        stop_before_the_commit \"a signal ended the release\"",
     "        die \"STOPPED: a signal ended the release, before the release commit, and no tag is made. The version files and the checksums are as the commit has them. Mend what failed, and run the same command again\""),
    ("release-line-after-the-pin-says-not-moved", REL,
     "and release-pin stopped. When its line before this one begins STOPPED, that line says where the marketplace is and what comes next. Else release-pin changed nothing: mend what its line names, and run",
     "and the marketplace is not moved: members stay on the release before. The line of release-pin before this one says why. When that is mended, run"),
    ("dry-run-cleanup-does-not-ignore", REL, "  tidy_dry_run() {\n    trap '' HUP INT TERM", "  tidy_dry_run() {\n    :"),
    ("dry-run-signal-trap-does-not-tidy", REL, "  trap 'tidy_dry_run; exit 1' HUP INT TERM", "  trap 'exit 1' HUP INT TERM"),
    # scripts/release-lib.sh
    ("lib-compares-as-text", LIB, "  [ \"$x3\" -gt \"$y3\" ]", "  [ \"$x3\" \\> \"$y3\" ]"),
    ("lib-second-number-as-text", LIB, "  [ \"$x2\" -gt \"$y2\" ] && return 0", "  [ \"$x2\" \\> \"$y2\" ] && return 0"),
    ("lib-first-number-as-text", LIB, "  [ \"$x1\" -gt \"$y1\" ] && return 0", "  [ \"$x1\" \\> \"$y1\" ] && return 0"),
    ("lib-higher-without-line-1", LIB, "  [ \"$x1\" -gt \"$y1\" ] && return 0\n", ""),
    ("lib-higher-without-line-2", LIB, "  [ \"$x1\" -lt \"$y1\" ] && return 1\n", ""),
    ("lib-higher-without-line-3", LIB, "  [ \"$x2\" -gt \"$y2\" ] && return 0\n", ""),
    ("lib-higher-without-line-4", LIB, "  [ \"$x2\" -lt \"$y2\" ] && return 1\n", ""),
    ("lib-0.0.0-is-a-release", LIB, "    [ \"$known\" != 0.0.0 ] || continue\n", ""),
    ("lib-another-name", LIB, "marketplace_repo=appshapes/tally", "marketplace_repo=appshapes/tallyx"),
    # scripts/checksums-check.sh and scripts/release-version.sh
    ("check-takes-v0.0.0", CHK, " | grep -Fxv v0.0.0", ""),
    ("check-takes-a-part-of-a-tag", CHK, "grep -Fxq \"$tag\"", "grep -Fq \"$tag\""),
    ("version-of-ten-digits", VER, "'^[0-9]{1,9}\\.[0-9]{1,9}\\.[0-9]{1,9}$'", "'^[0-9]+\\.[0-9]+\\.[0-9]+$'"),
    ("version-with-a-zero-before", VER, "if printf '%s\\n' \"$v\" | grep -Eq '(^|\\.)0[0-9]'; then", "if false; then"),
]


def one(clone, work, rule):
    name, path, old, new = rule
    tree = os.path.join(work, name)
    shutil.copytree(clone, tree, ignore=shutil.ignore_patterns(".git", "dist", ".ignored"), symlinks=True)
    target = os.path.join(tree, path)
    with open(target, encoding="utf-8") as f:
        text = f.read()
    if text.count(old) != 1:
        return name, "NOT APPLIED: the text is there %d times" % text.count(old), ""
    with open(target, "w", encoding="utf-8") as f:
        f.write(text.replace(old, new))
    env = dict(os.environ)
    for key in list(env):
        if key.startswith("CLAUDE") and key != "CLAUDE_CONFIG_DIR" or key == "AI_AGENT":
            del env[key]
    got = subprocess.run(["go", "test", "-count=1", "./cmd/tally"], cwd=tree, env=env, capture_output=True, text=True)
    with open(os.path.join(work, name + ".log"), "w", encoding="utf-8") as f:
        f.write(got.stdout + got.stderr)
    failed = sorted({line.split()[2] for line in got.stdout.splitlines() if line.startswith("--- FAIL:")})
    return name, "a test FAILS" if got.returncode != 0 else "EVERY TEST PASSES", " ".join(failed)[:300]


def main():
    clone, work = sys.argv[1], sys.argv[2]
    names = sys.argv[3:]
    rules = [r for r in RULES if not names or r[0] in names]
    if names and len(rules) != len(names):
        sys.exit("a name matches no rule")
    os.makedirs(work)
    with ThreadPoolExecutor(max_workers=4) as pool:
        for name, verdict, failed in pool.map(lambda r: one(clone, work, r), rules):
            print("%-44s %s  %s" % (name, verdict, failed), flush=True)


main()
