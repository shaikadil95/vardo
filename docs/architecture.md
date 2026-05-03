---
layout: default
title: Architecture
nav_order: 7
---

# Architecture
{: .no_toc }

SentinelOS is built with a strict Hexagonal (Ports & Adapters) architecture. The domain has **zero external dependencies** beyond the standard library and the ULID package. All I/O is routed through interface contracts defined in the `port` package.

## Table of contents
{: .no_toc .text-delta }

1. TOC
{:toc}

---

## Layer Overview

```
┌─────────────────────────────────────────────────────────────────┐
│                         Delivery Layer                           │
│   cmd/sentinel/    infra/cli/    infra/server/                  │
│   (binary entry)   (cobra cmds)  (HTTP daemon)                  │
└────────────────────────────┬────────────────────────────────────┘
                             │ calls (via interfaces)
┌────────────────────────────▼────────────────────────────────────┐
│                       Application Layer                          │
│          app/session_service.go    app/recap.go                  │
│          app/hook_service.go       app/export_service.go         │
│          app/capsule.go                                          │
└────────────────────────────┬────────────────────────────────────┘
                             │ implements
┌────────────────────────────▼────────────────────────────────────┐
│                         Port Layer (interfaces)                  │
│    port/store.go    port/ingester.go    port/normalizer.go       │
│    port/policy.go   port/exporter.go   port/hook_handler.go      │
│    port/commit.go   port/capsule.go                              │
└────────────────────────────┬────────────────────────────────────┘
                             │ defined in
┌────────────────────────────▼────────────────────────────────────┐
│                         Domain Layer                             │
│        domain/action.go    domain/session.go    domain/hook.go   │
│        domain/raw_input.go domain/commit.go     domain/id.go     │
│        domain/capsule.go   domain/errors.go                      │
│   Zero external dependencies (only stdlib + ulid)               │
└─────────────────────────────────────────────────────────────────┘
                             │ implemented by
┌────────────────────────────▼────────────────────────────────────┐
│                       Adapter Layer                              │
│  adapter/store/bbolt/          adapter/normalizer/risk/          │
│  adapter/ingester/gitdiff/     adapter/policy/noop/              │
│  adapter/ingester/lockfile/    adapter/exporter/markdown/        │
│  adapter/ingester/shellhist/   adapter/exporter/bash/            │
│  adapter/ingester/hook/        adapter/exporter/json/            │
│  adapter/capsule/similarity/   adapter/commit/                   │
└─────────────────────────────────────────────────────────────────┘
```

---

## Design Principles

### Hexagonal Architecture (Ports & Adapters)

The application core (domain + app) never references concrete implementations. It only sees the `port` interfaces. This means:
- The store can be swapped from bbolt to PostgreSQL without changing any application code.
- New ingesters (e.g., a VS Code extension events ingester) are added as a new `adapter/ingester/` package — no existing code changes.
- Tests use in-memory fakes that implement the port interfaces.

### Dependency Inversion

High-level modules (app services) define what they need (interfaces in `port/`). Low-level modules (adapters) fulfill those contracts. The binary in `cmd/sentinel/main.go` is the only place where concrete types are instantiated and wired together.

### Interface Segregation

Each interface has a single narrow purpose:

```go
type Ingester interface {
    Ingest(ctx context.Context, raw domain.RawInput) ([]domain.ActionRequest, error)
}

type Normalizer interface {
    Normalize(ctx context.Context, req *domain.ActionRequest) error
}

type PolicyEvaluator interface {
    Evaluate(ctx context.Context, req domain.ActionRequest) (domain.PolicyDecision, error)
}
```

### Sealed RawInput Interface

The `domain.RawInput` interface uses an unexported method (`rawInputKind() string`) to prevent external implementations. Only types defined in the `domain` package can satisfy it:

```go
type RawInput interface {
    rawInputKind() string
}

// Concrete types (all in package domain):
type GitDiffInput struct { ... }
type LockfileInput struct { ... }
type ShellHistoryInput struct { ... }
type HookPayloadInput struct { ... }
```

