---
layout: default
title: Hook Integration
nav_order: 4
---

# Hook Integration
{: .no_toc }

How SentinelOS integrates with AI agent hook systems to capture actions in real time.

## Table of contents
{: .no_toc .text-delta }

1. TOC
{:toc}

---

## Overview

When the sentinel daemon is running, AI agents call SentinelOS over HTTP at every tool-use boundary. The daemon is **started automatically** by the SessionStart hook script — you never need to run `sentinel serve` manually.

```
Agent                        SentinelOS Daemon
  │                               │
  │── SessionStart (bash script) ▶│  0. script starts daemon on-demand if not running
  │                               │  1. decode + create session record
  │◀── { continue: true } ────── │     (Claude only: additionalContext with branch info)
  │                               │
  │── PreToolUse POST ──────────▶ │  1. decode + detect agent type
  │                               │  2. normalize → ActionRequest
  │                               │  3. classify risk
  │                               │  4. evaluate policy (currently: always allow)
  │◀── { decision: "allow" } ──── │
  │                               │
  │  [runs the tool]              │
  │                               │
  │── PostToolUse POST ─────────▶ │  1. decode + normalize
  │                               │  2. resolve active session
  │                               │  3. persist ActionRequest to bbolt
  │◀── { status: "recorded" } ─── │
```

---

## Multi-Agent Protocol Normalization

Different agents send hook payloads in different JSON formats. SentinelOS auto-detects the agent by inspecting raw JSON keys before unmarshalling:

| JSON key present | Detected agent |
|-----------------|----------------|
| `hook_event_name` | Claude Code |
| `toolName` (camelCase) | Copilot CLI |
| Neither | Unknown (treated as Claude Code) |

After detection, the payload is normalized into a single canonical `HookEvent` struct. For Copilot CLI, camelCase field names (`toolName`, `toolInput`, `sessionId`, `agentId`) are explicitly remapped to the canonical snake_case names.

---

## Claude Code Integration

### Hook Configuration

`sentinel init` writes (or merges into) `.claude/settings.json` and creates two bash scripts in `.claude/hooks/scripts/`:

```json
{
  "hooks": {
    "PreToolUse": [
      { "matcher": "", "hooks": [{ "type": "http", "url": "http://localhost:7437/hooks/pre-tool-use", "timeout": 5 }] }
    ],
    "PostToolUse": [
      { "matcher": "", "hooks": [{ "type": "http", "url": "http://localhost:7437/hooks/post-tool-use", "timeout": 5 }] }
    ],
    "SessionStart": [
      { "matcher": "", "hooks": [{ "type": "command", "command": "bash .claude/hooks/scripts/sentinel-session-start.sh", "timeout": 15 }] }
    ],
    "SessionEnd": [
      { "matcher": "", "hooks": [{ "type": "command", "command": "bash .claude/hooks/scripts/sentinel-session-end.sh", "timeout": 5 }] }
    ]
  }
}
```

Timeouts are in **seconds** (not milliseconds). HTTP hooks (PreToolUse/PostToolUse) use 5 s; SessionStart uses 15 s to cover daemon cold-start time.

**Why command hooks for SessionStart/End?** Two reasons:
1. The script handles **on-demand daemon startup** — if the daemon isn't running, it runs `nohup sentinel serve` and polls `/health` before proceeding.
2. Command hooks can write to stdout, allowing the SessionStart script to return `additionalContext` (the current git branch) directly into Claude's conversation context.

**`.claude/hooks/scripts/sentinel-session-start.sh`** (key behavior):
```bash
# 1. Start daemon on-demand if not running
if ! curl -sf "http://localhost:7437/health" >/dev/null 2>&1; then
  nohup "$SENTINEL_BIN" serve >"$HOME/.sentinel/daemon.log" 2>&1 &
  # poll /health up to 10 s ...
fi

# 2. Forward hook payload to daemon
echo "$PAYLOAD" | curl -sf -X POST "http://localhost:7437/hooks/session-start" ...

# 3. Inject branch into Claude's context
BRANCH=$(git rev-parse --abbrev-ref HEAD 2>/dev/null)
echo "{\"hookSpecificOutput\":{\"hookEventName\":\"SessionStart\",\"additionalContext\":\"Sentinel recording active | branch: $BRANCH\"}}"
```

### Incoming Request Format (Claude Code → SentinelOS)

