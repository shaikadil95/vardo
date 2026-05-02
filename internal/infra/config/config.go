package config

import (
	"os"
	"path/filepath"
	"time"
)

// Config holds all sentinel configuration.
type Config struct {
	General  GeneralConfig  `json:"general"`
	Hooks    HooksConfig    `json:"hooks"`
	Recap    RecapConfig    `json:"recap"`
	Commit   CommitConfig   `json:"commit"`
	DataDir  string         `json:"data_dir"`
	LogLevel string         `json:"log_level"`
}

// GeneralConfig contains general application settings.
type GeneralConfig struct {
	SessionTimeout time.Duration `json:"session_timeout"`
	RetentionDays  int           `json:"retention_days"`
}

// HooksConfig contains hook daemon settings.
type HooksConfig struct {
	Port int    `json:"port"`
	Mode string `json:"mode"` // "observe" or "enforce"
}

// RecapConfig contains recap engine settings.
type RecapConfig struct {
	NoiseFilter     string   `json:"noise_filter"`     // "aggressive", "moderate", "verbose"
	ShellHistory    bool     `json:"shell_history"`
	ExcludePatterns []string `json:"exclude_patterns"`
}

// CommitConfig contains commit message generator settings.
type CommitConfig struct {
	Format           string `json:"format"`             // "conventional"
	IncludeSessionID bool   `json:"include_session_id"`
	MaxSubjectLen    int    `json:"max_subject_len"`
}

// Default returns a Config with sane default values.
func Default() Config {
	return Config{
		General: GeneralConfig{
			SessionTimeout: 30 * time.Minute,
			RetentionDays:  90,
		},
		Hooks: HooksConfig{
			Port: 7437,
			Mode: "observe",
		},
		Recap: RecapConfig{
			NoiseFilter:     "moderate",
			ShellHistory:    true,
			ExcludePatterns: nil,
		},
		Commit: CommitConfig{
			Format:           "conventional",
			IncludeSessionID: true,
			MaxSubjectLen:    72,
		},
		DataDir:  defaultDataDir(),
		LogLevel: "info",
	}
}

// ConfigDir returns the sentinel config directory path.
func ConfigDir() string {
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, "sentinel")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "sentinel")
}

// ConfigPath returns the path to the TOML config file.
func ConfigPath() string {
	return filepath.Join(ConfigDir(), "config.toml")
}

// DataDir returns the sentinel data directory.
func (c Config) DatabasePath() string {
	return filepath.Join(c.DataDir, "sessions.db")
}

// PIDPath returns the path to the daemon PID file.
func (c Config) PIDPath() string {
	return filepath.Join(ConfigDir(), "sentinel.pid")
}

// defaultDataDir returns the default data directory using XDG conventions.
func defaultDataDir() string {
	if xdg := os.Getenv("XDG_DATA_HOME"); xdg != "" {
		return filepath.Join(xdg, "sentinel")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "share", "sentinel")
}
