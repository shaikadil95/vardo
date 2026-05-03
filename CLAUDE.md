# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

**SentinelOS** — an AI agent action recorder and safety checker. It intercepts tool calls from Claude Code, Copilot CLI, VS Code, and Cursor via HTTP hooks, records file edits/shell commands/package installs into sessions, classifies risk, and exports structured summaries (Fix Recipes, bash replay scripts, JSON) or Conventional Commit messages.

## Commands

```bash
make build        # compile → bin/sentinel
make test         # go test -race -count=1 ./...
make lint         # golangci-lint run ./...
make fmt          # go fmt + goimports
make vet          # go vet ./...
make all          # lint + test + build
make tidy         # go mod tidy
make run ARGS=""  # go run ./cmd/sentinel/... with args
make clean        # remove bin/ and go build cache

# Single test
go test -race ./internal/domain -run TestNewID_IsUnique
go test -race -v ./internal/app -run TestNoiseFilter
```

## Architecture

The project uses **hexagonal architecture** (ports & adapters). The layers are strictly ordered — outer layers depend on inner ones, never the reverse:

```
domain → port → app → adapter → infra
```

- **`internal/domain/`** — pure Go structs and enums with zero external imports. `ActionType`, `RiskClass`, `Decision`, `Session`, `HookEvent`, `RawInput` (sealed interface with 4 implementations), `Capsule`, `SurroundingContextInfo` all live here.
- **`internal/port/`** — Go interfaces that define the contracts between layers (`SessionStore`, `CapsuleStore`, `SimilarityEvaluator`, `Ingester`, `Normalizer`, `PolicyEvaluator`, `Exporter`, `HookHandler`, `CommitGenerator`).
- **`internal/app/`** — application services that orchestrate ports: `SessionService` (session lifecycle), `HookService` (normalize → classify → policy → record pipeline), `RecapService` (multi-ingester coordination), `ExportService` (chain-of-responsibility dispatch), `CapsuleService` (capsule create/find/inject), `NoiseFilter` (3 levels: aggressive/moderate/verbose).
- **`internal/adapter/`** — concrete implementations of the port interfaces:
  - `store/bbolt` — embedded KV store (ACID, crash-safe). `store/httpstore` — HTTP-backed fallback.
  - `capsule/similarity` — weighted SimilarityEvaluator (branch/project/files/agent/recency scoring, Jaccard file overlap, activation threshold 0.55).
  - `ingester/gitdiff`, `ingester/lockfile`, `ingester/shellhist`, `ingester/hook` — parse git diffs, npm/yarn lockfiles, zsh/bash history, and agent hook payloads respectively.
  - `normalizer/risk` — rule-based risk classifier.
  - `policy/noop` — always-allow evaluator (Phase 0 placeholder).
  - `exporter/markdown`, `exporter/bash`, `exporter/json` — export format implementations.
  - `commit/` — Conventional Commits message generator.
- **`internal/infra/`** — I/O boundary:
  - `server/` — Go 1.22+ `net/http` HTTP daemon. `hooks.go` receives `POST /hooks/*` from agents; `api.go` serves `GET|POST /api/v1/*` including capsule endpoints; `sse.go` streams real-time events to IDE extensions.
  - `cli/` — Cobra commands (`start`, `end`, `recap`, `serve`, `stop`, `restart`, `init`, `export`, `commit`, `history`, `capsule`). `start` auto-launches the daemon if not running (polls `/health`), then creates a session via `POST /api/v1/sessions`. `stop`/`restart` manage the daemon lifecycle via PID file + SIGTERM.
  - `init_cmd.go` — `sentinel init` writes Claude Code hook config (`.claude/settings.json` + bash scripts in `.claude/hooks/scripts/`) and Copilot CLI config (`.github/hooks/sentinel.json` + bash scripts). **The SessionStart hook scripts auto-start the daemon on-demand** — developers never need to run `sentinel serve` manually.
  - `config/` — TOML config via koanf with defaults.
  - `detector/` — detects which agent/IDE is running (Claude Code, Copilot CLI, VS Code, Cursor).
- **`internal/ui/`** — terminal rendering with lipgloss (color palette, recap view).
- **`cmd/sentinel/main.go`** — entry point; wires all dependencies via manual injection. If bbolt is locked (daemon running), falls back to `httpstore` for read-only REST access.

## Hook Auto-Session Design

`sentinel init` generates hook scripts that make the daemon and session lifecycle fully automatic:

- **Claude Code** (`SessionStart` → `type: command`, 15 s timeout):
  - Script at `.claude/hooks/scripts/sentinel-session-start.sh` checks `/health`, starts `sentinel serve` via `nohup` if not running, polls up to 10 s, forwards the hook payload, then runs `sentinel capsule find --hook-output` (5 s timeout guard) to inject prior session context as `additionalContext`. Falls back to branch-name only if no applicable capsule is found.
  - `toolArgs` wire format: object in payload → `tool_input` in canonical `HookEvent`. Timeout in `settings.json` is **seconds**, not milliseconds.

