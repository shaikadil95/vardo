---
layout: default
title: API Reference
nav_order: 5
---

# API Reference
{: .no_toc }

Complete reference for the SentinelOS HTTP daemon REST API and SSE event stream.

Start the daemon with `sentinel serve` before calling any endpoints.

## Table of contents
{: .no_toc .text-delta }

1. TOC
{:toc}

---

## Base URL

```
http://localhost:7437
```

The port is configurable via `hooks.port` in `~/.config/sentinel/config.toml`.

---

## Response Envelope

All REST API endpoints (`/api/v1/*`) return a consistent JSON envelope:

**Success:**
```json
{ "data": { ... } }
```

**Error:**
```json
{
  "error": {
    "code": "NOT_FOUND",
    "message": "session not found"
  }
}
```

Hook endpoints (`/hooks/*`) return agent-specific JSON formats directly (not wrapped in the envelope).

---

## Middleware

All requests pass through the following middleware chain (outermost to innermost):

| Middleware | Behavior |
|-----------|---------|
| `requestID` | Passes through `X-Request-ID` header or generates one; echoes it in the response |
| `recovery` | Catches panics and returns HTTP 500 |
| `logging` | Logs `[HTTP] METHOD /path STATUS duration` to stderr |
| `cors` | Sets `Access-Control-Allow-Origin: *`; handles preflight `OPTIONS` requests |

---

## Health Check

### `GET /health`

Returns daemon status. Does not require authentication.

**Response**

```json
{
  "status": "ok",
  "version": "1.0.0",
  "mode": "observe",
  "uptime": "2h35m10s"
}
```

| Field | Type | Description |
|-------|------|-------------|
| `status` | string | Always `"ok"` when the daemon is running |
| `version` | string | Sentinel binary version |
| `mode` | string | `"observe"` or `"enforce"` |
| `uptime` | string | Human-readable time since daemon started |

---

## Hook Endpoints

All hook endpoints **always return HTTP 200**. Agents treat non-2xx responses as errors, so SentinelOS returns 200 even on internal failures, defaulting to `allow`.

### `POST /hooks/pre-tool-use`

Called by the agent before it executes a tool. Returns an allow/deny decision. The agent is blocked waiting for this response.

**Request body** (Claude Code format)
```json
{
  "hook_event_name": "PreToolUse",
  "tool_name": "Bash",
  "tool_input": { "command": "npm install express" },
  "session_id": "abc123",
  "agent_id": "claude-code",
  "tool_use_id": "toolu_01Abc...",
  "cwd": "/Users/you/project",
  "permission_mode": "default"
}
```

**Request body** (Copilot CLI format — auto-detected from `toolName` key)
```json
{
  "toolName": "create",
  "toolInput": { "filePath": "src/server.ts" },
  "sessionId": "copilot-session-xyz"
}
```

**Response** (Claude Code)
```json
{
  "hookSpecificOutput": {
    "hookEventName": "PreToolUse",
    "permissionDecision": "allow"
  },
  "continue": true
}
```

**Response** (Copilot CLI)
```json
{
  "permissionDecision": "allow"
}
```

**Error response** (always HTTP 200)
```json
{ "status": "error", "error": "decode error: ..." }
```

### `POST /hooks/post-tool-use`

Called by the agent after a tool completes. Records the action to the database. Does not affect agent flow.

**Request body** (same format as pre-tool-use, plus `tool_output`)
```json
{
  "tool_name": "Bash",
  "tool_input": { "command": "npm install express" },
  "tool_output": { "output": "added 1 package", "exit_code": 0 },
  "session_id": "abc123",
  "duration_ms": 3420
}
```

**Response** (always)
```json
{ "status": "recorded" }
```

### `POST /hooks/session-start`

Creates a new session in the database. Called by the agent when it starts a new session.

**Request body**
```json
{
  "session_id": "abc123",
  "agent_id": "claude-code",
  "cwd": "/Users/you/project"
}
```

**Response**
```json
{ "status": "recorded" }
```

### `POST /hooks/session-end`

Finalizes a session. Called by the agent when the session ends.

**Request body**
```json
{
  "session_id": "abc123"
}
```

**Response**
```json
{ "status": "recorded" }
```

---

## Sessions API

### `POST /api/v1/sessions`

Create a new recording session via the daemon. This is what `sentinel start` calls internally.

**Request body** (all fields optional — daemon auto-detects when omitted)

```json
{
  "agent":   "claude",
  "project": "/Users/you/myproject"
}
```

