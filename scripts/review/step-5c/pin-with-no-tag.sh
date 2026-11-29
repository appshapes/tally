#!/bin/sh
# Review of Step 5c.1: release-pin by itself, in a clone that does not have the release's tag.
# The origin is a bare repository on the disk. git can use the protocol `file` alone.
# `make push` is a stand-in with the chain of the real one, without go vet and the tests:
# git pull --no-edit, scripts/checksums-check.sh, git add, git commit, git push.
# usage: pin-with-no-tag.sh <a new work directory> <this checkout>
# It writes only inside the work directory. It pushes to the bare repository there, and to no other place.
set -eu
W=$1
src=$2
mkdir "$W" "$W/tools"
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_SYSTEM=/dev/null GIT_ALLOW_PROTOCOL=file
addr=https://github.com/appshapes/tally.git
git clone -q --bare "$src" "$W/o.git"
git -C "$W/o.git" for-each-ref --format='%(refname)' refs/tags | while read -r r; do git -C "$W/o.git" update-ref -d "$r"; done
mk() {
  git clone -q "$W/o.git" "$1"
  git -C "$1" config user.name "A review of Tally"
  git -C "$1" config user.email review@example.invalid
  git -C "$1" remote set-url origin "$addr"
  git -C "$1" config "url.$W/o.git.insteadOf" "$addr"
}
cat > "$W/tools/gh" <<'GH'
#!/bin/sh
[ "$1" = api ] && { echo "false 5"; exit 0; }
echo "gh stand-in: unknown call: $*" >&2; exit 1
GH
cat > "$W/tools/make" <<'MK'
#!/bin/sh
if [ "$1" = push ]; then
  git pull --no-edit || exit 1
  echo "tags here after the pull: [$(git tag -l | tr '\n' ' ')]"
  sh scripts/checksums-check.sh || exit 1
  git add -A && git commit -q -m "${2#message=}" && git push -q
  exit
fi
exec /usr/bin/make "$@"
MK
chmod +x "$W/tools/gh" "$W/tools/make"
# The release 0.0.1, by hand, in clone a.
mk "$W/a"
cd "$W/a"
printf '0.0.1\n' > plugin/bin/VERSION
sed -i.bak -E 's/^([[:space:]]*"version":[[:space:]]*)"[^"]*"/\1"0.0.1"/' plugin/.claude-plugin/plugin.json
rm -f plugin/.claude-plugin/plugin.json.bak
/usr/bin/make cross version=0.0.1 >/dev/null
cp dist/checksums.txt plugin/bin/checksums.txt
git add -A
git commit -q -m "542: Release 0.0.1"
git push -q origin master
# Clone b has the release commit, and no tag.
mk "$W/b"
git tag -a v0.0.1 -m v0.0.1
git push -q origin v0.0.1
cd "$W/b"
echo "tags in clone b before: [$(git tag -l | tr '\n' ' ')]"
set +e
PATH="$W/tools:$PATH" work_item=542 sh scripts/release-pin.sh 0.0.1
echo "release-pin exit=$?"
echo "tags in clone b after: [$(git tag -l | tr '\n' ' ')]"
echo "origin's master: $(git ls-remote origin refs/heads/master | cut -c1-12), HEAD here: $(git rev-parse HEAD | cut -c1-12), status: [$(git status --porcelain)]"
git log -1 --format=%s
