package config

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/knadh/koanf/parsers/toml"
	"github.com/knadh/koanf/providers/file"
	"github.com/knadh/koanf/v2"
)

// Load reads configuration from the TOML file at ConfigPath(),
// merging with defaults. If the file doesn't exist, defaults are used.
func Load() (Config, error) {
	return LoadFrom(ConfigPath())
}

// LoadFrom reads configuration from the specified path.
func LoadFrom(path string) (Config, error) {
	cfg := Default()

	// If config file doesn't exist, return defaults.
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return cfg, nil
	}

	k := koanf.New(".")

	if err := k.Load(file.Provider(path), toml.Parser()); err != nil {
		return cfg, fmt.Errorf("loading config from %s: %w", path, err)
	}

	// Map values onto config struct.
	if v := k.String("general.session_timeout"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			cfg.General.SessionTimeout = d
		}
	}
	if v := k.Int("general.retention_days"); v > 0 {
		cfg.General.RetentionDays = v
	}
	if v := k.Int("hooks.port"); v > 0 {
		cfg.Hooks.Port = v
	}
	if v := k.String("hooks.mode"); v != "" {
		cfg.Hooks.Mode = v
	}
	if v := k.String("recap.noise_filter"); v != "" {
		cfg.Recap.NoiseFilter = v
	}
	if k.Exists("recap.shell_history") {
		cfg.Recap.ShellHistory = k.Bool("recap.shell_history")
	}
	if v := k.Strings("recap.exclude_patterns"); len(v) > 0 {
		cfg.Recap.ExcludePatterns = v
	}
	if v := k.String("commit.format"); v != "" {
		cfg.Commit.Format = v
	}
	if k.Exists("commit.include_session_id") {
		cfg.Commit.IncludeSessionID = k.Bool("commit.include_session_id")
	}
	if v := k.Int("commit.max_subject_len"); v > 0 {
		cfg.Commit.MaxSubjectLen = v
	}
	if v := k.String("data_dir"); v != "" {
		cfg.DataDir = v
	}
	if v := k.String("log_level"); v != "" {
		cfg.LogLevel = v
	}

	return cfg, nil
}

// EnsureDir creates the config directory if it doesn't exist.
func EnsureDir() error {
	return os.MkdirAll(ConfigDir(), 0o755)
}

// EnsureDataDir creates the data directory if it doesn't exist.
func EnsureDataDir(cfg Config) error {
	return os.MkdirAll(filepath.Dir(cfg.DatabasePath()), 0o755)
}

// WriteDefault writes the default config to ConfigPath() if it doesn't exist.
func WriteDefault() error {
	path := ConfigPath()
	if _, err := os.Stat(path); err == nil {
		return nil // already exists
	}

	if err := EnsureDir(); err != nil {
		return err
	}

	content := `# SentinelOS Configuration
# Location: ~/.config/sentinel/config.toml

[general]
session_timeout = "30m"
retention_days = 90

[hooks]
port = 7437
mode = "observe"  # "observe" (Phase 0: log only) or "enforce" (Phase 1+: policy eval)

[recap]
noise_filter = "moderate"  # "aggressive" | "moderate" | "verbose"
shell_history = true
# exclude_patterns = ["node_modules/**", ".git/**"]

[commit]
format = "conventional"
include_session_id = true
max_subject_len = 72
`
	return os.WriteFile(path, []byte(content), 0o644)
}
