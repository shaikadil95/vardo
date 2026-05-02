# SentinelOS

**AI agent action recorder and safety checker.**

SentinelOS makes AI agent work **visible, safe, and reproducible**. It ships as a single Go binary (`sentinel`) that captures every AI agent action through agent hooks, MCP tool servers, and git analysis — then presents structured session summaries and exports.

## What It Does

- **Records** every file edit, package install, and shell command your AI agent makes
- **Structures** sessions into readable summaries with packages, files, and commands
- **Detects** ghost installs — packages the agent installed but didn't add to project files
- **Exports** Fix Recipes (Markdown), commit messages (Conventional Commits), and bash replay scripts
- **Intercepts** agent tool calls via HTTP hooks (Claude Code, VS Code Agent Mode) with allow/deny decisions

## Quick Start

```bash
# Install
brew install sentinel          # macOS (when published)
# or build from source:
make build
./bin/sentinel --version

# Start a session, run your AI agent, then recap
sentinel start
# ... use your AI agent ...
sentinel recap

# Or set up hooks for real-time capture
sentinel init                  # detects Claude Code / VS Code, writes hook configs
sentinel serve                 # starts daemon on localhost:7437
```

## Architecture

```
cmd/sentinel/              → CLI entry point
internal/
├── domain/                → Pure business models (zero external deps)
├── port/                  → Interface contracts (SessionStore, Ingester, Exporter, etc.)
├── app/                   → Application services (recap, session lifecycle, hooks)
├── adapter/               → Implementations
│   ├── store/bbolt/       →   bbolt embedded KV store
│   ├── ingester/gitdiff/  →   git diff text parser
│   ├── ingester/lockfile/ →   npm + yarn lockfile parser
│   ├── ingester/shellhist/→   zsh/bash history parser
│   ├── ingester/hook/     →   Claude Code hook payload normalizer
│   ├── normalizer/risk/   →   Risk classification
│   ├── policy/noop/       →   Phase 0: always allow
│   ├── exporter/markdown/ →   Fix Recipe export
│   └── commit/            →   Conventional Commits generator
├── infra/
│   ├── server/            →   HTTP daemon (hook endpoints + REST API + SSE)
│   ├── cli/               →   Cobra CLI commands
│   └── config/            →   TOML configuration (koanf)
└── ui/                    → Terminal output formatting (lipgloss)
```

**Design Principles:** Hexagonal architecture (ports & adapters), SOLID throughout, dependency inversion, interface segregation. All external boundaries are behind interfaces for testability.

## Building

**Prerequisites:** Go 1.22+ (uses enhanced net/http routing)

```bash
# Build
make build                     # → bin/sentinel

# Run tests
make test                      # go test -race ./...

# Run benchmarks
make bench                     # go test -bench=. -benchmem ./...

# Lint (requires golangci-lint)
make lint

# Format
make fmt

# All checks
make all                       # lint + test + build
```

## Configuration

Configuration lives at `~/.config/sentinel/config.toml`:

```toml
[general]
session_timeout = "30m"
retention_days = 90

[hooks]
port = 7437
mode = "observe"               # "observe" (Phase 0) or "enforce" (Phase 1)

[recap]
noise_filter = "moderate"      # "aggressive" | "moderate" | "verbose"
shell_history = true

[commit]
format = "conventional"
include_session_id = true
```

## Data Storage

All data is **local-only** (zero network transmission). Sessions and actions are stored in bbolt at `~/.local/share/sentinel/sessions.db`.

- ULID-based keys for natural time ordering
- ACID transactions (crash-safe)
- 90-day default retention with automatic pruning

## Hook Integration

SentinelOS receives real-time tool call events from AI agents via HTTP hooks:

```
Agent (Claude Code) → PreToolUse POST → localhost:7437/hooks/pre-tool-use
                    ← {"decision": "allow"} or {"decision": "deny", "reason": "..."}

Agent (Claude Code) → PostToolUse POST → localhost:7437/hooks/post-tool-use
                    ← {"status": "recorded"}
```

Run `sentinel init` to auto-configure hooks for detected agents. The generated `.claude/settings.json` is committable — your whole team gets hooks on `git clone`.

## Development Status

| Phase | Status | Scope |
|-------|--------|-------|
| Phase 1: Core Infrastructure | ✅ Complete | Domain models, bbolt store, git diff/lockfile parsers |
| Phase 2: Recap Engine | 🔨 In Progress | Session management, shell history, recap composer, terminal output |
| Phase 3: Hook Daemon + Export | ⬜ Pending | HTTP daemon, hook normalization, init, exports, commit gen |

## License

MIT

---

*Built by [Vardö Technologies](https://sentinelos.dev)*