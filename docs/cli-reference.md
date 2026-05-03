---
layout: default
title: CLI Reference
nav_order: 3
---

# CLI Reference
{: .no_toc }

Complete reference for every `sentinel` command and flag.

## Table of contents
{: .no_toc .text-delta }

1. TOC
{:toc}

---

## Global Flags

No global flags. All configuration comes from `~/.config/sentinel/config.toml` (see [Configuration]({% link configuration.md %})).

---

## `sentinel start`

Start a new recording session — launching the daemon automatically if needed.

```bash
sentinel start [flags]
```

**Flags**

| Flag | Type | Default | Description |
|------|------|---------|-------------|
| `--agent` | string | auto-detect | Override agent name (`claude`, `copilot`, `cursor`, `vscode`) |
| `--project` | string | auto-detect | Override project root directory path |
| `--branch` | string | auto-detect | Override git branch name (detected via `git rev-parse --abbrev-ref HEAD`) |

**Output (first run — daemon not yet running)**

```
Daemon starting (logs: ~/.local/share/sentinel/daemon.log)
Daemon ready on port 7437

Session started: 01JSTK3M7N2P4Q6R8S0T1V2W3X
  Project:    /Users/you/myproject
  Agent:      claude
  Checkpoint: a1b2c3d4
  Daemon:     http://localhost:7437
```

**Output (subsequent runs — daemon already up)**

```
Daemon already running on port 7437

Session started: 01JSTK3M7N2P4Q6R8S0T1V2W4Y
  Project:    /Users/you/myproject
  Agent:      claude
  Checkpoint: b2c3d4e5
  Daemon:     http://localhost:7437
```

**What it does internally**

1. Reads `~/.config/sentinel/sentinel.pid` to check if the daemon is alive.
2. **If not running:**
   a. Calls `closeStore()` to release the current process's bbolt write lock.
   b. Launches `sentinel serve` as a detached background process (new session ID, logs to `~/.local/share/sentinel/daemon.log`).
   c. Polls `GET /health` every 250 ms until the daemon responds 200, or times out after 5 seconds.
3. Calls `POST /api/v1/sessions` on the daemon with the `agent` and `project` values.
4. The daemon auto-detects `project` (`git rev-parse --show-toplevel`) and `agent` (environment variables) if not provided.
5. Prints session info and exits — the terminal is free immediately.

**Agent auto-detection order** (inside the daemon)

1. `CLAUDE_CODE` environment variable → `claude`
2. `GITHUB_COPILOT` environment variable → `copilot`
3. `CURSOR_SESSION` environment variable → `cursor`
4. Falls back to `unknown`

**Exit codes**

- `0` — Session created successfully
- `1` — Daemon failed to start (check `~/.local/share/sentinel/daemon.log`)
- `1` — Daemon did not become ready within 5 seconds

---

## `sentinel end`

Finalize a session and compute aggregate stats.

```bash
sentinel end [session-id]
```

If no session ID is given, ends the currently active session (looked up from `config/active_session`).

**Arguments**

| Argument | Required | Description |
|----------|----------|-------------|
| `session-id` | No | ULID of the session to end. Defaults to the active session. |

**Output**

```
Session ended: 01JSTK3M7N2P4Q6R8S0T1V2W3X
  Duration:   12m34s
  Actions:    23
  Mutations:  18
```

**What it does internally**

1. Looks up the active session ID if none was provided
2. Scans all stored actions for the session and computes `SessionStats` (files created/modified/deleted, packages added, commands run, denials, warnings, hook captures)
3. Stamps `ended_at` on the session record
4. Clears `config/active_session`

**Errors**

- `no active session` — No session is currently active and no ID was provided
- `session not found` — The given session ID does not exist
- `session is already closed` — The session was already ended

---

## `sentinel recap`

Show a structured summary of a session's actions.

```bash
sentinel recap [session-id] [flags]
```

Combines three data sources:

