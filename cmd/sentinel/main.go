package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"

	"github.com/vardotech/sentinel/internal/adapter/capsule/similarity"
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
	"github.com/vardotech/sentinel/internal/adapter/store/httpstore"
	"github.com/vardotech/sentinel/internal/app"
	"github.com/vardotech/sentinel/internal/domain"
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

	// Open bbolt store. If locked (daemon is running), fall back to HTTP store.
	var store port.SessionStore
	var capsuleStore port.CapsuleStore
	var storeCloser func() error

	boltStore, err := bbolt.New(cfg.DatabasePath())
	if err != nil {
		if !errors.Is(err, domain.ErrStoreLocked) {
			_, _ = fmt.Fprintf(os.Stderr, "error: cannot open store: %v\n", err)
			os.Exit(1)
		}
		// Daemon holds the lock — use HTTP-backed store for read operations.
		baseURL := fmt.Sprintf("http://localhost:%d", cfg.Hooks.Port)
		httpStore := httpstore.New(baseURL)
		store = httpStore
		capsuleStore = httpStore
		storeCloser = func() error { return nil }
		_, _ = fmt.Fprintf(os.Stderr, "note: using daemon API (store locked by sentinel serve)\n")
	} else {
		store = boltStore
		capsuleStore = boltStore
		storeCloser = boltStore.Close
	}
	defer func() { _ = storeCloser() }()

	// closeStoreOnce wraps storeCloser so it is idempotent; 'sentinel start'
	// calls this before launching the daemon to release the bbolt write lock.
	var closeOnce sync.Once
	closeStoreOnce := func() error {
		var closeErr error
		closeOnce.Do(func() { closeErr = storeCloser() })
		return closeErr
	}

	// Capsule service — wired before other services since HookService depends on it.
	evaluator := similarity.New()
	capsuleSvc := app.NewCapsuleService(store, capsuleStore, evaluator)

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

	// Server factory (only functional when we have direct store access).
	var serverFactory func() *server.Server
	if boltStore != nil {
		// Hook pipeline: normalizer → risk classifier → policy → recorder.
		hookNorm := hookIngester.New()
		policy := noop.New()
		hookSvc := app.NewHookService(store, normalizer, policy, hookNorm, capsuleSvc)

		serverFactory = func() *server.Server {
			return server.New(server.Config{
				Port:    cfg.Hooks.Port,
				Mode:    cfg.Hooks.Mode,
				Version: "dev",
			}, hookSvc, boltStore).
				WithSessionCreator(func(ctx context.Context, opts server.SessionCreateOptions) (domain.Session, error) {
					return sessionSvc.StartSession(ctx, app.StartOptions{
						Agent:       opts.Agent,
						ProjectRoot: opts.Project,
						Branch:      opts.Branch,
					})
				}).
				WithCapsuleStore(boltStore)
		}
	}

	deps := &cli.Dependencies{
		SessionService: sessionSvc,
		RecapService:   recapSvc,
		ExportService:  exportSvc,
		CapsuleService: capsuleSvc,
		CommitGen:      commitGen,
		Store:          store,
		Config:         &cfg,
		ServerFactory:  serverFactory,
		CloseStore:     closeStoreOnce,
	}

	if err := cli.ExecuteWith(deps); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}
