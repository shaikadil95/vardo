---
layout: default
title: Getting Started
nav_order: 2
---

# Getting Started
{: .no_toc }

## Table of contents
{: .no_toc .text-delta }

1. TOC
{:toc}

---

## Prerequisites

- **Go 1.22 or later** — SentinelOS uses Go 1.22's enhanced `net/http` routing syntax (`{id}` path parameters).
- A running AI agent: [Claude Code](https://docs.anthropic.com/en/docs/agents-and-tools/claude-code/overview), [GitHub Copilot CLI](https://docs.github.com/en/copilot/using-github-copilot/using-github-copilot-in-the-command-line), VS Code, or Cursor.

---

## Installation

### Build from Source

```bash
git clone https://github.com/shaikadil95/vardo.git
cd vardo
make build
```

This produces `./bin/sentinel`. Move it to your PATH:

```bash
sudo mv ./bin/sentinel /usr/local/bin/sentinel
sentinel version
# sentinel dev (commit: none, built: unknown)
```

### Available Make Targets

```bash
make build    # Build the binary → bin/sentinel
make test     # Run all tests with race detector
make lint     # Run golangci-lint
make fmt      # Format code with gofmt
make bench    # Run benchmarks (bbolt write latency, etc.)
make all      # lint + test + build
```

---

## First-Time Setup

### Step 1 — Configure Hooks

Run `sentinel init` in your project root. It auto-detects which AI agents are installed and writes the hook configuration files for them:

```bash
cd /your/project
sentinel init
```

Example output:
```
Detected agents:
  • claude (confidence: medium, indicators: dir:.claude/)
  • copilot (confidence: medium, indicators: dir:.github/)

  ✓ claude: configured (.claude/settings.json)
  ✓ copilot: configured (.github/hooks/sentinel.json)
```

`sentinel init` is **idempotent** — running it again will output "already configured" and skip if the hooks are already in place. It also **preserves existing keys** in config files — it only writes the `"hooks"` section, never wiping other settings.

**What gets written for Claude Code** (`.claude/settings.json`):
```json
{
  "hooks": {
    "PreToolUse": [
      { "matcher": "", "hooks": [{ "type": "http", "url": "http://localhost:7437/hooks/pre-tool-use", "timeout": 5000 }] }
    ],
    "PostToolUse": [
      { "matcher": "", "hooks": [{ "type": "http", "url": "http://localhost:7437/hooks/post-tool-use", "timeout": 5000 }] }
    ],
    "SessionStart": [
      { "matcher": "", "hooks": [{ "type": "command", "command": "curl -s -X POST http://localhost:7437/hooks/session-start -H 'Content-Type: application/json' -d '{\"session_id\": \"$CLAUDE_SESSION_ID\"}'", "timeout": 3000 }] }
    ],
    "SessionEnd": [
      { "matcher": "", "hooks": [{ "type": "command", "command": "curl -s -X POST http://localhost:7437/hooks/session-end -H 'Content-Type: application/json' -d '{\"session_id\": \"$CLAUDE_SESSION_ID\"}'", "timeout": 3000 }] }
    ]
  }
}
```

**What gets written for Copilot CLI** (`.github/hooks/sentinel.json` + 4 shell scripts):
- `.github/hooks/sentinel.json` — config pointing to the scripts
- `.github/hooks/scripts/sentinel-pre-tool-use.sh` — reads stdin, forwards to daemon via `curl`, falls back to `allow` if daemon is down
- `.github/hooks/scripts/sentinel-post-tool-use.sh`
- `.github/hooks/scripts/sentinel-session-start.sh`
- `.github/hooks/scripts/sentinel-session-end.sh`

The generated configs are **committable** — your whole team gets hook integration on `git clone`.

### Step 2 — Start a Session

```bash
sentinel start
```

That's it. `sentinel start` does everything automatically:

1. **Checks the PID file** — is the daemon already running?
2. **If not**, launches `sentinel serve` as a detached background process (logs go to `~/.local/share/sentinel/daemon.log`) and polls `/health` until the daemon is ready (up to 5 seconds).
3. **Calls `POST /api/v1/sessions`** on the daemon — the daemon detects your project root and git HEAD checkpoint, creates the session, and returns the session ID.
4. **Prints session info and exits** — your terminal is free for normal work immediately.

Example output:
```
Daemon starting (logs: ~/.local/share/sentinel/daemon.log)
Daemon ready on port 7437

Session started: 01JSTK3M7N2P4Q6R8S0T1V2W3X
  Project:    /Users/you/myproject
  Agent:      claude
  Checkpoint: a1b2c3d4
  Daemon:     http://localhost:7437
```

If the daemon was already running from a previous `sentinel start`, the output skips straight to the session line:
```
Daemon already running on port 7437

Session started: 01JSTK3M7N2P4Q6R8S0T1V2W3X
  ...
```

{: .note }
`sentinel serve` still exists for advanced use-cases where you want the daemon running in the foreground (e.g., watching logs live). But for everyday use, `sentinel start` handles everything.

### Step 4 — Use Your AI Agent

Work with your AI agent normally. The daemon intercepts every tool call via the hook endpoints. For `PreToolUse`, it responds within milliseconds so the agent is never blocked. For `PostToolUse`, it records the completed action to the database.

### Step 5 — See What Happened

```bash
sentinel recap
```

This shows a structured, color-coded summary without ending the session:

```
━━━ SentinelOS Recap ━━━

Session
  ID:       01JSTK3M7N2P4Q6R8S0T1V2W3X
  Agent:    claude
  Duration: 12m34s
  Actions:  23 (18 mutations, 5 observations)

📦 Packages
  + express@4.18.2
  + helmet@7.1.0

📝 Files
  + new  src/server.ts
  ~ mod  src/app.ts (+45, -12)
  - del  src/old-handler.ts

⚡ Commands
  [script] npm test
  [cmd]    git status

─────────────────────────────────
[C]opy  [G]enerate commit  [E]xport  [Q]uit
```

### Step 6 — Export and Commit

```bash
# Generate a Fix Recipe (Markdown)
sentinel export --format markdown -o SESSION-RECAP.md

# Generate a Conventional Commits message and apply it
sentinel commit --apply
```

The commit command analyzes your session actions and produces a message like:
```
feat(server): add 5 new files, modify 3 files

- Files: 5 created, 3 modified
- Packages: +express@4.18.2, +helmet@7.1.0
- Commands: npm test

[sentinel:01JSTK3M7N2P4Q6R8S0T1V2W3X]
```

### Step 7 — End the Session

```bash
sentinel end
```

Output:
```
Session ended: 01JSTK3M7N2P4Q6R8S0T1V2W3X
  Duration:   12m34s
  Actions:    23
  Mutations:  18
```

This finalizes the session stats in the database and clears the active session pointer.

### Daemon Management

The daemon started by `sentinel start` keeps running across multiple sessions. To manage its lifecycle:

```bash
sentinel stop      # Send SIGTERM and wait for graceful shutdown
sentinel restart   # Stop the running daemon and start a fresh one
```

You can also view daemon output by tailing the log file:
```bash
tail -f ~/.local/share/sentinel/daemon.log
```

---

## Without the Daemon (Offline Mode)

You can use SentinelOS without running `sentinel serve`. In offline mode, `sentinel recap` derives its data from two sources instead of hook events:

1. **`git diff <checkpoint>`** — detects all file changes since `sentinel start` was run.
2. **`~/.zsh_history`** or `~/.bash_history** — filters shell commands run during the session time window (zsh extended history with timestamps preferred).

This gives you a complete picture of what happened without any agent integration. Hook-captured actions (from the daemon) are _more precise_ (per-tool-call granularity) but the git-diff path is a good fallback.

---

## View Session History

```bash
sentinel history              # last 10 sessions
sentinel history --limit 20   # more results
sentinel history --agent claude  # filter by agent
```

Output:
```
━━━ Session History ━━━

  ID                         Agent    Duration   Actions  Status
  ─────────────────────────  ──────── ──────────  ──────── ──────────
  01JSTK3M7N2P4Q6R8S0T1V2W3 claude   12m34s     23       🟢 Active
  01JSTH2L6M1N3P5Q7R9S0T1U2 copilot  2h05m      183      ⏹ Ended
```
