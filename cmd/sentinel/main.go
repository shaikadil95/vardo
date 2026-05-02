package main

import (
	"fmt"
	"os"

	"github.com/vardotech/sentinel/internal/adapter/ingester/gitdiff"
	"github.com/vardotech/sentinel/internal/adapter/ingester/lockfile"
	"github.com/vardotech/sentinel/internal/adapter/ingester/shellhist"
	"github.com/vardotech/sentinel/internal/adapter/normalizer/risk"
	"github.com/vardotech/sentinel/internal/adapter/store/bbolt"
	"github.com/vardotech/sentinel/internal/app"
	"github.com/vardotech/sentinel/internal/infra/cli"
	"github.com/vardotech/sentinel/internal/infra/config"
	"github.com/vardotech/sentinel/internal/port"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "warning: loading config: %v (using defaults)\n", err)
		cfg = config.Default()
	}

	// Ensure data directory exists.
	if err := config.EnsureDataDir(cfg); err != nil {
		fmt.Fprintf(os.Stderr, "error: creating data dir: %v\n", err)
		os.Exit(1)
	}

	// Open bbolt store (timeout is built into bbolt.New).
	store, err := bbolt.New(cfg.DatabasePath())
	if err != nil {
		// If locked, fall back to CLI without store (version, help still work).
		fmt.Fprintf(os.Stderr, "warning: opening store: %v (some commands unavailable)\n", err)
		if err := cli.Execute(); err != nil {
			os.Exit(1)
		}
		return
	}
	defer store.Close()

	sessionSvc := app.NewSessionService(store)

	// Build ingesters.
	ingesters := []port.Ingester{
		gitdiff.New(),
		lockfile.New(),
		shellhist.New(),
	}

	// Build normalizer and noise filter.
	normalizer := risk.New()
	noiseFilter := app.NewNoiseFilter(app.FilterLevel(cfg.Recap.NoiseFilter), cfg.Recap.ExcludePatterns)

	recapSvc := app.NewRecapService(store, normalizer, ingesters, noiseFilter)

	deps := &cli.Dependencies{
		SessionService: sessionSvc,
		RecapService:   recapSvc,
	}

	if err := cli.ExecuteWith(deps); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}