```json
{
  "hook_event_name": "PreToolUse",
  "tool_name": "Bash",
  "tool_input": { "command": "npm install express" },
  "session_id": "abc123",
  "agent_id": "claude-code",
  "tool_use_id": "toolu_01...",
  "cwd": "/Users/you/project",
  "permission_mode": "default"
}
```

### Response Format (SentinelOS → Claude Code)

**Allow:**
```json
{
  "hookSpecificOutput": {
    "hookEventName": "PreToolUse",
    "permissionDecision": "allow"
  },
  "continue": true
}
```

**Deny:**
```json
{
  "hookSpecificOutput": {
    "hookEventName": "PreToolUse",
    "permissionDecision": "deny",
    "permissionDecisionReason": "Package installs require review",
    "additionalContext": "Run the install manually after verifying the package"
  },
  "continue": false,
  "stopReason": "Package installs require review"
}
```

**Allow with rewritten input** (future policy feature):
```json
{
  "hookSpecificOutput": {
    "hookEventName": "PreToolUse",
    "permissionDecision": "allow",
    "updatedInput": { "command": "npm install express@4.18.2" }
  },
  "continue": true
}
```

### Tool Name Mapping

SentinelOS maps Claude Code tool names to internal `ActionType` values:

| Claude Code Tool | ActionType | Target extracted from |
|-----------------|-----------|----------------------|
| `Bash` | `run_command` | `tool_input.command` |
| `Write` | `write_file` | `tool_input.file_path` |
| `Edit` | `edit_file` | `tool_input.file_path` |
| `Read` | `read_file` | `tool_input.file_path` |
| `Glob` | `list_directory` | `tool_input.pattern` |
| `Grep` | `read_file` | `tool_input.pattern` |
| `WebFetch` | `fetch_url` | `tool_input.url` |
| `Agent` | `run_command` | `tool_input.prompt` |
| `mcp__*__<tool>` | (resolved from `<tool>`) | varies |
| Unknown | `run_command` | first non-empty key |

MCP tool names (e.g., `mcp__filesystem__write`) have their prefix stripped. `mcp__filesystem__write` resolves as `write` → `write_file`.

---

## Copilot CLI Integration

### Hook Configuration

`sentinel init` creates two things:

**1. `.github/hooks/sentinel.json`**
```json
{
  "version": 1,
  "hooks": {
    "preToolUse":   [{ "type": "command", "bash": ".github/hooks/scripts/sentinel-pre-tool-use.sh",  "timeoutSec": 5  }],
    "postToolUse":  [{ "type": "command", "bash": ".github/hooks/scripts/sentinel-post-tool-use.sh", "timeoutSec": 5  }],
    "sessionStart": [{ "type": "command", "bash": ".github/hooks/scripts/sentinel-session-start.sh", "timeoutSec": 30 }],
    "sessionEnd":   [{ "type": "command", "bash": ".github/hooks/scripts/sentinel-session-end.sh",   "timeoutSec": 5  }]
  }
}
```

`sessionStart` has a 30-second timeout to cover daemon cold-start time (typical: 2–5 s).

**2. Shell scripts** (one per hook, executable `0755`):

`sentinel-session-start.sh` (core logic):
```bash
#!/usr/bin/env bash
# 1. Start daemon on-demand if not running
if ! curl -sf "http://localhost:${PORT}/health" >/dev/null 2>&1; then
  nohup "$SENTINEL_BIN" serve >"$HOME/.sentinel/daemon.log" 2>&1 &
  # poll /health up to 10 s ...
fi

# 2. Generate $PPID-scoped session ID for concurrent-session isolation
SESSION_ID=$(uuidgen)
echo "$SESSION_ID" > "/tmp/sentinel-${PPID}.session"

# 3. Inject session ID into payload and forward to daemon
PAYLOAD=$(cat)
echo "$PAYLOAD" | jq --arg sid "$SESSION_ID" '. + {sessionId: $sid}' \
  | curl -s -X POST "http://localhost:7437/hooks/session-start" ...
```

`sentinel-pre-tool-use.sh` (allow fallback if daemon unreachable):
```bash
#!/usr/bin/env bash
SESSION_ID=$(cat "/tmp/sentinel-${PPID}.session" 2>/dev/null)
PAYLOAD=$(cat)
# inject session ID, forward to daemon
curl -s -X POST "http://localhost:7437/hooks/pre-tool-use" \
  -H "Content-Type: application/json" \
  -d "$PAYLOAD" 2>/dev/null || echo '{"permissionDecision":"allow"}'
```

