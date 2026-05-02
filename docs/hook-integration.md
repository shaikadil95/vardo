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

When `sentinel serve` is running, AI agents call SentinelOS over HTTP at every tool-use boundary. SentinelOS processes the event and — for `PreToolUse` — responds with an allow or deny decision. This all happens synchronously: the agent is blocked waiting for the response, so the `PreToolUse` handler is designed to respond in under 5ms.

```
Agent                        SentinelOS Daemon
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

`sentinel init` writes (or merges into) `.claude/settings.json`:

```json
{
  "hooks": {
    "PreToolUse": [
      {
        "type": "http",
        "url": "http://localhost:7437/hooks/pre-tool-use",
        "timeout": 5000
      }
    ],
    "PostToolUse": [
      {
        "type": "http",
        "url": "http://localhost:7437/hooks/post-tool-use",
        "timeout": 5000
      }
    ],
    "SessionStart": [
      {
        "type": "command",
        "command": "curl -s -X POST http://localhost:7437/hooks/session-start -H 'Content-Type: application/json' -d '{\"session_id\": \"$SESSION_ID\"}'",
        "timeout": 3000
      }
    ],
    "SessionEnd": [
      {
        "type": "command",
        "command": "curl -s -X POST http://localhost:7437/hooks/session-end -H 'Content-Type: application/json' -d '{\"session_id\": \"$SESSION_ID\"}'",
        "timeout": 3000
      }
    ]
  }
}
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
    "preToolUse": { "command": ".github/hooks/scripts/sentinel-pre-tool-use.sh" },
    "postToolUse": { "command": ".github/hooks/scripts/sentinel-post-tool-use.sh" },
    "sessionStart": { "command": ".github/hooks/scripts/sentinel-session-start.sh" },
    "sessionEnd": { "command": ".github/hooks/scripts/sentinel-session-end.sh" }
  }
}
```

**2. Shell scripts** (one per hook, executable `0755`):
```bash
#!/usr/bin/env bash
# SentinelOS hook forwarder — pre-tool-use
set -euo pipefail
PAYLOAD=$(cat)
curl -s -X POST "http://localhost:7437/hooks/pre-tool-use" \
  -H "Content-Type: application/json" \
  -d "$PAYLOAD" 2>/dev/null || echo '{"permissionDecision":"allow"}'
```

The `|| echo '{"permissionDecision":"allow"}'` fallback means **if the daemon is not running, the agent always proceeds** — Sentinel is never a hard dependency on agent operation.

### Incoming Request Format (Copilot CLI → SentinelOS)

Copilot CLI uses camelCase field names:

```json
{
  "toolName": "create",
  "toolInput": { "filePath": "src/server.ts", "content": "..." },
  "sessionId": "copilot-session-xyz",
  "agentId": "copilot-cli"
}
```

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

Claude Code waits up to 5000ms (configured in `settings.json`). The `PreToolUse` handler is designed to complete in under 5ms for the policy path (normalizer + noop evaluator). Future rule-based policy may require careful timeout management.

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
