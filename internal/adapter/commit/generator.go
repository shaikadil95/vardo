package commit

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/vardotech/sentinel/internal/domain"
)

const defaultMaxSubjectLen = 72

// Generator produces Conventional Commits messages from session actions.
type Generator struct {
	maxSubjectLen    int
	includeSessionID bool
}

// Option configures the Generator.
type Option func(*Generator)

// WithMaxSubjectLen sets the maximum subject line length.
func WithMaxSubjectLen(n int) Option {
	return func(g *Generator) {
		if n > 0 {
			g.maxSubjectLen = n
		}
	}
}

// WithSessionID controls whether the footer includes the session ID.
func WithSessionID(include bool) Option {
	return func(g *Generator) {
		g.includeSessionID = include
	}
}

// New creates a Generator with the given options.
func New(opts ...Option) *Generator {
	g := &Generator{
		maxSubjectLen:    defaultMaxSubjectLen,
		includeSessionID: true,
	}
	for _, o := range opts {
		o(g)
	}
	return g
}

// Generate produces a Conventional Commits formatted message from session data.
func (g *Generator) Generate(_ context.Context, session domain.Session, actions []domain.ActionRequest) (domain.CommitMessage, error) {
	stats := analyzeActions(actions)

	commitType := determineType(stats)
	scope := determineScope(stats)
	summary := generateSummary(commitType, stats)
	subject := formatSubject(commitType, scope, summary, g.maxSubjectLen)
	body := generateBody(stats)

	var footer string
	if g.includeSessionID && session.ID != "" {
		footer = fmt.Sprintf("[sentinel:%s]", session.ID)
	}

	return domain.CommitMessage{
		Subject: subject,
		Body:    body,
		Footer:  footer,
	}, nil
}

// actionStats holds aggregated information about a set of actions.
type actionStats struct {
	filesCreated  int
	filesModified int
	filesDeleted  int
	pkgInstalled  []string // "name@version" entries
	pkgRemoved    []string
	commands      []string       // used for type inference (hasTests) only
	dirCounts     map[string]int // directory → file count
	isDocOnly     bool
	isConfigOnly  bool
	hasTests      bool
}

// analyzeActions scans all actions and returns aggregated stats.
func analyzeActions(actions []domain.ActionRequest) actionStats {
	s := actionStats{
		dirCounts: make(map[string]int),
	}

	var docFiles, configFiles, totalFiles int

	for i := range actions {
		a := &actions[i]
		switch a.ActionType {
		case domain.ActionWriteFile:
			s.filesCreated++
			totalFiles++
			trackDir(&s, a.Target)
			if isDocFile(a.Target) {
				docFiles++
			}
			if isConfigFile(a.Target) {
				configFiles++
			}

		case domain.ActionEditFile:
			s.filesModified++
			totalFiles++
			trackDir(&s, a.Target)
			if isDocFile(a.Target) {
				docFiles++
			}
			if isConfigFile(a.Target) {
				configFiles++
			}

		case domain.ActionDeleteFile:
			s.filesDeleted++
			totalFiles++
			trackDir(&s, a.Target)

		case domain.ActionInstallPkg:
			entry := a.Target
			if v, ok := a.Parameters["version"]; ok {
				entry = fmt.Sprintf("%s@%v", a.Target, v)
			}
			s.pkgInstalled = append(s.pkgInstalled, entry)

		case domain.ActionRemovePkg:
			s.pkgRemoved = append(s.pkgRemoved, a.Target)

		case domain.ActionRunCommand, domain.ActionRunScript:
			s.commands = append(s.commands, a.Target)
			if strings.Contains(strings.ToLower(a.Target), "test") {
				s.hasTests = true
			}
		}
	}

	if totalFiles > 0 {
		s.isDocOnly = docFiles == totalFiles
		s.isConfigOnly = configFiles == totalFiles
	}

	return s
}

func trackDir(s *actionStats, target string) {
	if target == "" {
		return
	}
	dir := filepath.Dir(target)
	if dir == "." {
		dir = ""
	}
	s.dirCounts[dir]++
}

func isDocFile(path string) bool {
	lower := strings.ToLower(path)
	base := strings.ToLower(filepath.Base(path))
	if strings.HasPrefix(base, "readme") {
		return true
	}
	if strings.HasSuffix(lower, ".md") {
		return true
	}
	if strings.HasPrefix(lower, "docs/") || strings.Contains(lower, "/docs/") {
		return true
	}
	return false
}

func isConfigFile(path string) bool {
	exts := []string{".json", ".toml", ".yml", ".yaml"}
	lower := strings.ToLower(path)
	base := strings.ToLower(filepath.Base(path))
	for _, ext := range exts {
		if strings.HasSuffix(lower, ext) {
			return true
		}
	}
	return base == "makefile"
}

