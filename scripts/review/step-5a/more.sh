#!/bin/sh
# Review of Step 5a: the start line, signals, a bad checksum, the odd cases. It removes no file; it ends the
# processes that it started. Run one at a time, and no other check with it: it finds its processes by their
# command line.
# usage: more.sh <work directory> <shell> <a tag for new directory names>
W=$(cd "$1" && pwd) || exit 1
shl=$2
tag=$3
cd "$W" || exit 1
L=plugin/bin/tally
run() { # run <home> <log> <extra env...> -- <args>
  h=$1; lg=$2; shift 2
  envs=
  while [ "$1" != -- ]; do envs="$envs $1"; shift; done
  shift
  # shellcheck disable=SC2086
  env -i HOME="$h" PATH="$W/standins:/usr/bin:/bin" STANDIN_LOG="$lg" CURL_FILE="$W/real-tally" $envs "$shl" "$L" "$@"
}
show() { B=$1/.local/state/tally/bin; echo "   bin holds [$(ls -A "$B" 2>&1 | tr '\n' ' ')] 9.9.9 holds [$(ls -A "$B/9.9.9" 2>&1 | tr '\n' ' ')]"; }
calls() { wc -l < "$1" | tr -d ' '; }

echo "=== $shl A. the start line against the binary's own"
H=$W/$tag-a; mkdir "$H"; : > "$H.log"
printf '{"session_id":"review-5a-%s","transcript_path":"%s/none.jsonl","cwd":"%s","hook_event_name":"SessionStart","source":"startup"}' "$tag" "$H" "$H" |
  env -i HOME="$H" PATH="/usr/bin:/bin" "$W/real-tally" hook SessionStart > "$H.binary-start" 2>"$H.binary-err"
echo "   binary: exit $? bytes $(wc -c < "$H.binary-start" | tr -d ' ') stderr $(wc -c < "$H.binary-err" | tr -d ' ')"
H2=$W/$tag-a2; mkdir "$H2"
printf '{}' | run "$H2" "$H.log" CURL_SLEEP=0 -- hook SessionStart > "$H.launcher-start"
if cmp -s "$H.binary-start" "$H.launcher-start"; then echo "   the two are equal, byte for byte"; else echo "   THE TWO DIFFER"; fi

echo "=== $shl B1. TERM to the background download"
H=$W/$tag-b1; mkdir "$H"; : > "$H.log"
printf '{}' | run "$H" "$H.log" CURL_SLEEP=30 -- hook SessionStart >/dev/null
sleep 1; show "$H"
pids=$(pgrep -f "$shl $L hook SessionStart")
echo "   background launcher processes: $(echo "$pids" | wc -w | tr -d ' ')"
for p in $pids; do kill -TERM "$p"; done
sleep 1; show "$H"
echo "   now the stand-in for curl ends:"
pkill -f "$W/standins/curl" ; sleep 1; show "$H"

echo "=== $shl B2. KILL to the background download, then a new session start, then a command"
H=$W/$tag-b2; mkdir "$H"; : > "$H.log"
printf '{}' | run "$H" "$H.log" CURL_SLEEP=30 -- hook SessionStart >/dev/null
sleep 1
for p in $(pgrep -f "$shl $L hook SessionStart"); do kill -KILL "$p"; done
pkill -KILL -f "$W/standins/curl"; sleep 1; show "$H"
out=$(printf '{}' | run "$H" "$H.log" CURL_SLEEP=0 -- hook SessionStart); echo "   second SessionStart: exit $? stdout bytes $(printf '%s' "$out" | wc -c | tr -d ' ') curl calls in all $(calls "$H.log")"
out=$(printf '{}' | run "$H" "$H.log" CURL_SLEEP=0 -- hook Stop); echo "   hook Stop: exit $? stdout bytes $(printf '%s' "$out" | wc -c | tr -d ' ')"
run "$H" "$H.log" CURL_SLEEP=0 -- version > "$H.cmd-out" 2> "$H.cmd-err" &
cmd=$!
sleep 3
waiting=$(pgrep -f "$shl $L version")
if [ -n "$waiting" ]; then
  echo "   the command still waits after 3 s (the lock is new); curl calls in all $(calls "$H.log")"
  # TERM goes to the launcher itself, not to the subshell of this script that started it.
  for p in $waiting; do kill -TERM "$p"; done
  wait "$cmd" 2>/dev/null; echo "   after TERM to the command: exit $?"
