# SentinelOS

**AI agent action recorder and safety checker.**

SentinelOS makes AI agent work **visible, safe, and reproducible**. It ships as a single Go binary (`sentinel`) that captures every AI agent action through agent hooks, MCP tool servers, and git analysis — then presents structured session summaries and exports.

## What It Does

- **Records** every file edit, package install, and shell command your AI agent makes
- **Structures** sessions into readable summaries with packages, files, and commands
- **Classifies** actions by risk level (low → critical) with rule-based analysis
- **Filters** noise with configurable levels — see only what matters
- **Detects** ghost installs — packages the agent installed but didn't add to project files
- **Exports** Fix Recipes (Markdown), bash replay scripts, and JSON data
- **Generates** Conventional Commits messages from session data
- **Intercepts** agent tool calls via HTTP hooks (Claude Code, Copilot CLI, VS Code, Cursor) with allow/deny decisions
- **Streams** real-time events via SSE for IDE extensions and dashboards

## Quick Start

```bash
# Build from source
make build
./bin/sentinel --version

# Initialize hooks for your AI agent (one-time per project)
sentinel init                  # detects Claude Code / Copilot CLI, writes hook configs

# That's it — just use your AI agent.
# The SessionStart hook auto-starts the daemon and creates a session on first use.
# ... use your AI agent (hooks capture actions automatically) ...

# Recap the current session
sentinel recap

# Export and commit
sentinel export --format markdown
sentinel commit --apply
```

## CLI Commands

| Command | Description |
|---------|-------------|
| `sentinel start` | Start a new recording session (auto-detects project root + agent) |
| `sentinel end <id>` | End a session and compute final stats |
| `sentinel recap <id>` | Show structured recap with packages, files, commands |
| `sentinel serve` | Start the HTTP daemon (hook receiver + REST API) |
| `sentinel init` | Auto-detect AI agents and configure hooks |
| `sentinel export <id>` | Export session as Markdown, Bash, or JSON |
| `sentinel commit <id>` | Generate a Conventional Commits message from session |
| `sentinel history` | List recent sessions in a table |
| `sentinel version` | Print version info |

### `sentinel start`

```bash
sentinel start                       # auto-detect everything
sentinel start --agent claude        # explicit agent
sentinel start --project /path/to/repo  # explicit project root
```

Output:
```
Session started: 01J5K3M7N2P4Q6R8S0T1V2W3X4
  Project:    /Users/you/project
  Agent:      claude
  Checkpoint: a1b2c3d4
```

### `sentinel recap`

Shows a structured, color-coded summary of all actions in the session:

```
━━━ SentinelOS Recap ━━━

Session
  ID:       01J5K3M7N2P4Q6R8S0T1V2W3X4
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
```

### `sentinel serve`

Starts the HTTP daemon that receives hook events and serves the REST API:

```bash
sentinel serve                     # start on configured port (default 7437)
```

{: .note }
**You typically don't need to run `sentinel serve` manually.** After `sentinel init`, the SessionStart hook script auto-starts the daemon the first time you open an agent session. `sentinel serve` is useful for foreground operation (watching logs live) or advanced deployments.

The daemon:
- Receives PreToolUse/PostToolUse hooks from Claude Code and Copilot CLI
- Manages session lifecycle (SessionStart/SessionEnd)
- Serves REST API for session and action queries
- Streams real-time events via SSE at `/api/v1/events`
- Uses PID file to prevent double-start (`~/.config/sentinel/sentinel.pid`)
- Responds to SIGINT/SIGTERM for graceful shutdown

### `sentinel init`

Auto-detects installed AI agents and configures hook forwarding:

```bash
sentinel init                      # detect and configure all agents
```

**Claude Code:** Writes/merges `.claude/settings.json` with HTTP hooks for tool events and bash script hooks for session lifecycle:
- PreToolUse → `POST http://localhost:7437/hooks/pre-tool-use` (HTTP, 5 s timeout)
- PostToolUse → `POST http://localhost:7437/hooks/post-tool-use` (HTTP, 5 s timeout)
- SessionStart → `bash .claude/hooks/scripts/sentinel-session-start.sh` (command, 15 s timeout)
- SessionEnd → `bash .claude/hooks/scripts/sentinel-session-end.sh` (command, 5 s timeout)

