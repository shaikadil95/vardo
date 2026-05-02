# SentinelOS — Implementation Tracker

> **Scope:** Weeks 1-3 (Phase 0A: CLI Foundation)  
> **Architecture:** Hexagonal (Ports & Adapters) with SOLID principles  
> **Language:** Go 1.22+  
> **Module:** github.com/vardotech/sentinel

---

## Phase 1: Core Infrastructure (Week 1)

| # | Task | Status | Depends On | Deliverable |
|---|------|--------|------------|-------------|
| 1.1 | Project setup & CI | ✅ Done | — | `sentinel --version` works, CI green |
| 1.2 | Domain models & types | ✅ Done | 1.1 | ActionRequest, RawInput, Session, enums, errors, ULID helpers |
| 1.3 | SessionStore interface | ✅ Done | 1.2 | `port/store.go` with full PRD contract (8 methods) |
| 1.4 | bbolt implementation | ✅ Done | 1.3 | 10 tests pass, BenchmarkRecordAction ~5ms (fsync-bound, async in prod) |
| 1.5 | Ingester interface + RawInput | ✅ Done | 1.2 | `port/ingester.go` + 4 RawInput concrete types |
| 1.6 | Git diff analyzer | ✅ Done | 1.5 | Parses unified diff + stat, handles new/deleted/renamed/binary |
| 1.7 | Lockfile parser: npm | ✅ Done | 1.5 | package-lock.json v2/v3 with scoped package support |
| 1.8 | Lockfile parser: yarn (basic) | ✅ Done | 1.7 | yarn.lock v1 parsing with version extraction |

**Key decisions:**
- No `go-diff` library in this phase. Git diff analyzer parses text output from `git diff --unified=5`. (`go-diff` is Phase 1 post-validation for in-memory file snapshot diffs.)
- No `bubbletea` in Weeks 1-3. Interactive TUI deferred to Week 4. Use lipgloss for styling, stdin for simple prompts.
- ULID generation helper in domain package (wraps `github.com/oklog/ulid/v2`).

---

## Phase 2: Recap Engine (Week 2)

| # | Task | Status | Depends On | Deliverable |
|---|------|--------|------------|-------------|
| 2.1 | Normalizer interface + risk classifier | ✅ Done | 1.2 | `port/normalizer.go` + risk rules from PRD §11.2 |
| 2.2 | Session management (start/end/active) | ✅ Done | 1.4 | `sentinel start` + `sentinel end` commands |
| 2.3 | Shell history parser | ✅ Done | 1.5 | zsh extended + bash plain → []ActionRequest |
| 2.4 | Configuration system (koanf + TOML) | ✅ Done | 1.1 | `~/.config/sentinel/config.toml` loading |
| 2.5 | Recap composer (orchestrator) | ✅ Done | 2.1, 2.2, 1.6, 1.7, 2.3 | Merged, deduped, normalized actions |
| 2.6 | Noise filter | ✅ Done | 2.5, 2.4 | Filtered output per config level |
| 2.7 | Terminal output (recap view) | ✅ Done | 2.6 | Structured display with lipgloss |
| 2.8 | `sentinel recap` CLI command | ✅ Done | 2.7, 2.4 | Full recap pipeline wired end-to-end |

**Key decisions:**
- `sentinel end` is explicit (user runs it) OR implicit (inferred from session timeout / next `sentinel start`).
- Active session stored in bbolt `config/active_session` key.
- Recap works without daemon (reads bbolt directly when no lock contention).
- No interactive menu in recap output yet — just display + exit.

---

## Phase 3: Hook Daemon + Export Engine (Week 3)

