#!/bin/sh
# Review of Step 5a.1: a signal that comes in the middle of `tidy`, every time and with no load.
# A stand-in sends TERM to the shell that called it. The stand-in for `curl` fails, so the background download
# of a cold `hook SessionStart` comes to its end and its EXIT trap runs `tidy`.
#   rm      The stand-in for `rm` sends TERM when the call removes the download's new file, and then removes
#           the file. The signal comes before the lock is removed: a launcher whose signal trap is `exit 1`
#           and whose `tidy` does not ignore the signal leaves the lock.
#   rmdir   The stand-in for `rmdir` removes the lock and then sends TERM. The signal comes after the lock is
#           removed and before `tidy` knows it: a launcher whose signal trap runs `tidy` again calls `rmdir`
#           a second time, on a lock that is no longer its own. One call is right.
# usage: signal-in-tidy.sh <the work directory that setup.sh made> <shell> <plugin bin directory> <a new tag> rm|rmdir
# It writes only inside the work directory and removes nothing there but the files of its own run.
W=$(cd "$1" && pwd) || exit 1
shl=$2
bin=$3
what=$5
H=$W/tidy-$4
mkdir "$H" "$H/standins" || exit 1
cp "$W/standins/curl" "$H/standins/curl"
case $what in
rm)
  cat > "$H/standins/rm" <<'EOF'
#!/bin/sh
case "$*" in *.tally.[A-Za-z0-9]*) kill -TERM "$PPID" ;; esac
exec /bin/rm "$@"
EOF
  ;;
rmdir)
  cat > "$H/standins/rmdir" <<'EOF'
#!/bin/sh
case "$*" in
*.lock)
  printf 'rmdir\n' >> "$HOME/rmdir.log"
  /bin/rmdir "$@"
  kill -TERM "$PPID"
  exit 0
  ;;
esac
exec /bin/rmdir "$@"
EOF
  ;;
*)
  echo "usage: signal-in-tidy.sh <work directory> <shell> <plugin bin directory> <a new tag> rm|rmdir" >&2
  exit 1
  ;;
esac
chmod +x "$H/standins/$what"
: > "$H/rmdir.log"
printf '{"session_id":"s1","hook_event_name":"SessionStart","source":"startup"}' |
  env -i HOME="$H" PATH="$H/standins:/usr/bin:/bin" STANDIN_LOG="$H/curl.log" CURL_FAIL=1 CURL_FILE="$W/real-tally" \
    "$shl" "$bin/tally" hook SessionStart >/dev/null 2>&1
sleep 3
B=$H/.local/state/tally/bin
echo "$4 $shl $what: bin holds [$(ls -A "$B" | tr '\n' ' ')] and 9.9.9 holds [$(ls -A "$B/9.9.9" | tr '\n' ' ')]; calls of rmdir on the lock: $(wc -l < "$H/rmdir.log" | tr -d ' ')"