This prevents ingesters from being called with unexpected input types.

---

## Package Reference

### `domain/`

The pure business model. Zero external dependencies (only `github.com/oklog/ulid/v2`).

| File | Contents |
|------|---------|
| `action.go` | `ActionRequest`, `ActionType`, `Category`, `RiskClass`, `Decision`, `Source` enums, `Result` |
| `session.go` | `Session`, `SessionStats`, `SessionFilter` |
| `hook.go` | `HookEvent`, `HookResponse`, `ClaudeCodeResponse`, `CopilotCLIResponse`, agent/hook type constants |
| `raw_input.go` | `RawInput` sealed interface + `GitDiffInput`, `LockfileInput`, `ShellHistoryInput`, `HookPayloadInput` |
| `commit.go` | `CommitMessage`, `ExportFormat` constants |
| `capsule.go` | `Capsule`, `SurroundingContextInfo`, `CapsuleArtifact`, `CapsuleFilter` |
| `errors.go` | All domain errors (`ErrSessionNotFound`, `ErrCapsuleNotFound`, `ErrDaemonRunning`, etc.) |
| `id.go` | Thread-safe ULID generation (`NewID()`, `NewIDFromTime()`) |

### `port/`

Interface contracts only — no implementations.

| File | Interface |
|------|---------|
| `store.go` | `SessionStore` (8 methods: CRUD + active session + prune) |
| `capsule.go` | `CapsuleStore` (5 methods: Save/Get/Find/Delete/Prune), `SimilarityEvaluator` |
| `ingester.go` | `Ingester` |
| `normalizer.go` | `Normalizer` |
| `policy.go` | `PolicyEvaluator` |
| `exporter.go` | `Exporter` |
| `hook_handler.go` | `HookHandler` (4 methods: Pre/PostToolUse, SessionStart/End) |
| `commit.go` | `CommitMessageGenerator` |

### `app/`

Orchestration services. Each service takes port interfaces as constructor arguments.

| File | Service | Responsibility |
|------|---------|----------------|
| `session_service.go` | `SessionService` | Start/end sessions, record actions, detect project root + agent |
| `recap.go` | `RecapService` | Run all ingesters, normalize, deduplicate, sort, filter, summarize |
| `noise_filter.go` | `NoiseFilter` | Three-level filter (verbose/moderate/aggressive) + user glob patterns |
| `hook_service.go` | `HookService` | Hook pipeline: normalize → classify → policy → record; async capsule creation on session end |
| `export_service.go` | `ExportService` | Chain-of-responsibility dispatch to format-specific exporters |
| `capsule.go` | `CapsuleService` | Create capsules from sessions, find applicable by SCI similarity, build hook context |

### `adapter/`

Concrete implementations of port interfaces.

| Package | Implements | Notes |
|---------|-----------|-------|
| `store/bbolt` | `SessionStore`, `CapsuleStore` | Single-file embedded KV, ACID transactions, 2s lock timeout; `capsules/` bucket auto-created on open |
| `store/httpstore` | `SessionStore`, `CapsuleStore` | Read-only fallback when daemon holds lock; capsule reads delegate to `GET /api/v1/capsules` |
| `capsule/similarity` | `SimilarityEvaluator` | Weighted scoring: branch (0.40), project (0.25), files Jaccard (0.20), agent (0.10), recency (0.05); threshold 0.55 |
| `ingester/gitdiff` | `Ingester` | Parses `git diff --unified=5` + `git diff --stat` text output |
| `ingester/lockfile` | `Ingester` | npm package-lock.json v2/v3 + yarn.lock v1 |
| `ingester/shellhist` | `Ingester` | zsh extended history + bash timestamped history |
| `ingester/hook` | `Ingester` | Claude Code + Copilot CLI payload normalization |
| `normalizer/risk` | `Normalizer` | Rule-based risk classifier (path patterns + command prefixes) |
| `policy/noop` | `PolicyEvaluator` | Always returns `allow` (Phase 3 observe mode) |
| `exporter/markdown` | `Exporter` | "Fix Recipe" markdown report |
| `exporter/bash` | `Exporter` | Executable replay script |
| `exporter/json` | `Exporter` | Full session JSON export |
| `commit` | `CommitMessageGenerator` | Conventional Commits message from action stats |

