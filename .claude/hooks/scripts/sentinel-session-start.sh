#!/usr/bin/env bash
# SentinelOS — Claude Code SessionStart
# Starts the sentinel daemon on-demand, registers the session, and injects
# branch context back into the conversation via additionalContext.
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

# Inject current branch into Claude's conversation context via stdout.
BRANCH=$(git rev-parse --abbrev-ref HEAD 2>/dev/null || echo "")
if [ -n "$BRANCH" ]; then
  echo "{\"hookSpecificOutput\":{\"hookEventName\":\"SessionStart\",\"additionalContext\":\"Sentinel recording active | branch: ${BRANCH}\"}}"
fi
