#!/usr/bin/env bash
# SentinelOS — Claude Code SessionEnd
set -uo pipefail
curl -sf -X POST "http://localhost:7437/hooks/session-end" \
  -H 'Content-Type: application/json' -d @- >/dev/null 2>&1 || true
