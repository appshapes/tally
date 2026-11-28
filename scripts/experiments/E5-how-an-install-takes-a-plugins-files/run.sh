#!/bin/sh
# Experiment E5 of appshapes/tally: from which commit a Claude Code install takes a plugin's files.
#
# usage: run.sh <a scratch directory outside the repository>
#
# It needs push access to this repository. It makes four branches there, experiment/e5-dev, -stable, -pin and
# -mig, that hold nothing but a throwaway marketplace with one plugin, `probe`, which has one skill and does
# nothing. It adds each marketplace in a Claude Code configuration directory of its own, under the scratch
# directory, so the member's own configuration is not touched, and it calls no model. At the end it deletes the
# four branches and the configuration directories. It prints, after each step, the version and the commit that
# Claude Code recorded for the install and the `rev:` line of the skill it cached.
set -eu

scratch=$1
repo_url=$(git -C "$(dirname "$0")" remote get-url origin)
slug=$(printf '%s\n' "$repo_url" | sed -E 's#^(git@github\.com:|https://github\.com/)##; s#\.git$##')
mkdir -p "$scratch"
git clone -q "$repo_url" "$scratch/repo"
cd "$scratch/repo"

cc() { # <configuration directory> <claude arguments...>
  cfg=$1; shift
  env -i HOME="$HOME" PATH="$PATH" SSH_AUTH_SOCK="${SSH_AUTH_SOCK:-}" CLAUDE_CONFIG_DIR="$scratch/$cfg" claude "$@" 2>&1 | tail -n 1
}

state() { # <configuration directory>
  python3 - "$scratch/$1" <<'PY'
import glob, json, os, sys
d = sys.argv[1]
plugins = json.load(open(os.path.join(d, "plugins", "installed_plugins.json"))).get("plugins", {})
for name, entries in plugins.items():
    for e in entries:
        print("   installed %s: version %s, commit %s" % (name, e.get("version"), (e.get("gitCommitSha") or "")[:7]))
newest = sorted(glob.glob(os.path.join(d, "plugins", "cache", "*", "*", "*", "skills", "hello", "SKILL.md")))[-1:]
for f in newest:
    print("   newest cached skill: %s" % open(f).read().strip().splitlines()[-1])
PY
}

probe() { # <rev> <version>
  printf -- '---\nname: hello\ndescription: A probe of experiment E5. It does nothing.\n---\n\nrev: %s\n' "$1" > probe/skills/hello/SKILL.md
  printf '{"name": "probe", "version": "%s", "description": "A probe of experiment E5. It does nothing."}\n' "$2" > probe/.claude-plugin/plugin.json
}

relative() { # <marketplace name>
  printf '{"name": "%s", "owner": {"name": "appshapes"}, "plugins": [{"name": "probe", "source": "./probe", "description": "A probe of experiment E5. It does nothing."}]}\n' "$1" > .claude-plugin/marketplace.json
}

pinned() { # <marketplace name> <commit>
  printf '{"name": "%s", "owner": {"name": "appshapes"}, "plugins": [{"name": "probe", "source": {"source": "git-subdir", "url": "%s", "path": "probe", "sha": "%s"}, "description": "A probe of experiment E5. It does nothing."}]}\n' "$1" "$repo_url" "$2" > .claude-plugin/marketplace.json
}

save() { git add -A && git commit -q -m "538: Experiment E5: $1" && git rev-parse HEAD; }

# ---- a marketplace that members add at a branch which moves only at a release -------------------------------
git checkout -q --orphan experiment/e5-dev
git rm -rfq .
mkdir -p .claude-plugin probe/.claude-plugin probe/skills/hello
relative probe-e5; probe A 0.1.0
A=$(save "commit A")
git branch experiment/e5-stable
git push -q origin experiment/e5-dev experiment/e5-stable
echo "1. added at the stable branch, and installed"
cc cfg1 plugin marketplace add "$slug#experiment/e5-stable"; cc cfg1 plugin install probe@probe-e5; state cfg1

probe B 0.1.0; save "commit B" > /dev/null
git push -q origin experiment/e5-dev
echo "2. commit B on the dev branch alone"
cc cfg1 plugin marketplace update probe-e5; cc cfg1 plugin update probe@probe-e5; state cfg1

probe C 0.2.0; C=$(save "commit C")
git branch -f experiment/e5-stable experiment/e5-dev
git push -q origin experiment/e5-dev experiment/e5-stable
echo "3. commit C with a new version, and the stable branch moved to it"
cc cfg1 plugin marketplace update probe-e5; cc cfg1 plugin update probe@probe-e5; state cfg1

probe D 0.2.0; D=$(save "commit D")
git branch -f experiment/e5-stable experiment/e5-dev
git push -q origin experiment/e5-dev experiment/e5-stable
echo "4. commit D with the same version, and the stable branch moved to it"
cc cfg1 plugin marketplace update probe-e5; cc cfg1 plugin update probe@probe-e5; state cfg1

# ---- a marketplace whose entry pins the plugin to a commit of the same repository ---------------------------
git checkout -q -b experiment/e5-pin experiment/e5-dev
pinned probe-e5-pin "$A"; save "the entry is pinned to commit A" > /dev/null
git push -q origin experiment/e5-pin
echo "5a. the branch's own probe is rev D; the entry is pinned to commit A"
cc cfg2 plugin marketplace add "$slug#experiment/e5-pin"; cc cfg2 plugin install probe@probe-e5-pin; state cfg2

pinned probe-e5-pin "$C"; save "the entry is pinned to commit C" > /dev/null
git push -q origin experiment/e5-pin
echo "5b. the entry is pinned to commit C, which has a new version"
cc cfg2 plugin marketplace update probe-e5-pin; cc cfg2 plugin update probe@probe-e5-pin; state cfg2

pinned probe-e5-pin "$D"; save "the entry is pinned to commit D" > /dev/null
git push -q origin experiment/e5-pin
echo "5c. the entry is pinned to commit D, which has the same version"
cc cfg2 plugin marketplace update probe-e5-pin; cc cfg2 plugin update probe@probe-e5-pin; state cfg2

# ---- an install from a relative entry, and then the entry becomes a pin -------------------------------------
git checkout -q -b experiment/e5-mig "$A"
relative probe-e5-mig; save "a relative entry" > /dev/null
git push -q origin experiment/e5-mig
echo "5d. an install from a relative entry"
cc cfg3 plugin marketplace add "$slug#experiment/e5-mig"; cc cfg3 plugin install probe@probe-e5-mig; state cfg3

pinned probe-e5-mig "$C"; probe TIP 0.3.0; save "the entry becomes a pin to commit C" > /dev/null
git push -q origin experiment/e5-mig
echo "    then its entry becomes a pin to commit C, while the branch's own probe says 0.3.0 and rev TIP"
cc cfg3 plugin marketplace update probe-e5-mig; cc cfg3 plugin update probe@probe-e5-mig; state cfg3

# ---- remove what the experiment made -----------------------------------------------------------------------
git push -q origin --delete experiment/e5-dev experiment/e5-stable experiment/e5-pin experiment/e5-mig
rm -rf "$scratch/cfg1" "$scratch/cfg2" "$scratch/cfg3"
echo "the four branches and the three configuration directories are removed"
