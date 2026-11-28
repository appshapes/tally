#!/bin/sh
# Review of Step 5a: a work directory with a stand-in release 9.9.9 of this checkout, for the other scripts here.
# usage: setup.sh <a new work directory outside the repository>
# It writes only inside the work directory. No request leaves the machine: `curl` is a stand-in.
set -e
W=$1
here=$(cd "$(dirname "$0")" && pwd)
repo=$(cd "$here/../../.." && pwd)
mkdir "$W"
W=$(cd "$W" && pwd)
mkdir "$W/plugin" "$W/standins"
cp -R "$repo/plugin/bin" "$W/plugin/bin"
(cd "$repo" && go build -ldflags "-X main.version=9.9.9" -o "$W/real-tally" ./cmd/tally && go build -o "$W/dev-tally" ./cmd/tally)
printf '9.9.9\n' > "$W/plugin/bin/VERSION"
os=$(uname -s | tr 'A-Z' 'a-z')
arch=$(uname -m)
case $arch in x86_64) arch=amd64 ;; aarch64) arch=arm64 ;; esac
sum=$(shasum -a 256 "$W/real-tally")
printf '%s  tally_9.9.9_%s_%s\n' "${sum%% *}" "$os" "$arch" > "$W/plugin/bin/checksums.txt"
cat > "$W/standins/curl" <<'EOF'
#!/bin/sh
# A stand-in for curl: it writes its arguments to a log, waits, and copies a file to the place after -o.
printf '%s\n' "$*" >> "$STANDIN_LOG"
out=
prev=
for a in "$@"; do [ "$prev" = "-o" ] && out=$a; prev=$a; done
sleep "${CURL_SLEEP:-0}"
[ "${CURL_FAIL:-0}" = 1 ] && exit 22
cat "${CURL_FILE}" > "$out"
EOF
chmod +x "$W/standins/curl"
echo "setup: $W has the stand-in release 9.9.9 for ${os}/${arch}"