Also writes the two bash scripts to `.claude/hooks/scripts/`. The SessionStart script **auto-starts the daemon on-demand** — no `sentinel serve` required.

**Copilot CLI:** Creates `.github/hooks/sentinel.json` + 4 shell scripts:
- Generates forwarding scripts that pipe stdin JSON to the daemon (allow fallback if daemon down)
- `sessionStart` script uses `$PPID`-scoped temp file for session ID isolation across concurrent sessions
- `sessionStart` script also **auto-starts the daemon on-demand** (30 s timeout covers cold start)

### `sentinel export`

```bash
sentinel export <session-id>                    # default: markdown
sentinel export <session-id> --format bash      # executable replay script
sentinel export <session-id> --format json      # machine-readable JSON
sentinel export <session-id> -o recipe.md       # write to file
sentinel export --clipboard                     # copy to clipboard
```

### `sentinel commit`

```bash
sentinel commit <session-id>                    # display generated message
sentinel commit <session-id> --apply            # git add -A && git commit
sentinel commit <session-id> --clipboard        # copy to clipboard
```

### `sentinel history`

```bash
sentinel history                                # last 10 sessions
sentinel history --limit 20                     # more results
sentinel history --agent claude                 # filter by agent
```

## Architecture

```
cmd/sentinel/                  → CLI entry point + dependency wiring
internal/
├── domain/                    → Pure business models (zero external deps)
│   ├── action.go              →   ActionRequest, enums (ActionType, RiskClass, etc.)
│   ├── session.go             →   Session, SessionStats, SessionFilter
│   ├── hook.go                →   HookEvent, HookResponse, multi-agent response builders
│   ├── raw_input.go           →   RawInput sealed interface (4 concrete types)
│   ├── commit.go              →   CommitMessage, ExportFormat
│   ├── errors.go              →   Domain error variables
│   └── id.go                  →   ULID generation helpers
├── port/                      → Interface contracts
│   ├── store.go               →   SessionStore (8 methods)
│   ├── ingester.go            →   Ingester interface
│   ├── normalizer.go          →   Normalizer interface
│   ├── policy.go              →   PolicyEvaluator interface
│   ├── exporter.go            →   Exporter interface
│   ├── hook_handler.go        →   HookHandler interface
│   └── commit.go              →   CommitGenerator interface
├── app/                       → Application services
│   ├── session_service.go     →   Session lifecycle (start/end/record)
│   ├── recap.go               →   Recap composer (multi-ingester orchestration)
│   ├── noise_filter.go        →   Action noise filter (3 levels)
│   ├── hook_service.go        →   Hook processing pipeline (normalize → classify → policy → record)
│   └── export_service.go      →   Export format dispatch (chain-of-responsibility)
├── adapter/                   → Interface implementations
│   ├── store/bbolt/           →   bbolt embedded KV store (ACID, crash-safe)
│   ├── ingester/gitdiff/      →   git diff unified text parser
│   ├── ingester/lockfile/     →   npm (package-lock.json v2/v3) + yarn.lock v1
│   ├── ingester/shellhist/    →   zsh extended + bash timestamp history
│   ├── ingester/hook/         →   Claude Code + Copilot CLI hook payload normalizer
│   ├── normalizer/risk/       →   Rule-based risk classifier
│   ├── policy/noop/           →   Always-allow policy evaluator (Phase 0)
│   ├── exporter/markdown/     →   Fix Recipe export
│   ├── exporter/bash/         →   Executable replay script export
│   ├── exporter/json/         →   JSON data export
│   └── commit/                →   Conventional Commits message generator
├── infra/
│   ├── server/                →   HTTP daemon (Go 1.22+ net/http routing)
│   │   ├── server.go          →   Server lifecycle, route registration
│   │   ├── hooks.go           →   POST /hooks/* (multi-agent auto-detection)
│   │   ├── api.go             →   GET/POST /api/v1/* REST endpoints
│   │   ├── sse.go             →   EventBroker + GET /api/v1/events
│   │   ├── middleware.go      →   Request ID, recovery, logging, CORS
│   │   ├── pid.go             →   PID file management (write/read/remove/check)
│   │   └── response.go        →   JSON response helpers
│   ├── cli/                   →   Cobra CLI commands
│   │   ├── root.go            →   Root cmd + dependency injection
│   │   ├── start.go           →   sentinel start
│   │   ├── end.go             →   sentinel end
│   │   ├── recap.go           →   sentinel recap
│   │   ├── serve.go           →   sentinel serve (daemon)
│   │   ├── init_cmd.go        →   sentinel init (hook config)
│   │   ├── export.go          →   sentinel export
│   │   ├── commit.go          →   sentinel commit
│   │   └── history.go         →   sentinel history
│   ├── config/                →   TOML configuration (koanf)
│   │   └── config.go
│   └── detector/              →   Agent/IDE detection (Claude Code, Copilot CLI, VS Code, Cursor)
│       └── detector.go
└── ui/                        → Terminal output formatting (lipgloss)
    ├── colors.go              →   Color palette + style definitions
    └── recap_view.go          →   Structured recap renderer
```

