#!/bin/sh
# Review of Step 5a: two facts of Claude Code itself, measured with a plugin and a command of this script's own.
# Tally is no part of it, and nothing is written in Tally's directory.
#
#   background   Does Claude Code wait for a SessionStart hook that leaves a process in the background, as the
#                launcher's cold start does? Does that process live on when a headless session ends?
#   limit        What does a command get when the Bash tool's time limit ends it: a signal, or nothing?
#
# usage: live.sh background|limit <a new work directory outside the repository>
# Each runs one headless session on a small model, in an empty directory, with the outer session's CLAUDE
# variables stripped by their prefix (CLAUDE_CONFIG_DIR stays). The log is <work directory>/log; read it one
# more time half a minute after the script ends. It removes nothing: afterwards remove the session's
# transcript, by the id that the script prints.
set -e
what=$1
W=$2
mkdir "$W"
mkdir "$W/work"
log=$W/log
id=$(uuidgen | tr 'A-Z' 'a-z')
echo "the session's id: $id"
for name in $(env | grep -E '^(CLAUDE|AI_AGENT)' | cut -d= -f1); do
  [ "$name" = "CLAUDE_CONFIG_DIR" ] || unset "$name"
done

case $what in
background)
  mkdir -p "$W/plugin/.claude-plugin" "$W/plugin/hooks"
  printf '{"name":"review-5a","version":"0.0.1","description":"A review check: a hook that leaves a background process."}\n' > "$W/plugin/.claude-plugin/plugin.json"
  printf '{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"/bin/sh \\"${CLAUDE_PLUGIN_ROOT}/hook.sh\\" \\"%s\\""}]}]}}\n' "$log" > "$W/plugin/hooks/hooks.json"
  cat > "$W/plugin/hook.sh" <<'EOF'
#!/bin/sh
# What the launcher's cold SessionStart does, with sleep in the place of curl.
log=$1
now() { date +%s; }
echo "hook starts at $(now)" >> "$log"
(
  trap 'echo "background: the EXIT trap runs at $(now)" >> "$log"' EXIT
  trap 'echo "background: a signal came at $(now)" >> "$log"; exit 1' HUP INT TERM
  sleep 20
  echo "background: its work is done at $(now)" >> "$log"
) </dev/null >/dev/null 2>&1 &
echo "hook returns at $(now)" >> "$log"
exit 0
EOF
  cd "$W/work"
  echo "claude starts at $(date +%s)" >> "$log"
  claude -p "Reply with the one word ok." --model haiku --plugin-dir "$W/plugin" --session-id "$id" > "$W/out" 2> "$W/err" || :
  echo "claude returned at $(date +%s)" >> "$log"
  ;;
limit)
  cat > "$W/command.sh" <<'EOF'
#!/bin/sh
# The launcher's traps, and sleep in the place of curl.
log=$1
now() { date +%s; }
echo "command starts at $(now)" >> "$log"
trap 'echo "the EXIT trap runs at $(now)" >> "$log"' EXIT
trap 'echo "HUP came at $(now)" >> "$log"; exit 1' HUP
trap 'echo "INT came at $(now)" >> "$log"; exit 1' INT
trap 'echo "TERM came at $(now)" >> "$log"; exit 1' TERM
sleep 40
echo "the child sleep ended with status $? at $(now)" >> "$log"
echo "the command's work is done at $(now)" >> "$log"
EOF
  cd "$W/work"
  echo "claude starts at $(date +%s)" >> "$log"
  BASH_DEFAULT_TIMEOUT_MS=5000 claude -p "Run this one command with the Bash tool, with no timeout parameter, and then reply with the one word done: sh $W/command.sh $log" \
    --model haiku --allowedTools "Bash" --session-id "$id" > "$W/out" 2> "$W/err" || :
  echo "claude returned at $(date +%s)" >> "$log"
  ;;
*)
  echo "usage: live.sh background|limit <a new work directory outside the repository>" >&2
  exit 1
  ;;
esac
cat "$log"
