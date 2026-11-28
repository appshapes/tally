#!/bin/sh
# Review of Step 5a: a cold `hook SessionStart` through a pipe, with one shell.
# usage: cold.sh <work directory> <shell> <name of a new home directory>
# It removes nothing: each run gets a home directory of its own. Run one at a time: it counts the launcher's
# processes by their command line.
W=$(cd "$1" && pwd) || exit 1
shl=$2
H=$W/$3
mkdir "$H" || exit 1
log=$W/$3.curl.log
: > "$log"
now() { python3 -I -c 'import time; print(time.time())'; }
cd "$W" || exit 1
echo "=== $shl: cold hook SessionStart, stdout through a pipe, the stand-in for curl takes 3 seconds"
t0=$(now)
out=$(printf '{"session_id":"s1","hook_event_name":"SessionStart","source":"startup"}' |
  env -i HOME="$H" PATH="$W/standins:/usr/bin:/bin" STANDIN_LOG="$log" CURL_SLEEP=3 CURL_FILE="$W/real-tally" \
    "$shl" plugin/bin/tally hook SessionStart 2>"$W/$3.err")
code=$?
t1=$(now)
python3 -I -c "print('exit', $code, 'seconds %.2f' % ($t1-$t0))"
printf '%s\n' "$out" > "$W/$3.start"
echo "stdout bytes: $(wc -c < "$W/$3.start")  stderr bytes: $(wc -c < "$W/$3.err")"
B=$H/.local/state/tally/bin
mine() { pgrep -f "$shl plugin/bin/tally hook SessionStart" | wc -l | tr -d ' '; }
echo "launcher processes at once (the background download): $(mine)"
echo "at once: bin holds [$(ls -A "$B" 2>&1 | tr '\n' ' ')] and 9.9.9 holds [$(ls -A "$B/9.9.9" 2>&1 | tr '\n' ' ')]"
sleep 4
echo "after 4 s: bin holds [$(ls -A "$B" | tr '\n' ' ')] and 9.9.9 holds [$(ls -A "$B/9.9.9" | tr '\n' ' ')]"
stat -f '%Sp %N' "$H/.local" "$H/.local/state" "$H/.local/state/tally" "$B" "$B/9.9.9" "$B/9.9.9/tally" | sed "s|$W/||"
echo "curl calls: $(wc -l < "$log" | tr -d ' ')"
sed "s|$W|<W>|g" "$log"
echo "launcher processes left: $(mine)"
echo "warm now: $(env -i HOME="$H" PATH="$W/standins:/usr/bin:/bin" STANDIN_LOG="$log" "$shl" plugin/bin/tally version) ; curl calls: $(wc -l < "$log" | tr -d ' ')"
