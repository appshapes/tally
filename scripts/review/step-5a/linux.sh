#!/bin/sh
# Review of Step 5a, inside a Linux container. /w is the work directory, read-only; /l is a copy of plugin/bin
# for Linux with a VERSION and a checksums.txt of its own. Everything is written under /tmp of the container.
L=/l/tally
log=/tmp/curl.log; : > "$log"
echo "sh is: $(readlink -f /bin/sh); uname: $(uname -sm)"
run() { h=$1; shift; env -i HOME="$h" PATH="/w/standins:/usr/bin:/bin" STANDIN_LOG="$log" CURL_FILE=/w/real-tally-linux "$@"; }
mine() { n=0; for f in /proc/[0-9]*/cmdline; do if tr '\0' ' ' < "$f" 2>/dev/null | grep -q '/l/tally hook SessionStart'; then n=$((n + 1)); fi; done; echo "$n"; }
show() { B=$1/.local/state/tally/bin; echo "   bin [$(ls -A "$B" 2>&1 | tr '\n' ' ')] 9.9.9 [$(ls -A "$B/9.9.9" 2>&1 | tr '\n' ' ')]"; }

mkdir /tmp/h1
t0=$(date +%s)
out=$(printf '{}' | run /tmp/h1 CURL_SLEEP=3 sh "$L" hook SessionStart 2>/tmp/err1); code=$?
t1=$(date +%s)
echo "cold hook SessionStart through a pipe: exit $code, whole seconds $((t1 - t0)), stdout bytes $(printf '%s' "$out" | wc -c), stderr bytes $(wc -c < /tmp/err1)"
echo "launcher processes at once (the background download): $(mine)"
show /tmp/h1
sleep 4
show /tmp/h1
echo "launcher processes left: $(mine)"
stat -c '%a %n' /tmp/h1/.local/state/tally/bin /tmp/h1/.local/state/tally/bin/9.9.9 /tmp/h1/.local/state/tally/bin/9.9.9/tally
echo "warm: [$(run /tmp/h1 sh "$L" version 2>&1)] curl calls $(wc -l < "$log")"
sed 's/^/   curl got: /' "$log"

mkdir /tmp/h2
echo "cold command: [$(run /tmp/h2 CURL_SLEEP=0 sh "$L" version 2>&1)]"
show /tmp/h2

mkdir /tmp/h3
run /tmp/h3 CURL_FILE=/w/dev-tally sh "$L" version >/tmp/o3 2>/tmp/e3; echo "a file that does not match: exit $? [$(cat /tmp/e3)]"
show /tmp/h3

mkdir -p /tmp/h4/.local/state/tally/bin/9.9.9.lock
touch -d "@$(( $(date +%s) - 690 ))" /tmp/h4/.local/state/tally/bin/9.9.9.lock
echo "a lock of 11 min 30 s, then a command: [$(run /tmp/h4 CURL_SLEEP=0 sh "$L" version 2>&1)]"
show /tmp/h4

mkdir /tmp/links; ln -s /l/tally /tmp/links/abs; ln -s ../../l/tally /tmp/links/rel
echo "through links: [$(run /tmp/h2 sh /tmp/links/abs version 2>&1)] [$(run /tmp/h2 sh /tmp/links/rel version 2>&1)]"
env -i HOME=/tmp/h5 PATH=/usr/bin:/bin sh "$L" version > /tmp/o5 2>&1; echo "no curl on PATH: exit $? [$(cat /tmp/o5)]"