| Field | Type | Description |
|-------|------|-------------|
| `agent` | string | Agent identifier. Auto-detected from `CLAUDE_CODE` / `GITHUB_COPILOT` / `CURSOR_SESSION` env vars if empty. |
| `project` | string | Absolute path to the project root. Auto-detected via `git rev-parse --show-toplevel` if empty. |

**Response**

```json
{
  "data": {
    "id":         "01JSTK3M7N2P4Q6R8S0T1V2W3X",
    "project":    "/Users/you/myproject",
    "agent":      "claude",
    "checkpoint": "a1b2c3d4e5f6...",
    "started_at": "2026-05-03T01:00:00Z"
  }
}
```

**Errors**

| HTTP | Code | Reason |
|------|------|--------|
| 501 | `NOT_IMPLEMENTED` | Daemon was started without a session creator (should not occur in normal use) |
| 400 | `BAD_REQUEST` | Request body is not valid JSON |
| 500 | `CREATE_ERROR` | Database error or git detection failure |

---

### `GET /api/v1/sessions`

List sessions with optional filters.

**Query parameters**

| Parameter | Type | Description |
|-----------|------|-------------|
| `agent` | string | Filter by agent name (e.g., `claude`, `copilot`) |
| `project` | string | Filter by project path |
| `limit` | integer | Max results to return (default: 20) |

**Response** (HTTP 200)
```json
{
  "data": [
    {
      "id": "01JSTK3M7N2P4Q6R8S0T1V2W3X",
      "started_at": "2026-05-02T21:00:00Z",
      "ended_at": "2026-05-02T21:14:34Z",
      "agent": "claude",
      "checkpoint": "a1b2c3d4e5f6...",
      "project": "/Users/you/project",
      "stats": {
        "total_actions": 23,
        "mutations": 18,
        "observations": 5,
        "packages_added": 2,
        "ghost_installs": 0,
        "files_modified": 8,
        "files_created": 5,
        "files_deleted": 1,
        "commands_run": 3,
        "denials": 0,
        "warnings": 0,
        "hooks_captured": 23
      }
    }
  ]
}
```

Sessions are returned newest-first (reverse ULID order).

---

### `GET /api/v1/sessions/active`

Get the currently active session.

{: .note }
> This route must be listed before `GET /api/v1/sessions/{id}` in the router — Go 1.22's `net/http` mux matches specific routes before parameterized ones.

**Response** (HTTP 200) — same Session object as above

**Error** (HTTP 404)
```json
{ "error": { "code": "NOT_FOUND", "message": "no active session" } }
```

---

### `GET /api/v1/sessions/{id}`

Get a single session by ID.

**Path parameters**

| Parameter | Description |
|-----------|-------------|
| `id` | Session ULID |

**Response** (HTTP 200) — Session object

**Error** (HTTP 404)
```json
{ "error": { "code": "NOT_FOUND", "message": "session not found" } }
```

---

### `GET /api/v1/sessions/{id}/actions`

Get all recorded actions for a session, ordered by timestamp (oldest first).

**Response** (HTTP 200)
```json
{
  "data": [
    {
      "id": "01JSTK4N8O3P5Q7R9S1T2U3V4W",
      "session_id": "01JSTK3M7N2P4Q6R8S0T1V2W3X",
      "timestamp": "2026-05-02T21:01:23Z",
      "action_type": "edit_file",
      "category": "mutation",
      "risk_class": "low",
      "target": "src/app.ts",
      "parameters": { "additions": 45, "deletions": 12 },
      "agent": "claude",
      "source": "hook",
      "decision": "allow",
      "result": {
        "status": "success",
        "output": "",
        "error": "",
        "duration_ms": 142,
        "metadata": {}
      },
      "deny_reason": "",
      "policy_ref": "noop/always-allow"
    }
  ]
}
```

**Action object fields**

| Field | Type | Values |
|-------|------|--------|
| `action_type` | string | `write_file`, `edit_file`, `delete_file`, `move_file`, `read_file`, `list_directory`, `install_package`, `remove_package`, `run_command`, `run_script`, `fetch_url` |
| `category` | string | `mutation`, `observation` |
| `risk_class` | string | `low`, `medium`, `high`, `critical` |
| `source` | string | `hook`, `mcp`, `git_diff`, `shell_history`, `vscode_hook` |
| `decision` | string | `allow`, `deny`, `warn` |

---

### `POST /api/v1/sessions/{id}/end`

End a session via the REST API.

