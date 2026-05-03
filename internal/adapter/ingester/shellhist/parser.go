package shellhist

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/vardotech/sentinel/internal/domain"
	"github.com/vardotech/sentinel/internal/port"
)

// Parser reads shell history files and extracts commands within a time window.
type Parser struct{}

// New creates a new shell history Parser.
func New() *Parser {
	return &Parser{}
}

// HistoryEntry represents a single shell history line with optional metadata.
type HistoryEntry struct {
	Command   string
	Timestamp time.Time
	Duration  int // seconds, -1 if unknown
}

// ParseWindow reads shell history and returns entries within [start, end].
// It reads zsh and bash history from standard locations.
func (p *Parser) ParseWindow(ctx context.Context, start, end time.Time) ([]HistoryEntry, error) {
	var entries []HistoryEntry

	// Try zsh history first (has timestamps).
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("getting home dir: %w", err)
	}

	zshPath := filepath.Join(home, ".zsh_history")
	if zshEntries, err := p.parseZshHistory(zshPath, start, end); err == nil {
		entries = append(entries, zshEntries...)
	}

	// If no zsh entries, try bash.
	if len(entries) == 0 {
		bashPath := filepath.Join(home, ".bash_history")
		if bashEntries, err := p.parseBashHistory(bashPath, start, end); err == nil {
			entries = append(entries, bashEntries...)
		}
	}

	return entries, nil
}

// ParseFrom reads a specific history file.
func (p *Parser) ParseFrom(path string, start, end time.Time) ([]HistoryEntry, error) {
	if strings.Contains(path, "zsh") {
		return p.parseZshHistory(path, start, end)
	}
	return p.parseBashHistory(path, start, end)
}

// Ingest satisfies the Ingester interface, converting history entries to ActionRequests.
func (p *Parser) Ingest(ctx context.Context, raw domain.RawInput) ([]domain.ActionRequest, error) {
	var input domain.ShellHistoryInput
	switch v := raw.(type) {
	case *domain.ShellHistoryInput:
		input = *v
	case domain.ShellHistoryInput:
		input = v
	default:
		return nil, fmt.Errorf("shellhist: %w", port.ErrInputNotSupported)
	}

	start := time.Unix(input.SessionStart, 0)
	end := time.Now()
	if input.SessionEnd != 0 {
		end = time.Unix(input.SessionEnd, 0)
	}

	entries, err := p.parseForShell(ctx, start, end, input.Shell)
	if err != nil {
		return nil, err
	}

	var actions []domain.ActionRequest
	for _, entry := range entries {
		action := domain.ActionRequest{
			ID:         domain.NewID(),
			Timestamp:  entry.Timestamp,
			ActionType: classifyCommand(entry.Command),
			Category:   domain.CategoryMutation,
			Target:     entry.Command,
			Source:     domain.SourceShellHist,
		}
		actions = append(actions, action)
	}

	return actions, nil
}

// parseForShell tries the history file for the user's shell first, falling
// back to the other known shell when no entries are found.
func (p *Parser) parseForShell(ctx context.Context, start, end time.Time, shell string) ([]HistoryEntry, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("getting home dir: %w", err)
	}

	lowerShell := strings.ToLower(filepath.Base(shell))
	zshPath := filepath.Join(home, ".zsh_history")
	bashPath := filepath.Join(home, ".bash_history")

	if strings.Contains(lowerShell, "bash") {
		if entries, err := p.parseBashHistory(bashPath, start, end); err == nil && len(entries) > 0 {
			return entries, nil
		}
		entries, _ := p.parseZshHistory(zshPath, start, end)
		return entries, nil
	}

	// Default: zsh first (extended format has timestamps; more useful).
	if entries, err := p.parseZshHistory(zshPath, start, end); err == nil && len(entries) > 0 {
		return entries, nil
	}
	entries, _ := p.parseBashHistory(bashPath, start, end)
	return entries, nil
}