### `infra/`

Infrastructure concerns that depend on external packages.

| Package | Contents |
|---------|---------|
| `cli/` | Cobra command tree with dependency injection |
| `config/` | TOML loading via koanf, default values, XDG paths |
| `server/` | HTTP daemon (Go 1.22 `net/http`), middleware, SSE, PID management |
| `detector/` | Agent/IDE detection from env vars, directories, and PATH |
| `ui/` | Terminal output formatting with lipgloss |

---

## Data Flow: Recap

```
sentinel recap
    │
    ├─1─▶ store.GetSession()          → load session metadata
    ├─2─▶ store.GetActions()          → load hook-captured actions from bbolt
    │
    ├─3─▶ app.GetGitDiff()            → git diff <checkpoint> (subprocess)
    │      └─▶ gitdiff.Ingest()       → parse unified diff → []ActionRequest
    │
    ├─4─▶ shellhist.Ingest()          → read ~/.zsh_history, filter by time window
    │
    ├─5─▶ risk.Normalize() on all actions
    │
    ├─6─▶ RecapService.deduplicate()
    │      Rule: same target + action_type within 5s → keep highest priority source
    │      Priority: hook(4) > mcp(3) > git_diff(2) > shell_history(1)
    │
    ├─7─▶ sort by timestamp
    │
    ├─8─▶ NoiseFilter.Filter()
    │
    ├─9─▶ buildSummary() → RecapSummary
    │
    └─10─▶ ui.RenderRecap() → colored terminal output
```

## Data Flow: Hook (Real-Time)

```
Agent → POST /hooks/pre-tool-use
    │
    ├─1─▶ server.decodeHookEvent()    → detect agent type, normalize to HookEvent
    │
    ├─2─▶ HookService.HandlePreToolUse()
    │      ├─▶ hookIngester.Ingest()  → HookEvent → ActionRequest
    │      ├─▶ risk.Normalize()       → assign Category + RiskClass
    │      └─▶ noop.Evaluate()        → PolicyDecision{allow}
    │
    ├─3─▶ HookResponse{allow}
    │
    └─4─▶ server.writeAgentResponse() → format for detected agent type
                                        → HTTP 200

Agent → POST /hooks/post-tool-use
    │
    ├─1─▶ decodeHookEvent() + HookService.HandlePostToolUse()
    │      ├─▶ hookIngester.Ingest()  → HookEvent → ActionRequest
    │      ├─▶ risk.Normalize()
    │      ├─▶ resolve session ID (from event.SessionID or active session)
    │      └─▶ store.RecordAction()   → persist to bbolt
    │
    └─2─▶ HTTP 200 { "status": "recorded" }
```

---

## Storage: bbolt