- **Copilot CLI** (`sessionStart` → `type: command`, 30 s timeout):
  - Script at `.github/hooks/scripts/sentinel-session-start.sh` generates a `$PPID`-scoped UUID session ID, writes it to `/tmp/sentinel-${PPID}.session`, starts the daemon on-demand, then injects `sessionId` into the payload (using `jq` if available, `sed` fallback).
  - `toolArgs` wire format: **JSON-encoded string** (not object) — `applyCopilotFields` double-unmarshals. `timestamp` is **Unix milliseconds** (integer) — stripped from payload before struct decode to avoid `time.Time.UnmarshalJSON` error, then converted via `time.UnixMilli(ms)`.
  - **Session-start/end payloads are minimal** — only `sessionId`, `timestamp`, and `cwd` are present (no `toolName`, no `hookEventName`). Agent detection falls back to the `sessionId` camelCase key. Timestamp stripping is agent-agnostic (checks for non-string value) so misdetection never causes parse failures.

## Branch-level Session Grouping

`domain.Session` carries a `Branch` field (auto-detected via `git rev-parse --abbrev-ref HEAD` at session start, detached HEAD → `""`). This enables multi-session aggregation across a feature branch:

- `sentinel recap --branch <name>` → `RecapService.RecapBranch`: lists all sessions on the branch, aggregates hook-captured actions from all of them, runs one git diff from the **earliest checkpoint** (branch cut) to HEAD, deduplicates, and returns a unified `RecapResult` with `Branch` and `SessionCount` set.
- `sentinel commit --branch <name>` → aggregates actions from all branch sessions for a PR-quality commit message.
- `sentinel history --branch <name>` → filters the session list.
- `SessionFilter.Branch` is forwarded through bbolt (`matchesFilter`) and httpstore (`branch=` query param) and the server API (`GET /api/v1/sessions?branch=`, `POST /api/v1/sessions` body).

**Known limitation (backlog):** Branch is a snapshot at session start. If the developer switches branches mid-session, the session stays tagged on the original branch. Fix: opt-in `post-checkout` git hook to auto-rotate sessions on branch switch (check `$3 == 1`).

## Context Capsule Design

Context Capsules are self-contained bundles of a completed AI session that enable cross-agent context continuity. Based on Spence & Clarke 2006 "Preserving Context with Context Capsules" (AAAI).

**Structure:** `Capsule` = `CapsuleArtifact` (action summary + transcript path) + `SCI` (Surrounding Context Information: branch, project, files touched, agent, checkpoint, time range).

**Auto-create flow:** When `HookService.HandleSessionEnd` fires, an async goroutine calls `CapsuleService.CreateFromSession` — extracts mutation-target files from the session's action list, builds a plain-text `ActionSummary`, and persists the capsule to the `capsules/` bbolt bucket.

**Injection flow:** The `SessionStart` hook script calls `sentinel capsule find --hook-output`. `CapsuleService.FindApplicable` scores candidate capsules using a weighted similarity function (branch=0.40, project=0.25, files Jaccard=0.20, agent=0.10, recency=0.05). Capsules scoring ≥ 0.55 are activated. `BuildHookContext` formats the result as JSON for Claude's `additionalContext`.

**Use case:** Developer brainstorms in Copilot CLI, switches to Claude Code — the Copilot session context is automatically injected at Claude Code startup.

**Storage:** New `capsules/` top-level bbolt bucket (safe migration — `CreateBucketIfNotExists` on open). `port.CapsuleStore` and `port.SimilarityEvaluator` are separate interfaces so the scoring algorithm is independently swappable.

**Phase 2 (backlog):** Read `CapsuleArtifact.TranscriptPath` (JSONL stored from `HookEvent.TranscriptPath`) to include conversation turns in the context digest.

**CLI:** `sentinel capsule [create|list|show|find|delete]`. `find --hook-output` is the machine-facing subcommand used by the hook script.

**REST API:** `GET /api/v1/capsules` and `GET /api/v1/capsules/{id}` on the daemon. The `httpstore` delegates these reads so `sentinel capsule find` works even when the daemon holds the bbolt lock.

## Key Design Constraints

- The `domain` package must stay free of external imports — violations break the architecture invariant.
- `RawInput` is a sealed interface (unexported method); all implementations must live inside `internal/domain`.
- Storage uses ULID keys (`internal/domain/id.go`) — lexicographically time-sorted, crash-safe via bbolt transactions.
- The server uses Go 1.22+ routing (`method path` patterns in `http.NewServeMux`); do not downgrade to gorilla/mux or similar.
- CI runs golangci-lint v2.12.1 — run `make lint` before committing to catch issues early.