// determineType picks the conventional commit type from the stats.
func determineType(s actionStats) string {
	totalFiles := s.filesCreated + s.filesModified + s.filesDeleted
	totalPkgs := len(s.pkgInstalled) + len(s.pkgRemoved)

	// No actions at all.
	if totalFiles == 0 && totalPkgs == 0 && len(s.commands) == 0 {
		return "chore"
	}

	// Pure documentation changes.
	if s.isDocOnly && totalFiles > 0 {
		return "docs"
	}

	// Pure config file changes.
	if s.isConfigOnly && totalFiles > 0 {
		return "chore"
	}

	// Only test commands, no file changes.
	if totalFiles == 0 && totalPkgs == 0 && s.hasTests {
		return "test"
	}

	// Only package operations.
	if totalFiles == 0 && totalPkgs > 0 {
		return "build"
	}

	// Test commands alongside file changes.
	if s.hasTests && totalFiles > 0 {
		return "test"
	}

	// New files outnumber edits → feat.
	if s.filesCreated > s.filesModified {
		return "feat"
	}

	// Only edits — most likely a bug fix or improvement.
	if s.filesModified > 0 && s.filesCreated == 0 && s.filesDeleted == 0 {
		return "fix"
	}

	// Predominantly deletions.
	if s.filesDeleted > s.filesCreated && s.filesDeleted > s.filesModified {
		return "refactor"
	}

	// Mix of everything defaults to feat.
	return "feat"
}

// determineScope returns the most-changed directory as a single name.
func determineScope(s actionStats) string {
	if len(s.dirCounts) == 0 {
		return ""
	}

	// All files in root → omit scope.
	if len(s.dirCounts) == 1 {
		for dir := range s.dirCounts {
			if dir == "" {
				return ""
			}
		}
	}

	// Find directory with highest count.
	var topDir string
	var topCount int
	// Sort keys for deterministic output when counts are equal.
	dirs := make([]string, 0, len(s.dirCounts))
	for d := range s.dirCounts {
		dirs = append(dirs, d)
	}
	sort.Strings(dirs)

	for _, d := range dirs {
		if s.dirCounts[d] > topCount {
			topCount = s.dirCounts[d]
			topDir = d
		}
	}

	if topDir == "" {
		return ""
	}

	// Truncate to last path segment.
	return filepath.Base(topDir)
}

func generateSummary(commitType string, s actionStats) string {
	totalPkgs := len(s.pkgInstalled) + len(s.pkgRemoved)
	dirCount := len(s.dirCounts)

	switch commitType {
	case "build":
		return fmt.Sprintf("install %d packages", totalPkgs)
	case "test":
		if s.filesCreated+s.filesModified > 0 {
			return fmt.Sprintf("update %d files for testing", s.filesCreated+s.filesModified)
		}
		return fmt.Sprintf("run %d test commands", len(s.commands))
	case "docs":
		return fmt.Sprintf("update %d documentation files", s.filesCreated+s.filesModified)
	case "fix":
		if s.filesModified == 1 {
			return "fix 1 file"
		}
		return fmt.Sprintf("fix %d files", s.filesModified)
	case "refactor":
		if dirCount > 1 {
			return fmt.Sprintf("refactor %d files across %d directories", s.filesModified+s.filesDeleted, dirCount)
		}
		return fmt.Sprintf("refactor %d files", s.filesModified+s.filesDeleted)
	case "feat":
		parts := make([]string, 0, 2)
		if s.filesCreated > 0 {
			parts = append(parts, fmt.Sprintf("add %d new files", s.filesCreated))
		}
		if s.filesModified > 0 {
			parts = append(parts, fmt.Sprintf("modify %d files", s.filesModified))
		}
		if len(parts) == 0 {
			return "add new functionality"
		}
		return strings.Join(parts, ", ")
	case "chore":
		if s.filesCreated+s.filesModified+s.filesDeleted == 0 {
			return "update project maintenance"
		}
		return fmt.Sprintf("update %d config files", s.filesCreated+s.filesModified+s.filesDeleted)
	}
	return "update project"
}

func formatSubject(commitType, scope, summary string, maxLen int) string {
	var subject string
	if scope != "" {
		subject = fmt.Sprintf("%s(%s): %s", commitType, scope, summary)
	} else {
		subject = fmt.Sprintf("%s: %s", commitType, summary)
	}
	if len(subject) > maxLen {
		subject = subject[:maxLen-3] + "..."
	}
	return subject
}

func generateBody(s actionStats) string {
	var lines []string

	totalFiles := s.filesCreated + s.filesModified + s.filesDeleted
	if totalFiles > 0 {
		parts := make([]string, 0, 3)
		if s.filesCreated > 0 {
			parts = append(parts, fmt.Sprintf("%d created", s.filesCreated))
		}
		if s.filesModified > 0 {
			parts = append(parts, fmt.Sprintf("%d modified", s.filesModified))
		}
		if s.filesDeleted > 0 {
			parts = append(parts, fmt.Sprintf("%d deleted", s.filesDeleted))
		}
		lines = append(lines, fmt.Sprintf("- Files: %s", strings.Join(parts, ", ")))
	}

	if len(s.pkgInstalled) > 0 || len(s.pkgRemoved) > 0 {
		parts := make([]string, 0, len(s.pkgInstalled)+len(s.pkgRemoved))
		for _, p := range s.pkgInstalled {
			parts = append(parts, "+"+p)
		}
		for _, p := range s.pkgRemoved {
			parts = append(parts, "-"+p)
		}
		lines = append(lines, fmt.Sprintf("- Packages: %s", strings.Join(parts, ", ")))
	}

	return strings.Join(lines, "\n")
}