// parseZshHistory reads zsh extended history format.
// Format: `: <timestamp>:<duration>;<command>`
func (p *Parser) parseZshHistory(path string, start, end time.Time) ([]HistoryEntry, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	var entries []HistoryEntry
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 1024*1024), 1024*1024)

	var pendingTimestamp time.Time
	var pendingDuration int

	for scanner.Scan() {
		line := scanner.Text()

		// Try to parse as zsh extended format: `: <epoch>:<duration>;<command>`
		if strings.HasPrefix(line, ": ") {
			ts, dur, cmd, ok := parseZshLine(line)
			if ok {
				if ts.Before(start) || ts.After(end) {
					continue
				}
				entries = append(entries, HistoryEntry{
					Command:   cmd,
					Timestamp: ts,
					Duration:  dur,
				})
				pendingTimestamp = time.Time{}
				continue
			}
			// Might be a timestamp-only line followed by command on next line.
			if ts, dur, ok := parseZshTimestampLine(line); ok {
				pendingTimestamp = ts
				pendingDuration = dur
				continue
			}
		}

		// If we have a pending timestamp, this line is the command.
		if !pendingTimestamp.IsZero() {
			if pendingTimestamp.After(start) && pendingTimestamp.Before(end) {
				entries = append(entries, HistoryEntry{
					Command:   line,
					Timestamp: pendingTimestamp,
					Duration:  pendingDuration,
				})
			}
			pendingTimestamp = time.Time{}
			continue
		}
	}

	return entries, scanner.Err()
}

// parseZshLine parses `: <epoch>:<duration>;<command>`.
func parseZshLine(line string) (time.Time, int, string, bool) {
	// Skip ": "
	rest := line[2:]

	colonIdx := strings.Index(rest, ":")
	if colonIdx < 0 {
		return time.Time{}, 0, "", false
	}

	epoch, err := strconv.ParseInt(rest[:colonIdx], 10, 64)
	if err != nil {
		return time.Time{}, 0, "", false
	}

	afterColon := rest[colonIdx+1:]
	semicolonIdx := strings.Index(afterColon, ";")
	if semicolonIdx < 0 {
		return time.Time{}, 0, "", false
	}

	dur, _ := strconv.Atoi(strings.TrimSpace(afterColon[:semicolonIdx]))
	cmd := afterColon[semicolonIdx+1:]

	if cmd == "" {
		return time.Time{}, 0, "", false
	}

	return time.Unix(epoch, 0), dur, cmd, true
}

// parseZshTimestampLine parses `: <epoch>:<duration>` without a command.
func parseZshTimestampLine(line string) (time.Time, int, bool) {
	rest := line[2:]
	colonIdx := strings.Index(rest, ":")
	if colonIdx < 0 {
		return time.Time{}, 0, false
	}

	epoch, err := strconv.ParseInt(rest[:colonIdx], 10, 64)
	if err != nil {
		return time.Time{}, 0, false
	}

	afterColon := rest[colonIdx+1:]
	dur, _ := strconv.Atoi(strings.TrimSpace(afterColon))

	return time.Unix(epoch, 0), dur, true
}

// parseBashHistory reads bash simple history (no timestamps).
// Since bash history doesn't have timestamps, we can only include entries
// if HISTTIMEFORMAT is set. Without timestamps, we return all as "unknown time".
func (p *Parser) parseBashHistory(path string, start, end time.Time) ([]HistoryEntry, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	var entries []HistoryEntry
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 256*1024), 256*1024)

	var pendingTimestamp time.Time

	for scanner.Scan() {
		line := scanner.Text()

		// Check for timestamp line (#<epoch>)
		if strings.HasPrefix(line, "#") && len(line) > 1 {
			if epoch, err := strconv.ParseInt(line[1:], 10, 64); err == nil {
				ts := time.Unix(epoch, 0)
				pendingTimestamp = ts
				continue
			}
		}

		if line == "" {
			continue
		}

		ts := pendingTimestamp
		pendingTimestamp = time.Time{}

		if ts.IsZero() {
			continue // Skip entries without timestamps (can't filter by time)
		}

		if ts.Before(start) || ts.After(end) {
			continue
		}

		entries = append(entries, HistoryEntry{
			Command:   line,
			Timestamp: ts,
			Duration:  -1,
		})
	}

	return entries, scanner.Err()
}

// classifyCommand determines the ActionType from a shell command string.
func classifyCommand(cmd string) domain.ActionType {
	lower := strings.ToLower(strings.TrimSpace(cmd))

	// Package installs.
	installPrefixes := []string{
		"npm install", "npm i ", "npm add",
		"yarn add", "yarn global add",
		"pnpm add", "pnpm install",
		"pip install", "pip3 install",
		"go get", "go install",
		"brew install", "apt install", "apt-get install",
		"cargo install",
	}
	for _, p := range installPrefixes {
		if strings.HasPrefix(lower, p) {
			return domain.ActionInstallPkg
		}
	}

	// Test/build commands.
	testBuildPrefixes := []string{
		"go test", "npm test", "npm run test", "yarn test",
		"pytest", "jest", "make test",
		"go build", "npm run build", "yarn build", "make build",
	}
	for _, p := range testBuildPrefixes {
		if strings.HasPrefix(lower, p) {
			return domain.ActionRunScript
		}
	}

	return domain.ActionRunCommand
}
