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

Start a new recording session.

```bash
sentinel start [flags]
```

Records the current git HEAD SHA as a **checkpoint** — this is the baseline used by `sentinel recap` to compute `git diff`. Also detects the active AI agent from environment variables.

**Flags**

| Flag | Type | Default | Description |
|------|------|---------|-------------|
| `--agent` | string | auto-detect | Override agent name (`claude`, `copilot`, `cursor`, `vscode`) |
| `--project` | string | auto-detect | Override project root directory path |

**Agent auto-detection order**

1. `CLAUDE_CODE` environment variable → `claude`
2. `GITHUB_COPILOT` environment variable → `copilot`
3. `CURSOR_SESSION` environment variable → `cursor`
4. Falls back to `unknown` if none match

**Output**

```
Session started: 01JSTK3M7N2P4Q6R8S0T1V2W3X
  Project:    /Users/you/myproject
  Agent:      claude
  Checkpoint: a1b2c3d4
```

**What it does internally**

1. Runs `git rev-parse --show-toplevel` to find the project root
2. Runs `git rev-parse HEAD` to get the checkpoint SHA
3. Creates a `Session` record with a ULID-based ID
4. Persists the session to bbolt
5. Sets `config/active_session` in bbolt to this session's ID

**Exit codes**

- `0` — Session created successfully
- `1` — Store could not be opened (another process holds the lock)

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

For **Claude Code**: merges `"hooks"` key into `.claude/settings.json` (or creates the file). Preserves all existing JSON keys. Idempotent — skips if sentinel URLs already present.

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

## `sentinel version`

Print build information.

```bash
sentinel version
# sentinel dev (commit: none, built: unknown)
```

In release builds, `version`, `commit`, and `date` are injected via `-ldflags` at build time.