SentinelOS uses [bbolt](https://github.com/etcd-io/bbolt) (etcd's fork of BoltDB) — an embedded, pure-Go key-value store that requires no separate database process.

**Database file:** `~/.local/share/sentinel/sessions.db`

**Bucket structure:**

```
sessions/
  <session-ulid>  →  Session JSON

actions/
  <session-ulid>/
    <action-ulid>  →  ActionRequest JSON

capsules/
  <capsule-ulid>  →  Capsule JSON (SCI + artifact)

config/
  active_session  →  <session-ulid> string
```

**Key design decisions:**

- **ULID keys** are Crockford base32-encoded, lexicographically time-sortable. `ListSessions` iterates in reverse cursor order (newest-first). `GetActions` iterates in forward order (oldest-first = chronological timeline).
- **File lock:** bbolt uses an exclusive file lock. The daemon holds this lock for its lifetime. CLI commands use a 2-second timeout: if the daemon is running and holds the lock, CLI opens fail gracefully.
- **ACID transactions:** all reads use `View()` (concurrent-safe), all writes use `Update()` (serialized). Write operations like `EndSession` compute stats by scanning the actions sub-bucket inside the same transaction.
- **Actions sub-bucket:** each session gets a sub-bucket under `actions/<session_id>/`. Deleting a session deletes its entire actions sub-bucket in one atomic operation.

---

## Data Flow: Context Capsule

```
── Session End ──────────────────────────────────────────────────
POST /hooks/session-end
    │
    ├─1─▶ HookService.HandleSessionEnd()  → store.EndSession()
    │
    └─2─▶ goroutine: CapsuleService.CreateFromSession()
           ├─▶ store.GetSession()          → session metadata (branch, project, agent)
           ├─▶ store.GetActions()          → all recorded actions
           ├─▶ extract mutation targets    → SurroundingContextInfo.Files
           ├─▶ buildActionSummary()        → CapsuleArtifact.ActionSummary
           └─▶ capsuleStore.SaveCapsule()  → capsules/ bucket in bbolt

── Session Start ─────────────────────────────────────────────────
sentinel-session-start.sh
    │
    ├─1─▶ start daemon on-demand
    ├─2─▶ forward payload to /hooks/session-start
    │
    └─3─▶ timeout 5 sentinel capsule find --hook-output
           ├─▶ detectBranchCLI() / detectProjectCLI()   → git subprocesses
           ├─▶ CapsuleService.FindApplicable()
           │    ├─▶ capsuleStore.FindCapsules(Project filter)
           │    ├─▶ SimilarityEvaluator.Score() per candidate
           │    └─▶ return capsules with score ≥ 0.55, sorted by score
           ├─▶ CapsuleService.BuildHookContext()
           │    → JSON: {"hookSpecificOutput": {"additionalContext": "..."}}
           └─▶ stdout → Claude injects as additionalContext
```

## ULID IDs

All sessions and actions use [ULIDs](https://github.com/ulid/spec) (Universally Unique Lexicographically Sortable Identifiers):

- 128 bits total: 48-bit timestamp (millisecond precision) + 80-bit random
- Encoded in Crockford base32: 26 characters, URL-safe, no special characters
- Monotonic entropy: within the same millisecond, ULIDs are generated in strictly increasing order (no clock skew issues)
- Thread-safe via a mutex-protected monotonic entropy source

Example: `01JSTK3M7N2P4Q6R8S0T1V2W3X`

---

## HTTP Server

The daemon uses Go 1.22's enhanced `net/http` router with native path parameter syntax:

```go
mux.HandleFunc("GET /api/v1/sessions/{id}", s.handleGetSession)
mux.HandleFunc("GET /api/v1/sessions/active", s.handleGetActiveSession)
```

Go 1.22+ resolves specific patterns before parameterized ones, so `/sessions/active` correctly takes precedence over `/sessions/{id}`.

The server uses `net.Listen` before `Serve`, which means the actual listening port is available immediately after startup — critical for tests that use port `0` and need the dynamically assigned port.

---

## Dependencies

| Package | Version | Purpose |
|---------|---------|---------|
| [go.etcd.io/bbolt](https://github.com/etcd-io/bbolt) | v1.4.x | Embedded key-value store |
| [github.com/spf13/cobra](https://github.com/spf13/cobra) | v1.10.x | CLI framework |
| [github.com/oklog/ulid/v2](https://github.com/oklog/ulid) | v2.1.x | Time-sortable unique IDs |
| [github.com/knadh/koanf/v2](https://github.com/knadh/koanf) | v2.x | Configuration management |
| [github.com/charmbracelet/lipgloss](https://github.com/charmbracelet/lipgloss) | latest | Terminal styling |

No web framework. No ORM. No reflection-heavy dependencies. The server uses only stdlib `net/http`.