| # | Task | Status | Depends On | Deliverable |
|---|------|--------|------------|-------------|
| 3.1 | HTTP daemon core | ✅ Done | 2.2, 2.1 | Go 1.22+ net/http server with hook endpoints, health check, middleware |
| 3.2 | Daemon lifecycle & PID management | ✅ Done | 3.1 | PID file write/read/remove, stale PID cleanup, double-start prevention |
| 3.3 | REST API endpoints | ✅ Done | 3.1 | GET/POST /api/v1/sessions/*, actions, active session |
| 3.4 | SSE event stream | ✅ Done | 3.3 | EventBroker with fan-out, heartbeat, non-blocking broadcast |
| 3.5 | Hook → ActionRequest normalization | ✅ Done | 3.1, 1.4 | Claude Code + Copilot CLI payload normalization, tool name mapping |
| 3.6 | `sentinel init` command | ✅ Done | 3.2 | Agent detection, .claude/settings.json merge, .github/hooks/ for Copilot CLI |
| 3.7 | Export engine (Markdown + Bash + JSON) | ✅ Done | 2.5 | Fix Recipe, replay scripts, JSON export + ExportService dispatch |
| 3.8 | Commit message generator | ✅ Done | 2.5 | Conventional Commits (type/scope/subject/body/footer pipeline) |

**Key decisions:**
- Daemon holds exclusive bbolt lock. CLI commands detect lock and route through HTTP API to daemon. If daemon not running, CLI opens bbolt directly.
- HookResponse JSON contract tested against exact Claude Code format: `{"decision":"allow"}` or `{"decision":"deny","reason":"...","suggestion":"..."}`.
- `sentinel init` merges into existing `.claude/settings.json` (preserves non-hook keys). Never overwrites.
- SSE uses standard `text/event-stream` — no WebSocket.

---

## Architecture

```
cmd/sentinel/main.go              → Entry point, DI wiring, cobra root
internal/
├── domain/                        → Pure models (zero external deps except ulid)
│   ├── action.go                  ActionRequest, ActionType, Category, RiskClass, Decision, Source
│   ├── session.go                 Session, SessionStats, SessionFilter
│   ├── hook.go                    HookEvent, HookResponse
│   ├── raw_input.go               RawInput interface + concrete types
│   ├── commit.go                  CommitMessage
│   └── errors.go                  Sentinel error types (Is/As compatible)
├── port/                          → Interfaces only
│   ├── store.go                   SessionStore (8 methods from PRD §22.1)
│   ├── ingester.go                Ingester: Ingest(ctx, RawInput) ([]ActionRequest, error)
│   ├── normalizer.go              Normalizer: Normalize(ctx, *ActionRequest) error
│   ├── policy.go                  PolicyEvaluator: Evaluate(ctx, ActionRequest) (PolicyDecision, error)
│   ├── exporter.go                Exporter: Export(ctx, Session, ExportFormat) ([]byte, error)
│   ├── hook_handler.go            HookHandler (Pre/PostToolUse, SessionStart/End)
│   └── commit.go                  CommitMessageGenerator: Generate(ctx, Session) (CommitMessage, error)
├── app/                           → Use cases (orchestration)
│   ├── session_service.go         Session lifecycle
│   ├── recap.go                   Recap orchestration (calls ingesters, normalizer)
│   ├── noise_filter.go            Filter logic
│   ├── hook_service.go            Hook processing pipeline
│   └── export_service.go          Export dispatch
├── adapter/                       → Implementations
│   ├── store/bbolt/               SessionStore → bbolt
│   ├── ingester/gitdiff/          Ingester → git diff text parsing
│   ├── ingester/lockfile/         Ingester → npm + yarn lockfiles
│   ├── ingester/shellhist/        Ingester → zsh/bash history
│   ├── ingester/hook/             Ingester → Claude Code hook payloads
│   ├── normalizer/risk/           Normalizer → risk classification
│   ├── policy/noop/               PolicyEvaluator → always allow (Phase 0)
│   ├── exporter/markdown/         Exporter → Fix Recipe
│   ├── exporter/json/             Exporter → JSON
│   └── commit/                    CommitMessageGenerator → Conventional Commits
├── infra/
│   ├── server/                    HTTP daemon (net/http, Go 1.22 routing)
│   │   ├── server.go             Server struct, Start/Stop, graceful shutdown
│   │   ├── hooks.go              POST /hooks/* handlers
│   │   ├── api.go                GET/POST /api/v1/* handlers
│   │   └── sse.go                GET /api/v1/events (Server-Sent Events)
│   ├── cli/                       Cobra commands
│   │   ├── root.go               Root cmd + PersistentPreRunE (config load)
│   │   ├── version.go            --version flag
│   │   ├── start.go              sentinel start
│   │   ├── end.go                sentinel end
│   │   ├── recap.go              sentinel recap
│   │   ├── commit.go             sentinel commit
│   │   ├── export.go             sentinel export
│   │   ├── serve.go              sentinel serve
│   │   ├── init_cmd.go           sentinel init
│   │   └── history.go            sentinel history
│   ├── config/                    koanf TOML loading
│   │   └── config.go
│   └── detector/                  Agent/IDE detection
│       └── detector.go
└── ui/                            Terminal output (lipgloss, no bubbletea)
    ├── recap_view.go
    ├── table.go
    └── colors.go
```

---

## Interface Contracts (from PRD §22.1)

```go
// port/store.go
type SessionStore interface {
    CreateSession(ctx context.Context, session Session) error
    GetSession(ctx context.Context, id string) (Session, error)
    EndSession(ctx context.Context, id string) error
    ListSessions(ctx context.Context, filter SessionFilter) ([]Session, error)
    DeleteSession(ctx context.Context, id string) error
    RecordAction(ctx context.Context, sessionID string, action ActionRequest) error
    GetActions(ctx context.Context, sessionID string) ([]ActionRequest, error)
    PruneBefore(ctx context.Context, before time.Time) (int, error)
}

// port/ingester.go
type Ingester interface {
    Ingest(ctx context.Context, raw RawInput) ([]ActionRequest, error)
}

// port/normalizer.go
type Normalizer interface {
    Normalize(ctx context.Context, req *ActionRequest) error
}

// port/policy.go
type PolicyEvaluator interface {
    Evaluate(ctx context.Context, req ActionRequest) (PolicyDecision, error)
}

// port/exporter.go
type Exporter interface {
    Export(ctx context.Context, session Session, format ExportFormat) ([]byte, error)
}

// port/commit.go
type CommitMessageGenerator interface {
    Generate(ctx context.Context, session Session) (CommitMessage, error)
}

// port/hook_handler.go
type HookHandler interface {
    HandlePreToolUse(ctx context.Context, event HookEvent) (HookResponse, error)
    HandlePostToolUse(ctx context.Context, event HookEvent) error
    HandleSessionStart(ctx context.Context, event HookEvent) error
    HandleSessionEnd(ctx context.Context, event HookEvent) error
}
```

---

## Dependencies (Weeks 1-3 only)

| Library | Version | Purpose | When Needed |
|---------|---------|---------|-------------|
| `go.etcd.io/bbolt` | v1.4.3 | Embedded KV store | Week 1 (task 1.4) |
| `github.com/spf13/cobra` | v1.10.2 | CLI framework | Week 1 (task 1.1) |
| `github.com/charmbracelet/lipgloss` | latest | Terminal styling | Week 2 (task 2.7) |
| `github.com/knadh/koanf/v2` | v2.3.4 | Config management | Week 2 (task 2.4) |
| `github.com/knadh/koanf/parsers/toml` | latest | TOML parser | Week 2 (task 2.4) |
| `github.com/knadh/koanf/providers/file` | latest | File provider | Week 2 (task 2.4) |
| `github.com/oklog/ulid/v2` | v2.1.1 | Time-sortable IDs | Week 1 (task 1.2) |

**NOT included in Weeks 1-3:**
- ~~`github.com/charmbracelet/bubbletea`~~ — deferred to Week 4 (interactive menus)
- ~~`github.com/sergi/go-diff`~~ — deferred to Phase 1 post-validation (file snapshot diffs)

---

## Performance Budgets (with benchmarks)

| Operation | Budget | Benchmark Test |
|-----------|--------|----------------|
| Hook response (PreToolUse) | < 5ms P99 | `BenchmarkPreToolUseHandler` (task 3.1) |
| bbolt RecordAction | < 1ms | `BenchmarkRecordAction` (task 1.4) |
| Recap generation (200 actions) | < 3 seconds | `BenchmarkRecapComposer` (task 2.5) |
| Export to clipboard | < 2 seconds | `BenchmarkExportMarkdown` (task 3.7) |

---

## bbolt Lock Strategy

```
┌────────────────────────────────────────────────────────┐
│ When daemon IS running (sentinel serve):               │
│   Daemon holds exclusive bbolt lock                    │
│   CLI commands → HTTP request to localhost:7437/api/v1 │
│   (sentinel recap, history, export all use HTTP)       │
├────────────────────────────────────────────────────────┤
│ When daemon is NOT running:                            │
│   CLI opens bbolt directly (Timeout: 2s)              │
│   If lock acquired → proceed                          │
│   If timeout → error: "daemon may be running"         │
└────────────────────────────────────────────────────────┘
```

---

## Claude Code Hook Contract (exact format)

**Request from Claude Code → sentinel:**
```json
{
  "hook_type": "PreToolUse",
  "tool_name": "Bash",
  "tool_input": { "command": "pip install debugpy" },
  "session_id": "abc123",
  "agent_id": "claude-code"
}
```

**Response from sentinel → Claude Code:**
```json
{"decision": "allow"}
```
```json
{"decision": "deny", "reason": "...", "suggestion": "..."}
```
```json
{"decision": "allow", "updatedInput": {"command": "pip install debugpy==1.8.1"}}
```

---

## .claude/settings.json (written by `sentinel init`)

```json
{
  "hooks": {
    "PreToolUse": [{"matcher": ".*", "hooks": [{"type": "http", "url": "http://localhost:7437/hooks/pre-tool-use", "timeout": 3000}]}],
    "PostToolUse": [{"matcher": ".*", "hooks": [{"type": "http", "url": "http://localhost:7437/hooks/post-tool-use", "timeout": 2000}]}],
    "SessionStart": [{"matcher": "", "hooks": [{"type": "http", "url": "http://localhost:7437/hooks/session-start", "timeout": 2000}]}],
    "SessionEnd": [{"matcher": "", "hooks": [{"type": "http", "url": "http://localhost:7437/hooks/session-end", "timeout": 5000}]}]
  }
}
```

**Merge logic:** If `.claude/settings.json` exists, read it, set/overwrite only the `"hooks"` key, preserve all other keys, write back. If sentinel hooks already present → skip with "already configured" message.

---

## Change Log

| Date | Change |
|------|--------|
| 2026-05-02 | Initial plan created |
| 2026-05-02 | Review fixes: added RawInput, Normalizer, sentinel end, yarn.lock, PID lifecycle, REST API, SSE, expanded init spec, removed go-diff/bubbletea from scope, added dependency column, added benchmarks, added bbolt lock strategy, added hook contract spec |
| 2025-07-20 | Phase 3 complete: HTTP daemon, hook normalization (Claude Code + Copilot CLI), REST API, SSE, PID lifecycle, sentinel init/serve/export/commit/history commands, export engine (markdown/bash/json), noop policy, agent detector, DI wiring |