else
  wait "$cmd"; echo "   the command ended: exit $? out [$(cat "$H.cmd-out")] err [$(cat "$H.cmd-err")]"
fi
show "$H"

echo "=== $shl D. a file that does not match its checksum; and a curl that fails"
H=$W/$tag-d; mkdir "$H"; : > "$H.log"
run "$H" "$H.log" CURL_FILE="$W/dev-tally" -- version > "$H.out" 2> "$H.err"; echo "   exit $? stdout [$(cat "$H.out")] stderr lines $(wc -l < "$H.err" | tr -d ' '): $(sed "s|$W|<W>|g" "$H.err")"
show "$H"
run "$H" "$H.log" CURL_FAIL=1 -- version > "$H.out" 2> "$H.err"; echo "   exit $? stdout [$(cat "$H.out")] stderr: $(sed "s|$W|<W>|g" "$H.err")"
show "$H"
out=$(printf '{}' | run "$H" "$H.log" CURL_FILE="$W/dev-tally" -- hook SessionStart); code=$?; sleep 1; echo "   hook with a bad file: exit $code stdout bytes $(printf '%s' "$out" | wc -c | tr -d ' ')"; show "$H"

echo "=== $shl E. the odd cases"
H=$W/$tag-e; mkdir "$H"; : > "$H.log"
env -i PATH="$W/standins:/usr/bin:/bin" "$shl" "$L" version > "$H.out" 2> "$H.err"; echo "   no HOME, command: exit $? stderr [$(cat "$H.err")]"
out=$(env -i PATH="$W/standins:/usr/bin:/bin" "$shl" "$L" hook SessionStart 2> "$H.err" </dev/null); echo "   no HOME, hook: exit $? stdout bytes $(printf '%s' "$out" | wc -c | tr -d ' ') stderr bytes $(wc -c < "$H.err" | tr -d ' ')"
env -i HOME=relative/home PATH="$W/standins:/usr/bin:/bin" "$shl" "$L" version 2> "$H.err"; echo "   a HOME that is not absolute: exit $? stderr [$(cat "$H.err")]"
HS="$W/$tag e space"; mkdir "$HS"
run "$HS" "$H.log" CURL_SLEEP=0 -- version > "$H.out" 2> "$H.err"; echo "   a HOME with a space: exit $? stdout [$(cat "$H.out")] stderr [$(cat "$H.err")]"
mkdir "$W/$tag-links"; ln -s "$W/plugin/bin/tally" "$W/$tag-links/abs"; ln -s "../plugin/bin/tally" "$W/$tag-links/rel"
for k in abs rel; do
  o=$(env -i HOME="$HS" PATH="$W/standins:/usr/bin:/bin" STANDIN_LOG="$H.log" "$shl" "$W/$tag-links/$k" version 2>&1); echo "   through the link $k: exit $? [$o]"
done
o=$(cd "$W/plugin/bin" && env -i HOME="$HS" PATH="$W/standins:/usr/bin:/bin" STANDIN_LOG="$H.log" "$shl" tally version 2>&1); echo "   as 'tally' with no slash, from its own directory: exit $? [$o]"
o=$(printf 'the stdin\n' | env -i HOME="$HS" PATH="$W/standins:/usr/bin:/bin" STANDIN_LOG="$H.log" CURL_FILE="$W/real-tally" "$shl" "$L" report 2>&1 | tail -1); echo "   warm, report's last line: [$o]"

echo "=== $shl G. the developer's pointer comes first"
mkdir -p "$HS/.local/state/tally"; printf '%s\n' "$W/dev-tally" > "$HS/.local/state/tally/dev-binary"
o=$(env -i HOME="$HS" PATH="$W/standins:/usr/bin:/bin" STANDIN_LOG="$H.log" CURL_FILE="$W/real-tally" "$shl" "$L" version 2>&1); echo "   with the pointer: [$o]"
ln -s "$HS/.local/state/tally/dev-binary" "$HS/.local/state/tally/dev-link"
echo "   curl calls in this part: $(calls "$H.log")"