### Design Principles

- **Hexagonal Architecture** — domain logic has zero external dependencies; all I/O goes through port interfaces
- **Dependency Inversion** — high-level modules depend on abstractions, never on concrete adapters
- **Interface Segregation** — small, focused interfaces (Ingester, Normalizer, Exporter) not one large service
- **Open/Closed** — new ingesters or exporters can be added without touching existing code
- **Sealed Interfaces** — RawInput uses unexported method trick to prevent external implementations

## Building

**Prerequisites:** Go 1.22+ (uses enhanced `net/http` routing)

```bash
# Build the binary
make build                     # → bin/sentinel

# Run all tests
make test                      # go test -race ./...

# Run benchmarks (bbolt write latency, etc.)
make bench                     # go test -bench=. -benchmem ./...

# Lint (requires golangci-lint installed)
make lint

# Format code
make fmt

# All checks (lint + test + build)
make all
```

### Test Coverage

```
internal/domain                        — 17 tests (models, ULID, errors, hook events)
internal/adapter/store/bbolt           — 10 tests + benchmark (full CRUD, prune, active session)
internal/adapter/ingester/gitdiff      — 4 tests (unified diff parsing, stat merging)
internal/adapter/ingester/lockfile     — 7 tests (npm v2/v3, yarn, scoped packages)
internal/adapter/ingester/shellhist    — 4 tests (zsh, bash, command classification)
internal/adapter/ingester/hook         — 20 tests (Claude Code + Copilot CLI normalization, tool name mapping)
internal/adapter/normalizer/risk       — 6 tests (file/command risk, categories)
internal/adapter/policy/noop           — 4 tests (always-allow evaluator)
internal/adapter/exporter/markdown     — 8 tests (Fix Recipe format)
internal/adapter/exporter/bash         — 6 tests (replay scripts, heredocs)
internal/adapter/exporter/json         — 7 tests (full session JSON)
internal/adapter/commit                — 17 tests (type/scope/subject/body/footer pipeline)
internal/app                           — 22 tests (noise filter, dedup, hook service, export service)
internal/infra/config                  — 5 tests (defaults, load, partial override)
internal/infra/detector                — 10 tests (agent detection, confidence levels)
internal/infra/server                  — 28 tests (health, hooks, REST API, SSE, PID)
internal/infra/cli                     — 6 tests (init command, config generation)
```

## Configuration

Configuration lives at `~/.config/sentinel/config.toml`. If the file doesn't exist, built-in defaults are used.

```toml
[general]
session_timeout = "30m"        # Auto-end sessions after this idle period
retention_days = 90            # Delete sessions older than this

[hooks]
port = 7437                    # Daemon listen port
mode = "observe"               # "observe" (log only) or "enforce" (policy eval)

[recap]
noise_filter = "moderate"      # "aggressive" | "moderate" | "verbose"
shell_history = true           # Include shell history in recaps
# exclude_patterns = ["node_modules/**", ".git/**"]

[commit]
format = "conventional"        # Commit message format
include_session_id = true      # Add session ID to commit trailer
max_subject_len = 72           # Max chars in subject line
```

### Noise Filter Levels

| Level | Behavior |
|-------|----------|
| `verbose` | Show everything — all actions including reads and directory listings |
| `moderate` | Remove directory listings and transitive lockfile deps |
| `aggressive` | Only mutations — hide all observations, reads, and lockfile internals |