1. **Stored hook actions** — recorded in real-time by the daemon during the session
2. **`git diff <checkpoint>`** — all file changes since session start
3. **Shell history** — commands from `~/.zsh_history` or `~/.bash_history` within the session time window

Then: normalizes risk levels → deduplicates (same target + action type within 5s keeps highest-authority source) → sorts by timestamp → applies noise filter.

**Flags**

| Flag | Type | Default | Description |
|------|------|---------|-------------|
| `--session` | string | active session | Session ID to recap |
| `--branch` | string | — | Aggregate **all sessions on this branch** into one recap. Uses the earliest session's checkpoint as the git diff baseline, giving the full picture since branch cut. The footer suggests the `sentinel commit --branch` command. |

**Source authority (deduplication)**

When the same action appears from multiple sources, the highest-priority source wins:

```
hook > MCP > git_diff > shell_history
```

**Output sections**

| Section | Shown when |
|---------|-----------|
| 📦 Packages | At least one package install/remove action |
| 👻 Ghost Installs | Packages installed but not reflected in lockfiles |
| 📝 Files | At least one file create/modify/delete action |
| ⚡ Commands | At least one `run_command` or `run_script` action |

**Noise filter behavior** (see [Configuration]({% link configuration.md %}#noise-filter-levels))

| Level | What's removed |
|-------|----------------|
| `verbose` | Nothing — all actions shown |
| `moderate` (default) | Directory listings + transitive lockfile deps |
| `aggressive` | All observations (reads) + all lockfile internals |

**Non-fatal ingest errors** (printed to stderr)

If a data source fails to load (e.g., shell history file missing), a warning is printed but the recap still shows data from the other sources.

---

## `sentinel serve`

Start the SentinelOS HTTP daemon.

```bash
sentinel serve
```

The daemon:
- Listens on port `7437` by default (configurable via `hooks.port` in config)
- Receives `PreToolUse` / `PostToolUse` / `SessionStart` / `SessionEnd` hooks from AI agents
- Serves the REST API (`/api/v1/*`)
- Streams real-time events at `/api/v1/events` (SSE)
- Holds the exclusive bbolt file lock for the duration

**PID management**

On start, writes `~/.config/sentinel/sentinel.pid`. Before writing, checks if a daemon is already running by sending signal 0 to the stored PID. Stale PID files (process dead) are cleaned up automatically.

**Graceful shutdown**

Responds to `SIGINT` (Ctrl+C) and `SIGTERM`. Allows up to 5 seconds for in-flight requests to complete before force-closing.

**Output**

```
SentinelOS daemon starting on port 7437 (mode: observe)
[HTTP] GET /health 200 142µs
[HTTP] POST /hooks/pre-tool-use 200 1.2ms
...
Daemon stopped
```

**Modes**

| Mode | Behavior |
|------|----------|
| `observe` (default) | Log and record all actions; always return `allow` |
| `enforce` | Apply policy evaluation; may return `deny` (future Phase 4) |

---

## `sentinel stop`

End any open sessions, then stop the SentinelOS daemon gracefully.

```bash
sentinel stop
```

Lists all open sessions and shows them in the confirmation prompt before acting. On confirmation, each open session is ended (stats finalised), then `SIGTERM` is sent to the daemon. The command waits up to 5 seconds for the process to exit. The PID file is removed by the daemon itself on exit.

**Output — with open sessions**

```
Daemon running (pid 12345).

1 open session(s) will be ended:
  01KQNN43V6Y1QA56DQ73B7H61X  branch: feat/my-feature          started 4m12s ago

Stop daemon? [y/N]: y
Ended 1 session(s).
Stopping daemon (pid 12345)...
Daemon stopped.
```

**Output — no open sessions**

```
Daemon running (pid 12345).
No open sessions.

Stop daemon? [y/N]: y
Stopping daemon (pid 12345)...
Daemon stopped.
```

**Errors**

- `daemon is not running` — No PID file found (or it contains PID 0)

---

## `sentinel purge`

Permanently delete all sessions and actions from the database.

```bash
sentinel purge
```

Lists how many sessions exist (broken down by open vs ended) and requires typing `yes` to confirm. If the daemon is running it is stopped first, then the database file is removed. This cannot be undone.

**Output**

```
This will permanently delete all sentinel data:
  5 session(s)  (1 open, 4 ended)
  All recorded actions
  Daemon will be stopped first

This cannot be undone. Type 'yes' to confirm: yes
Stopping daemon...
Purged. All data has been deleted.
```

Typing anything other than `yes` aborts with no changes made.

---

## `sentinel restart`

Stop the running daemon and immediately start a fresh one in the background.

```bash
sentinel restart
```

Equivalent to `sentinel stop && sentinel start` (daemon only, no new session). Use this after changing `~/.config/sentinel/config.toml` settings that require a daemon restart (e.g., port number, mode).

**Output**

```
Stopping daemon (pid 12345)...
Previous daemon stopped.
Daemon starting (logs: ~/.local/share/sentinel/daemon.log)
Daemon ready on port 7437
```

If no daemon was running:
```
No daemon running, starting fresh.
Daemon starting (logs: ~/.local/share/sentinel/daemon.log)
Daemon ready on port 7437
```

---

## `sentinel init`

Auto-detect AI agents and configure hook integration.

```bash
sentinel init
```

Scans the current directory and environment to detect agents, then writes hook configuration files.

**Detection sources**

| Agent | High confidence | Medium confidence | Low confidence |
|-------|----------------|------------------|----------------|
| `claude` | `CLAUDE_CODE` env | `.claude/` dir | `claude` on PATH |
| `copilot` | `GITHUB_COPILOT` env | `.github/` + (`copilot` or `gh` on PATH) | `~/.copilot/` dir |
| `vscode` | `VSCODE_PID` env | `.vscode/` dir | `code` on PATH |
| `cursor` | `CURSOR_SESSION` env | `.cursor/` dir | — |

**What it writes**

For **Claude Code**: merges sentinel hook groups into `.claude/settings.json` (or creates the file). Preserves all existing top-level keys **and** any existing hook groups within each event type — sentinel's matcher group is **appended** to the existing array rather than replacing it. This means a developer's own `PreToolUse` hooks (e.g. a custom security checker) are kept intact and run before sentinel's hook. Idempotent per event type — if sentinel is already registered for a given event type it is not added again, but missing event types are still filled in.

For **Copilot CLI**: creates `.github/hooks/sentinel.json` + four shell scripts in `.github/hooks/scripts/`. Each script reads stdin, forwards via `curl`, and falls back to `{"permissionDecision":"allow"}` if the daemon is unreachable — the agent is never blocked by Sentinel failures.

**Output**

```
Detected agents:
  • claude (confidence: medium, indicators: dir:.claude/)
  • copilot (confidence: medium, indicators: dir:.github/)

  ✓ claude: configured (.claude/settings.json)
  ✓ copilot: configured (.github/hooks/sentinel.json)
```

---

## `sentinel export`

Export a session in various formats.

```bash
sentinel export [session-id] [flags]
```

**Flags**

| Flag | Shorthand | Default | Description |
|------|-----------|---------|-------------|
| `--format` | `-f` | `markdown` | Output format: `markdown`, `bash`, `json` |
| `--output` | `-o` | stdout | Write to a file instead of stdout |
| `--clipboard` | | false | Copy output to system clipboard |

**Format: `markdown`**

Produces a human-readable "Fix Recipe" document with sections for session metadata, packages, files changed, commands, and a risk summary table. Suitable for attaching to PRs or saving as a runbook.

```bash
sentinel export 01JST... -f markdown -o RECAP.md
```

**Format: `bash`**

Produces an executable bash script that re-plays all **mutation** actions from the session. Observation actions (reads, directory listings) are skipped. Includes package installs (manager-aware: npm, yarn, pip, go, gem), file operations (heredoc-based file creation where content is available), and shell commands.

```bash
sentinel export 01JST... -f bash | bash  # replay the session
```

{: .warning }
> Review the generated script before running it. It replays AI agent mutations, which may include destructive operations.

**Format: `json`**

Produces a full machine-readable JSON dump:

```json
{
  "session": { "id": "...", "agent": "claude", "checkpoint": "a1b2c3d4", ... },
  "actions": [
    { "id": "...", "action_type": "edit_file", "risk_class": "low", "target": "src/app.ts", ... }
  ],
  "metadata": { "exported_at": "2026-05-02T21:00:00Z", "sentinel_version": "dev", "format": "json" }
}
```

**Clipboard support**

Tries `pbcopy` (macOS), then `xclip`, then `xsel` — uses whichever is installed.

---

## `sentinel commit`

Generate a Conventional Commits message from session actions.

```bash
sentinel commit [session-id] [flags]
```

**Flags**

| Flag | Default | Description |
|------|---------|-------------|
| `--branch` | — | Aggregate all sessions on this branch and generate a PR-ready message covering the full feature |
| `--apply` | false | Run `git add -A && git commit -m <message>` in the project root |
| `--clipboard` | false | Copy the message to system clipboard |

**Commit type selection logic**

| Condition | Type |
|-----------|------|
| No actions at all | `chore` |
| All files are docs (`.md`, `docs/` prefix) | `docs` |
| All files are config (`.json`, `.toml`, `.yml`, `Makefile`) | `chore` |
| Test commands + file changes | `test` |
| Only package operations (no file changes) | `build` |
| New files outnumber edits | `feat` |
| Only edits, no creates/deletes | `refactor` |
| Deletions dominate | `refactor` |
| Mixed / default | `feat` |

**Scope selection**

The directory with the highest count of changed files becomes the scope, truncated to the final path segment. For example, if most changes are under `internal/app/`, the scope is `app`. Root-level files produce no scope.

**Example output**

```
━━━ Generated Commit Message ━━━

feat(server): add 5 new files, modify 3 files

- Files: 5 created, 3 modified
- Packages: +express@4.18.2, +helmet@7.1.0
- Commands: npm test

[sentinel:01JSTK3M7N2P4Q6R8S0T1V2W3X]
```

The `[sentinel:<id>]` footer trailer links the commit back to the session for future analysis. It can be disabled with `commit.include_session_id = false` in config.

---

## `sentinel history`

List recent sessions in a table.

```bash
sentinel history [flags]
```

**Flags**

| Flag | Default | Description |
|------|---------|-------------|
| `--limit` | `10` | Maximum number of sessions to show |
| `--agent` | (all) | Filter sessions by agent name |
| `--branch` | (all) | Filter sessions by git branch name |

**Output**

```
━━━ Session History ━━━

  ID                         Agent    Duration   Actions  Status
  ─────────────────────────  ──────── ──────────  ──────── ──────────
  01JSTK3M7N2P4Q6R8S0T1V2W3 claude   12m34s     23       🟢 Active
  01JSTH2L6M1N3P5Q7R9S0T1U2 copilot  2h05m      183      ⏹ Ended
  01JSTF1K5L0M2N4P6Q8R0S9T1 unknown  3m12s      7        ⏹ Ended
```

Sessions are returned newest-first. Session IDs are [ULIDs](https://github.com/ulid/spec) — they are lexicographically time-sortable, so this ordering is implicit from the storage cursor.

---

## `sentinel capsule`

Manage context capsules — self-contained bundles of a completed AI session used to bridge context between agents (e.g. Copilot CLI → Claude Code) or between sessions on the same branch.

Capsules are created **automatically** when a session ends (via the `SessionEnd` hook). The `capsule` subcommands allow manual inspection and management.

### `sentinel capsule list`

```bash
sentinel capsule list [flags]
```

**Flags**

| Flag | Default | Description |
|------|---------|-------------|
| `--branch` | (all) | Filter by branch name |
| `--project` | (all) | Filter by project path |
| `--agent` | (all) | Filter by agent name |
| `--limit` | `20` | Maximum results |

**Output**

```
01JSTK3M7N2P4Q6R8S0T1V2W3X  2026-05-03 10:22  claude    feat/auth
01JSTH2L6M1N3P5Q7R9S0T1U2V  2026-05-02 22:15  copilot   feat/auth
```

---

### `sentinel capsule show <id>`

Show full details of a capsule as JSON.

```bash
sentinel capsule show 01JSTK3M7N2P4Q6R8S0T1V2W3X
```

**Output**

```json
{
  "id": "01JSTK3M7N2P4Q6R8S0T1V2W3X",
  "session_id": "...",
  "created_at": "2026-05-03T10:22:00Z",
  "artifact": {
    "transcript_path": "/Users/you/.claude/projects/.../transcript.jsonl",
    "action_summary": "Session (claude) on branch \"feat/auth\": 31 actions (24 mutations), 8 file(s) changed, 5 command(s) run. Ended 2026-05-03 10:22."
  },
  "sci": {
    "branch": "feat/auth",
    "project": "/Users/you/myproject",
    "files": ["src/auth.ts", "src/middleware.ts"],
    "agent": "claude",
    "checkpoint": "a1b2c3d4"
  }
}
```

---

### `sentinel capsule find`

Find capsules applicable to the current context. With `--hook-output`, emits Claude Code `SessionStart` hook JSON.

```bash
sentinel capsule find [flags]
```

**Flags**

| Flag | Default | Description |
|------|---------|-------------|
| `--branch` | auto-detect | Override branch (detected via `git rev-parse --abbrev-ref HEAD`) |
| `--project` | auto-detect | Override project path (detected via `git rev-parse --show-toplevel`) |
| `--hook-output` | false | Emit Claude Code `SessionStart` hook JSON instead of human-readable output |

**Human output**

```
01JSTK3M7N2P4Q6R8S0T1V2W3X  branch: feat/auth  agent: copilot
  Session (copilot) on branch "feat/auth": 14 actions (10 mutations), 3 file(s) changed. Ended 2026-05-03 09:50.
```

**Hook output** (`--hook-output`) — printed to stdout, consumed by the `SessionStart` shell script:

```json
{"hookSpecificOutput":{"hookEventName":"SessionStart","additionalContext":"Sentinel recording active | branch: feat/auth | Prior session context: Session (copilot) on branch \"feat/auth\": 14 actions (10 mutations), 3 file(s) changed. Ended 2026-05-03 09:50."}}
```

**Similarity scoring** — a capsule is activated when its score ≥ 0.55:

| Signal | Weight | Condition |
|--------|--------|-----------|
| Branch match | 0.40 | Same non-empty branch name |
| Project match | 0.25 | Same project root path |
| File overlap | 0.20 | Jaccard(current.Files, capsule.Files) — 0.0 if both empty |
| Agent match | 0.10 | Same agent identifier |
| Recency | 0.05 | 1.0 if ended <1h ago; linear decay to 0.0 at 30 days |

---

### `sentinel capsule create`

Manually create a capsule from a session (capsules are normally auto-created on session end).

```bash
sentinel capsule create --session <id> [--transcript <path>]
```

**Flags**

| Flag | Required | Description |
|------|----------|-------------|
| `--session` | Yes | Session ID to encapsulate |
| `--transcript` | No | Path to conversation transcript JSONL |

---

### `sentinel capsule delete <id>`

Delete a capsule by ID.

```bash
sentinel capsule delete 01JSTK3M7N2P4Q6R8S0T1V2W3X
```

---

## `sentinel version`

Print build information.

```bash
sentinel version
# sentinel dev (commit: none, built: unknown)
```

In release builds, `version`, `commit`, and `date` are injected via `-ldflags` at build time.
