#!/bin/bash
# Experiment E2 of appshapes/tally, the terminal cases: starts Claude Code in an empty directory, in the
# permission mode `default`, with Tally's plugin and this experiment's logging plugin.
# usage: terminal.sh <output directory outside the repository>
# It is started inside tmux by terminal.py, which types the prompts and the keys. The log holds field names,
# ids, sizes and times: never a prompt or a reply.
set -e
here="$(cd "$(dirname "$0")" && pwd)"
repo="$(cd "$here/../../.." && pwd)"
out="$1"
mkdir -p "$out/work"
# The plugin's launcher runs the binary of this checkout: `make dev-off` takes that away again.
(cd "$repo" && make dev-on >/dev/null)
cd "$out/work"
for name in $(env | grep -E '^(CLAUDE|AI_AGENT)' | cut -d= -f1); do
  [ "$name" = "CLAUDE_CONFIG_DIR" ] || unset "$name"
done
export TALLY_E2_LOG="$out/hooks.jsonl"
exec claude --model sonnet --permission-mode default --plugin-dir "$repo/plugin" --plugin-dir "$here/plugin"
