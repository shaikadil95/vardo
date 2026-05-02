package main

import (
	"fmt"
	"os"

	commitAdapter "github.com/vardotech/sentinel/internal/adapter/commit"
	bashExporter "github.com/vardotech/sentinel/internal/adapter/exporter/bash"
	jsonExporter "github.com/vardotech/sentinel/internal/adapter/exporter/json"
	mdExporter "github.com/vardotech/sentinel/internal/adapter/exporter/markdown"
	"github.com/vardotech/sentinel/internal/adapter/ingester/gitdiff"
	hookIngester "github.com/vardotech/sentinel/internal/adapter/ingester/hook"
	"github.com/vardotech/sentinel/internal/adapter/ingester/lockfile"
	"github.com/vardotech/sentinel/internal/adapter/ingester/shellhist"
	"github.com/vardotech/sentinel/internal/adapter/normalizer/risk"
	"github.com/vardotech/sentinel/internal/adapter/policy/noop"
	"github.com/vardotech/sentinel/internal/adapter/store/bbolt"
	"github.com/vardotech/sentinel/internal/app"
	"github.com/vardotech/sentinel/internal/infra/cli"
	"github.com/vardotech/sentinel/internal/infra/config"
	"github.com/vardotech/sentinel/internal/infra/server"
	"github.com/vardotech/sentinel/internal/port"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "warning: loading config: %v (using defaults)\n", err)
		cfg = config.Default()
	}

	// Ensure data directory exists.
	if err := config.EnsureDataDir(cfg); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "error: creating data dir: %v\n", err)
		os.Exit(1)
	}

	// Open bbolt store (timeout is built into bbolt.New).
	store, err := bbolt.New(cfg.DatabasePath())
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "error: cannot open store: %v\n", err)
		_, _ = fmt.Fprintf(os.Stderr, "hint: the sentinel daemon may be holding the database lock.\n")
		_, _ = fmt.Fprintf(os.Stderr, "      Use the REST API while the daemon is running:\n")
		_, _ = fmt.Fprintf(os.Stderr, "        curl http://localhost:%d/api/v1/sessions\n", cfg.Hooks.Port)
		os.Exit(1)
	}
	defer func() { _ = store.Close() }()

	// Core services.
	sessionSvc := app.NewSessionService(store)
	normalizer := risk.New()
	noiseFilter := app.NewNoiseFilter(app.FilterLevel(cfg.Recap.NoiseFilter), cfg.Recap.ExcludePatterns)

	// Ingesters.
	ingesters := []port.Ingester{
		gitdiff.New(),
		lockfile.New(),
		shellhist.New(),
	}

	recapSvc := app.NewRecapService(store, normalizer, ingesters, noiseFilter)

	// Export engine.
	exporters := []port.Exporter{
		mdExporter.New(),
		bashExporter.New(),
		jsonExporter.New(),
	}
	exportSvc := app.NewExportService(store, exporters, noiseFilter)

	// Commit message generator.
	commitGen := commitAdapter.New()

	// Hook pipeline: normalizer → risk classifier → policy → recorder.
	hookNorm := hookIngester.New()
	policy := noop.New()
	hookSvc := app.NewHookService(store, normalizer, policy, hookNorm)

	// Server factory (creates a new server instance for the daemon).
	serverFactory := func() *server.Server {
		return server.New(server.Config{
			Port:    cfg.Hooks.Port,
			Mode:    cfg.Hooks.Mode,
			Version: "dev",
		}, hookSvc, store)
	}

	deps := &cli.Dependencies{
		SessionService: sessionSvc,
		RecapService:   recapSvc,
		ExportService:  exportSvc,
		CommitGen:      commitGen,
		Store:          store,
		Config:         &cfg,
		ServerFactory:  serverFactory,
	}

	if err := cli.ExecuteWith(deps); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}
