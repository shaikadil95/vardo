package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"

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
	"github.com/vardotech/sentinel/internal/adapter/vcs/gitexec"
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

	if err := config.EnsureDataDir(cfg); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "error: creating data dir: %v\n", err)
		os.Exit(1)
	}

	// Open bbolt store. If locked (daemon is running), fall back to HTTP store
	// for read-only access. Write operations are only available via boltStore.
	var readStore port.ReadableSessionStore
	var writeStore port.SessionStore
	var storeCloser func() error

	vcs := gitexec.New()

	boltStore, err := bbolt.New(cfg.DatabasePath())
	if err != nil {
		if !errors.Is(err, domain.ErrStoreLocked) {
			_, _ = fmt.Fprintf(os.Stderr, "error: cannot open store: %v\n", err)
			os.Exit(1)
		}
		// Daemon holds the lock — use HTTP-backed store for reads only.
		baseURL := fmt.Sprintf("http://localhost:%d", cfg.Hooks.Port)
		readStore = httpstore.New(baseURL)
		storeCloser = func() error { return nil }
		_, _ = fmt.Fprintf(os.Stderr, "note: using daemon API (store locked by sentinel serve)\n")
	} else {
		readStore = boltStore
		writeStore = boltStore
		storeCloser = boltStore.Close
	}
	defer func() { _ = storeCloser() }()

	var closeOnce sync.Once
	closeStoreOnce := func() error {
		var closeErr error
		closeOnce.Do(func() { closeErr = storeCloser() })
		return closeErr
	}

	// Core services — SessionService and HookService require write access.
	// They are only wired when boltStore is directly available.
	var sessionSvc *app.SessionService
	if writeStore != nil {
		sessionSvc = app.NewSessionService(writeStore, vcs)
	}

	normalizer := risk.New()
	noiseFilter := app.NewNoiseFilter(app.FilterLevel(cfg.Recap.NoiseFilter), cfg.Recap.ExcludePatterns)

	ingesters := []port.Ingester{
		gitdiff.New(),
		lockfile.New(),
		shellhist.New(),
	}

	recapSvc := app.NewRecapService(readStore, normalizer, ingesters, noiseFilter, vcs)

	exporters := []port.Exporter{
		mdExporter.New(),
		bashExporter.New(),
		jsonExporter.New(),
	}
	exportSvc := app.NewExportService(readStore, exporters, noiseFilter)

	commitGen := commitAdapter.New()

	// Server factory — only functional when we have direct store access.
	var serverFactory func() *server.Server
	if boltStore != nil {
		hookNorm := hookIngester.New()
		policy := noop.New()
		hookSvc := app.NewHookService(writeStore, normalizer, policy, hookNorm, vcs)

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
				})
		}
	}

	deps := &cli.Dependencies{
		SessionService: sessionSvc,
		RecapService:   recapSvc,
		ExportService:  exportSvc,
		CommitGen:      commitGen,
		Store:          readStore,
		WriteStore:     writeStore,
		Config:         &cfg,
		ServerFactory:  serverFactory,
		CloseStore:     closeStoreOnce,
	}

	if err := cli.ExecuteWith(deps); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}