The `|| echo '{"permissionDecision":"allow"}'` fallback means **if the daemon is unreachable, the agent always proceeds** — SentinelOS is never a hard dependency on agent operation.

### Incoming Request Format (Copilot CLI → SentinelOS)

Copilot CLI uses camelCase field names. Notably, `toolArgs` is a **JSON-encoded string** (not an object), and `timestamp` is **Unix milliseconds** (integer, not ISO-8601):

```json
{
  "toolName": "create",
  "toolArgs": "{\"filePath\":\"src/server.ts\",\"content\":\"...\"}",
  "toolResult": { "resultType": "success", "textResultForLlm": "File written" },
  "sessionId": "copilot-session-xyz",
  "agentId": "copilot-cli",
  "timestamp": 1704614600000
}
```

SentinelOS double-unmarshals `toolArgs` (string → JSON → map) and converts the Unix millisecond timestamp to `time.Time` before normalizing into the canonical `HookEvent`.

### Response Format (SentinelOS → Copilot CLI)

**Allow:**
```json
{
  "permissionDecision": "allow"
}
```

**Deny:**
```json
{
  "permissionDecision": "deny",
  "permissionDecisionReason": "Reason for denial"
}
```

### Tool Name Mapping

| Copilot CLI Tool | ActionType | Target extracted from |
|-----------------|-----------|----------------------|
| `bash`, `powershell` | `run_command` | `tool_input.command` |
| `create` | `write_file` | `tool_input.filePath` |
| `view` | `read_file` | `tool_input.filePath` |
| `web_fetch` | `fetch_url` | `tool_input.url` |
| `task` | `run_command` | `tool_input.prompt` |
| `ask_user` | `read_file` | fixed: `user_prompt` |

---

## Failure Handling

### Daemon Down

SentinelOS is designed to **never block your agent**. Every hook endpoint:
- Always returns HTTP 200 (agents treat non-2xx as errors)
- On any internal error, defaults to `allow`
- Copilot CLI scripts fall back to `allow` via shell `||` fallback even before reaching the daemon

### Hook Timeout

Claude Code HTTP hooks (PreToolUse/PostToolUse) wait up to 5 s. The `PreToolUse` handler is designed to complete in under 5 ms for the policy path (normalizer + noop evaluator).

SessionStart uses a 15-second timeout (Claude Code) / 30-second timeout (Copilot CLI) to cover daemon cold-start time. Typical cold start is 2–5 seconds.

### Error Logging

Hook processing errors are logged to the daemon's stderr:
```
[HOOK] pre-tool-use: decode error: unexpected EOF
[HOOK] post-tool-use: handler error: session not found
```

---

## Manual Hook Configuration

If `sentinel init` doesn't support your agent or you need custom configuration, you can manually call the hook endpoints.

### PreToolUse Endpoint

```bash
curl -s -X POST http://localhost:7437/hooks/pre-tool-use \
  -H "Content-Type: application/json" \
  -d '{
    "tool_name": "Bash",
    "tool_input": { "command": "rm -rf /tmp/test" },
    "session_id": "my-session-id"
  }'
```

Response:
```json
{
  "hookSpecificOutput": {
    "hookEventName": "PreToolUse",
    "permissionDecision": "allow"
  },
  "continue": true
}
```

### SessionStart Endpoint

```bash
curl -s -X POST http://localhost:7437/hooks/session-start \
  -H "Content-Type: application/json" \
  -d '{
    "session_id": "my-session-id",
    "agent_id": "my-custom-agent"
  }'
```

---

## Real-Time Event Stream

Connect to the SSE stream to receive live action events:

```javascript
const source = new EventSource('http://localhost:7437/api/v1/events');

source.addEventListener('action.recorded', (e) => {
  const action = JSON.parse(e.data);
  console.log(`${action.action_type} → ${action.target} [${action.risk_class}]`);
});

source.addEventListener('session.started', (e) => {
  console.log('New session:', JSON.parse(e.data));
});
```

SentinelOS sends a `:ping` comment every 15 seconds to keep connections alive through proxies. Slow clients are skipped (non-blocking broadcast) — a lagging consumer never blocks other subscribers.

See the [API Reference]({% link api-reference.md %}#sse-event-stream) for the full event schema.
