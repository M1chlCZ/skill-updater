#!/usr/bin/env bash
set -euo pipefail

fixture=$(mktemp -d "${TMPDIR:-/tmp}/skillup-smoke.XXXXXX")
trap 'rm -rf "$fixture"' EXIT

go build -o "$fixture/skillup" ./cmd/skillup

help_output=$("$fixture/skillup" --help 2>&1)
printf '%s\n' "$help_output"
grep -Fq 'Usage: skillup' <<< "$help_output"

skill_dir="$fixture/.agents/skills/smoke-demo"
mkdir -p "$skill_dir"
printf '%s\n' '---' 'name: smoke-demo' 'description: CLI smoke test fixture.' '---' > "$skill_dir/SKILL.md"

check_output=$(env HOME="$fixture" CODEX_HOME="$fixture/.codex" \
    CLAUDE_CONFIG_DIR="$fixture/.claude" XDG_STATE_HOME="$fixture/state" \
    "$fixture/skillup" --check)
printf '%s\n' "$check_output"
grep -Eq '^Skipped[[:space:]]+smoke-demo[[:space:]]+\|' <<< "$check_output"
grep -Eq '^1 skills? · .* · 1 skipped · 0 errors$' <<< "$check_output"
