# SentinelOS

**AI agent action recorder and safety checker.**

SentinelOS makes AI agent work **visible, safe, and reproducible**. It ships as a single Go binary (`sentinel`) that captures every AI agent action through agent hooks, MCP tool servers, and git analysis — then presents structured session summaries and exports.

## What It Does

- **Records** every file edit, package install, and shell command your AI agent makes
- **Structures** sessions into readable summaries with packages, files, and commands
- **Classifies** actions by risk level (low → critical) with rule-based analysis
- **Filters** noise with configurable levels — see only what matters
- **Detects** ghost installs — packages the agent installed but didn't add to project files
- **Exports** Fix Recipes (Markdown), commit messages (Conventional Commits), and bash replay scripts
- **Intercepts** agent tool calls via HTTP hooks (Claude Code, VS Code Agent Mode) with allow/deny decisions

## Quick Start

```bash
# Build from source
make build
./bin/sentinel --version

# Start a session, run your AI agent, then recap
sentinel start
# ... use your AI agent ...
sentinel recap <session-id>

# End the session
sentinel end <session-id>
```

### Coming in Phase 3

```bash
# Set up hooks for real-time capture
sentinel init                  # detects Claude Code / VS Code, writes hook configs
sentinel serve                 # starts daemon on localhost:7437
```

## CLI Commands

| Command | Description |
|---------|-------------|
| `sentinel start` | Start a new recording session (auto-detects project root + agent) |
| `sentinel end <id>` | End a session and compute final stats |
| `sentinel recap <id>` | Show structured recap with packages, files, commands |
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

## Architecture

```
cmd/sentinel/                  → CLI entry point + dependency wiring
internal/
├── domain/                    → Pure business models (zero external deps)
│   ├── action.go              →   ActionRequest, enums (ActionType, RiskClass, etc.)
│   ├── session.go             →   Session, SessionStats, SessionFilter
│   ├── hook.go                →   HookEvent, HookResponse, PolicyDecision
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
│   └── noise_filter.go        →   Action noise filter (3 levels)
├── adapter/                   → Interface implementations
│   ├── store/bbolt/           →   bbolt embedded KV store (ACID, crash-safe)
│   ├── ingester/gitdiff/      →   git diff unified text parser
│   ├── ingester/lockfile/     →   npm (package-lock.json v2/v3) + yarn.lock v1
│   ├── ingester/shellhist/    →   zsh extended + bash timestamp history
│   ├── ingester/hook/         →   (Phase 3) Claude Code hook payload normalizer
│   ├── normalizer/risk/       →   Rule-based risk classifier
│   ├── policy/noop/           →   (Phase 3) Always-allow policy
│   ├── exporter/markdown/     →   (Phase 3) Fix Recipe export
│   └── commit/                →   (Phase 3) Conventional Commits generator
├── infra/
│   ├── server/                →   (Phase 3) HTTP daemon
│   ├── cli/                   →   Cobra CLI commands (start, end, recap)
│   └── config/                →   TOML configuration (koanf)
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
internal/domain              — 11 tests (models, ULID, errors)
internal/adapter/store/bbolt — 10 tests + benchmark (full CRUD, prune, active session)
internal/adapter/ingester/gitdiff   — 4 tests (unified diff parsing, stat merging)
internal/adapter/ingester/lockfile  — 7 tests (npm v2/v3, yarn, scoped packages)
internal/adapter/ingester/shellhist — 4 tests (zsh, bash, command classification)
internal/adapter/normalizer/risk    — 6 tests (file/command risk, categories)
internal/infra/config               — 5 tests (defaults, load, partial override)
internal/app                        — 6 tests (noise filter, dedup, summary)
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

## Hook Integration (Phase 3 — Upcoming)

SentinelOS will receive real-time tool call events from AI agents via HTTP hooks:

```
Agent (Claude Code) → PreToolUse POST → localhost:7437/hooks/pre-tool-use
                    ← {"decision": "allow"} or {"decision": "deny", "reason": "..."}

Agent (Claude Code) → PostToolUse POST → localhost:7437/hooks/post-tool-use
                    ← {"status": "recorded"}
```

`sentinel init` will auto-configure hooks for detected agents. The generated `.claude/settings.json` is committable — your whole team gets hooks on `git clone`.

## Development Status

| Phase | Status | Scope |
|-------|--------|-------|
| Phase 1: Core Infrastructure | ✅ Complete | Domain models, bbolt store, git diff/lockfile parsers, ULID IDs, CI |
| Phase 2: Recap Engine | ✅ Complete | Session management, risk classifier, shell history, recap composer, noise filter, terminal UI |
| Phase 3: Hook Daemon + Export | ⬜ Pending | HTTP daemon, hook normalization, sentinel init, REST API, SSE, exports, commit gen |

### Phase 3 Scope (Next)

- HTTP daemon (`sentinel serve`) with PID lifecycle management
- Hook → ActionRequest normalization (Claude Code PreToolUse/PostToolUse)
- `sentinel init` — agent detection + hook config writing
- REST API: `GET /sessions`, `GET /sessions/:id/actions`, `GET /sessions/active`
- SSE event stream (`GET /events`) for VS Code extension
- Export engine: Fix Recipe Markdown + bash replay
- Conventional Commits message generator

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