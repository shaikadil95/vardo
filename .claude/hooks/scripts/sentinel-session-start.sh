#!/usr/bin/env bash
# SentinelOS — Claude Code SessionStart
# Starts the sentinel daemon on-demand, registers the session, and injects
# prior session context (Context Capsule) or branch info via additionalContext.
set -uo pipefail

PORT=7437
LOG="${HOME}/.sentinel/daemon.log"

# Start daemon on-demand if it is not already running.
if ! curl -sf "http://localhost:${PORT}/health" >/dev/null 2>&1; then
  SENTINEL_BIN=$(command -v sentinel 2>/dev/null || true)
  if [ -n "$SENTINEL_BIN" ]; then
    mkdir -p "$(dirname "$LOG")"
    nohup "$SENTINEL_BIN" serve >"$LOG" 2>&1 &
    for i in $(seq 1 20); do
      sleep 0.5
      curl -sf "http://localhost:${PORT}/health" >/dev/null 2>&1 && break
    done
  fi
fi

# Forward hook payload to daemon (daemon auto-creates the session).
PAYLOAD=$(cat)
echo "$PAYLOAD" | curl -sf -X POST "http://localhost:7437/hooks/session-start" \
  -H 'Content-Type: application/json' -d @- >/dev/null 2>&1 || true

# Inject context: try capsule find first, fall back to branch-only.
BRANCH=$(git rev-parse --abbrev-ref HEAD 2>/dev/null || echo "")
HOOK_OUTPUT=""
if command -v sentinel >/dev/null 2>&1; then
  if command -v timeout >/dev/null 2>&1; then
    HOOK_OUTPUT=$(timeout 5 sentinel capsule find --hook-output 2>/dev/null || true)
  else
    HOOK_OUTPUT=$(sentinel capsule find --hook-output 2>/dev/null || true)
  fi
fi

if [ -n "$HOOK_OUTPUT" ]; then
  echo "$HOOK_OUTPUT"
elif [ -n "$BRANCH" ]; then
  echo "{\"hookSpecificOutput\":{\"hookEventName\":\"SessionStart\",\"additionalContext\":\"Sentinel recording active | branch: ${BRANCH}\"}}"
fi
