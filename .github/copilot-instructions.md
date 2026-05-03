# Copilot Instructions for SentinelOS

## Commands

```bash
make build        # compile → bin/sentinel
make test         # go test -race -count=1 ./...
make lint         # golangci-lint run ./... (v2.12.1)
make fmt          # go fmt + goimports
make vet          # go vet ./...
make all          # lint + test + build
make bench        # go test -bench=. -benchmem ./...
make tidy         # go mod tidy
make run ARGS=""  # go run ./cmd/sentinel/... with args

# Single test
go test -race ./internal/domain -run TestNewID_IsUnique
go test -race -v ./internal/app -run TestNoiseFilter
```

## Architecture

Hexagonal architecture with strict layer ordering — outer layers depend on inner ones, never the reverse:

```
domain → port → app → adapter → infra
```

| Layer | Path | Role |
|-------|------|------|
| **domain** | `internal/domain/` | Pure Go structs/enums. Zero external imports. Hard invariant. |
| **port** | `internal/port/` | Go interfaces only (`SessionStore`, `Ingester`, `Normalizer`, `PolicyEvaluator`, `Exporter`, `CommitGenerator`) |
| **app** | `internal/app/` | Orchestrates ports: `SessionService`, `HookService`, `RecapService`, `ExportService`, `NoiseFilter` |
| **adapter** | `internal/adapter/` | Implements port interfaces (bbolt, httpstore, ingesters, normalizer, policy, exporters, commit) |
| **infra** | `internal/infra/` | I/O boundary: HTTP server, Cobra CLI, config (koanf/TOML), agent detector |

**Entry point:** `cmd/sentinel/main.go` — manual dependency injection that wires all layers. All adapters are instantiated and assembled here; no DI framework.

### bbolt / httpstore fallback

bbolt is single-writer. When the daemon (`sentinel serve`) holds the lock, the CLI automatically falls back to `httpstore` (HTTP-backed read proxy against the running daemon). The store selection happens at startup:

```go
boltStore, err := bbolt.New(cfg.DatabasePath())
if errors.Is(err, domain.ErrStoreLocked) {
    store = httpstore.New(baseURL) // read-only fallback
}
```

`serverFactory` is only wired when the binary has direct bbolt access.

### Hook processing pipeline

`HookService.HandlePreToolUse`: normalize → classify risk → evaluate policy → return allow/deny  
`HookService.HandlePostToolUse`: normalize → classify risk → resolve session → record to store

On any internal error, hooks return `allow` — SentinelOS must never block the agent.

## Key Conventions

### domain package constraints

- **No external imports ever.** `domain` contains only stdlib + zero third-party packages.
- **`RawInput` is a sealed interface** — uses unexported `rawInputKind() string` method. All four implementations (`GitDiffInput`, `LockfileInput`, `ShellHistoryInput`, `HookPayloadInput`) live in `internal/domain/raw_input.go`. Do not add implementations elsewhere.

### Domain errors

All domain errors are package-level sentinel vars in `internal/domain/errors.go`. Always compare with `errors.Is()`, never string-match:

```go
if errors.Is(err, domain.ErrSessionNotFound) { ... }
```

### ULID keys

Storage keys are ULIDs (`internal/domain/id.go`) — 26-char Crockford base32, lexicographically time-sortable. Use `domain.NewID()` to generate action/session IDs.

### Adding a new Ingester or Exporter

Create a new package under `internal/adapter/ingester/<name>/` or `internal/adapter/exporter/<name>/`. Implement the `port.Ingester` or `port.Exporter` interface. Register the new adapter in `cmd/sentinel/main.go` — no other files need to change (open/closed principle).

### HTTP server routing

Uses Go 1.22+ `net/http` routing with `"METHOD /path"` patterns in `http.NewServeMux`. Do not introduce gorilla/mux or any other router.

### Branch-level session grouping

`domain.Session.Branch` is snapshotted at session start via `git rev-parse --abbrev-ref HEAD`. Detached HEAD → `""`. `RecapService.RecapBranch` and `sentinel history --branch` use `SessionFilter.Branch` which threads through both bbolt and httpstore.

### Configuration

Config lives at `~/.config/sentinel/config.toml` (koanf, TOML). Defaults always apply when file is absent. Noise filter has three levels: `aggressive` (mutations only) | `moderate` (default) | `verbose` (everything).

### Test layout

Tests are in `_test.go` files co-located with each package. There are no separate `test/` directories. Use `-race` flag when running tests (CI enforces it).