**Response** (HTTP 200) — the updated Session object with `ended_at` set

**Error** (HTTP 404) — session not found
```json
{ "error": { "code": "NOT_FOUND", "message": "session not found" } }
```

**Error** (HTTP 409) — already ended
```json
{ "error": { "code": "ALREADY_ENDED", "message": "session is already closed" } }
```

---

## Capsules API

### `GET /api/v1/capsules`

List context capsules with optional filters. Returns capsules newest-first.

**Query parameters**

| Parameter | Type | Description |
|-----------|------|-------------|
| `branch` | string | Filter by git branch name |
| `project` | string | Filter by project path |
| `agent` | string | Filter by agent name (`claude`, `copilot`, etc.) |
| `limit` | integer | Max results (default: 20) |

**Response** (HTTP 200)

```json
{
  "data": [
    {
      "id": "01JSTK3M7N2P4Q6R8S0T1V2W3X",
      "session_id": "01JSTK2L6M0N2P4Q6R8S9T0V1W",
      "created_at": "2026-05-03T10:22:00Z",
      "artifact": {
        "transcript_path": "/Users/you/.claude/projects/.../transcript.jsonl",
        "action_summary": "Session (claude) on branch \"feat/auth\": 31 actions (24 mutations), 8 file(s) changed."
      },
      "sci": {
        "branch": "feat/auth",
        "project": "/Users/you/myproject",
        "files": ["src/auth.ts", "src/middleware.ts"],
        "agent": "claude",
        "checkpoint": "a1b2c3d4",
        "started_at": "2026-05-03T10:10:00Z",
        "ended_at": "2026-05-03T10:22:00Z"
      }
    }
  ]
}
```

**Errors**

| HTTP | Code | Reason |
|------|------|--------|
| 501 | `NOT_IMPLEMENTED` | Daemon was started without a capsule store |
| 500 | `STORE_ERROR` | Database read error |

---

### `GET /api/v1/capsules/{id}`

Get a single capsule by ID.

**Path parameters**

| Parameter | Description |
|-----------|-------------|
| `id` | Capsule ULID |

**Response** (HTTP 200) — Capsule object (same shape as list item above)

**Error** (HTTP 404)
```json
{ "error": { "code": "NOT_FOUND", "message": "capsule not found" } }
```

---

## SSE Event Stream

### `GET /api/v1/events`

Opens a long-lived Server-Sent Events connection. Returns `text/event-stream`.

```bash
curl -N http://localhost:7437/api/v1/events
```

**Connection behavior**

- Each client gets a dedicated buffered channel (capacity: 16 events)
- Slow clients are skipped (non-blocking sends) — a lagging consumer never delays other clients
- Heartbeat: `:ping` comment every 15 seconds to keep connections alive through proxies and load balancers
- Disconnect: client disconnection is detected via request context cancellation

**Event types**

All events are in the standard SSE format:
```
event: <type>
data: <json>

```

| Event type | Emitted when | Data shape |
|------------|-------------|------------|
| `action.recorded` | An action is stored to the database | `{ "session_id": "...", "action": { ... } }` |
| `session.started` | A session is created via hooks | `{ "session_id": "..." }` |
| `session.ended` | A session is finalized via hooks | `{ "session_id": "..." }` |
| `hook.decision` | A PreToolUse decision is made | `{ "decision": "allow", "tool": "Bash", "risk_class": "low" }` |

**Example stream**

```
:ping

event: session.started
data: {"session_id":"01JSTK3M7N2P4Q6R8S0T1V2W3X"}

event: hook.decision
data: {"decision":"allow","tool":"Bash","risk_class":"low"}

event: action.recorded
data: {"session_id":"01JSTK3M7N2P4Q6R8S0T1V2W3X","action":{"id":"01JSTK4N...","action_type":"run_command","target":"npm test"}}

:ping
```

**JavaScript example**

```javascript
const source = new EventSource('http://localhost:7437/api/v1/events');

source.addEventListener('action.recorded', (event) => {
  const { session_id, action } = JSON.parse(event.data);
  console.log(`[${action.risk_class.toUpperCase()}] ${action.action_type}: ${action.target}`);
});

source.addEventListener('hook.decision', (event) => {
  const { decision, tool } = JSON.parse(event.data);
  if (decision === 'deny') {
    alert(`Sentinel blocked: ${tool}`);
  }
});

source.onerror = () => {
  console.log('SSE disconnected — reconnecting...');
  // EventSource auto-reconnects
};
```
