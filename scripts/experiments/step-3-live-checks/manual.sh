#!/bin/bash
# Step 3 of Tally's plan: the two checks that need a person at the keyboard (the Esc key and /clear).
# It starts Claude Code in an empty directory with Tally's plugin and with the logging plugin of experiment E1.
# The log holds field names, ids, sizes and times: never a prompt or a reply.
set -e
repo="$(cd "$(dirname "$0")/../../.." && pwd)"
out="$repo/.ignored/manual"
mkdir -p "$out/work"
# The plugin's launcher runs the binary of this checkout: `make dev-off` takes that away again.
(cd "$repo" && make dev-on)
cd "$out/work"
for name in $(env | grep -E '^(CLAUDE|AI_AGENT)' | cut -d= -f1); do
  [ "$name" = "CLAUDE_CONFIG_DIR" ] || unset "$name"
done
export TALLY_E1_LOG="$out/hooks.jsonl"
exec claude --model sonnet --plugin-dir "$repo/plugin" --plugin-dir "$repo/scripts/experiments/E1-what-a-hook-sees/plugin"
