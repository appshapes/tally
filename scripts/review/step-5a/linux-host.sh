#!/bin/sh
# Review of Step 5a: build a Linux stand-in release and run linux.sh in two containers: Debian, whose sh is
# dash with the GNU tools, and Alpine, whose sh and tools are busybox.
# usage: linux-host.sh <the work directory that setup.sh made>
# It needs Docker. It writes only inside the work directory, and each container's own /tmp.
W=$(cd "$1" && pwd) || exit 1
here=$(cd "$(dirname "$0")" && pwd)
repo=$(cd "$here/../../.." && pwd)
carch=$(docker info --format '{{.Architecture}}')
case $carch in x86_64) carch=amd64 ;; aarch64) carch=arm64 ;; esac
echo "container arch: $carch"
(cd "$repo" && CGO_ENABLED=0 GOOS=linux GOARCH=$carch go build -ldflags "-X main.version=9.9.9" -o "$W/real-tally-linux" ./cmd/tally) || exit 1
mkdir -p "$W/linux-bin"
cp "$repo/plugin/bin/tally" "$W/linux-bin/tally"
printf '9.9.9\n' > "$W/linux-bin/VERSION"
sum=$(shasum -a 256 "$W/real-tally-linux")
printf '%s  tally_9.9.9_linux_%s\n' "${sum%% *}" "$carch" > "$W/linux-bin/checksums.txt"
for img in debian:stable-slim alpine:3; do
  echo "######## $img"
  docker run --rm -v "$W:/w:ro" -v "$W/linux-bin:/l:ro" -v "$here:/s:ro" "$img" sh /s/linux.sh 2>&1 | tail -24
done