## Data Storage

All data is **local-only** — zero network transmission, ever.

Sessions and actions are stored in [bbolt](https://github.com/etcd-io/bbolt) at `~/.local/share/sentinel/sessions.db`.

**Storage design:**
- **ULID-based keys** — 26-char Crockford base32 strings, lexicographically time-sorted
- **Bucket structure** — `sessions/` (Session JSON), `actions/<session_id>/` (ActionRequest JSON), `config/` (runtime state)
- **ACID transactions** — crash-safe, single-writer with concurrent readers
- **Automatic pruning** — sessions older than `retention_days` are cleaned up

## Hook Integration

SentinelOS receives real-time tool call events from AI agents via HTTP hooks:

```
Agent (Claude Code) → PreToolUse POST → localhost:7437/hooks/pre-tool-use
                    ← {"decision": "allow"} or {"decision": "deny", "reason": "..."}

Agent (Claude Code) → PostToolUse POST → localhost:7437/hooks/post-tool-use
                    ← {"status": "recorded"}
```

### Supported Agents

| Agent | Detection | Hook Type | Config File |
|-------|-----------|-----------|-------------|
| Claude Code | Process + env vars | HTTP hooks | `.claude/settings.json` |
| Copilot CLI | Process + env vars | Command hooks (curl) | `.github/hooks/sentinel.json` |
| VS Code | Process detection | Both (reads both config files) | Either |
| Cursor | Process detection | Both | Either |

### Setup

```bash
sentinel init    # auto-detects agents and writes hook configs
                 # daemon auto-starts on first agent session — no sentinel serve needed
```

`sentinel init` merges into existing config files (preserves non-hook keys). The generated configs are committable — your whole team gets hooks on `git clone`.

### REST API

All endpoints are available when the daemon is running (`sentinel serve`):

| Method | Endpoint | Description |
|--------|----------|-------------|
| `GET` | `/health` | Server status, version, mode, uptime |
| `POST` | `/hooks/pre-tool-use` | PreToolUse hook (returns allow/deny decision) |
| `POST` | `/hooks/post-tool-use` | PostToolUse hook (records action) |
| `POST` | `/hooks/session-start` | SessionStart hook (creates session) |
| `POST` | `/hooks/session-end` | SessionEnd hook (finalizes session) |
| `GET` | `/api/v1/sessions` | List sessions (supports `?limit=N&agent=X`) |
| `GET` | `/api/v1/sessions/active` | Get the currently active session |
| `GET` | `/api/v1/sessions/{id}` | Get a specific session |
| `GET` | `/api/v1/sessions/{id}/actions` | Get actions for a session |
| `POST` | `/api/v1/sessions/{id}/end` | End a session via API |
| `GET` | `/api/v1/events` | SSE event stream (real-time updates) |

### SSE Events

Connect to `GET /api/v1/events` for real-time updates:

```
event: action.recorded
data: {"session_id":"...","action":{...}}

event: session.started
data: {"session_id":"..."}

event: hook.decision
data: {"decision":"allow","tool":"Bash"}
```

## Development Status

| Phase | Status | Scope |
|-------|--------|-------|
| Phase 1: Core Infrastructure | ✅ Complete | Domain models, bbolt store, git diff/lockfile parsers, ULID IDs, CI |
| Phase 2: Recap Engine | ✅ Complete | Session management, risk classifier, shell history, recap composer, noise filter, terminal UI |
| Phase 3: Hook Daemon + Export | ✅ Complete | HTTP daemon, hook normalization, REST API, SSE, sentinel init/serve/export/commit/history, multi-agent support |

## Dependencies

| Package | Purpose |
|---------|---------|
| [cobra](https://github.com/spf13/cobra) | CLI framework |
| [bbolt](https://github.com/etcd-io/bbolt) | Embedded KV store (crash-safe) |
| [ulid](https://github.com/oklog/ulid) | Time-sortable unique IDs |
| [koanf](https://github.com/knadh/koanf) | Configuration (TOML + defaults) |
| [lipgloss](https://github.com/charmbracelet/lipgloss) | Terminal styling |

## License

MIT

---

*Built by [Vardö Technologies](https://sentinelos.dev)*