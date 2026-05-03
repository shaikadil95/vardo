// Package gitdiff implements the Ingester interface for parsing git diff text output.
package gitdiff

import (
	"bufio"
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/vardotech/sentinel/internal/domain"
	"github.com/vardotech/sentinel/internal/port"
)

// FileStatus represents the modification type of a file in a diff.
type FileStatus string

const (
	StatusModified FileStatus = "modified"
	StatusAdded    FileStatus = "added"
	StatusDeleted  FileStatus = "deleted"
	StatusRenamed  FileStatus = "renamed"
)

// FileChange represents a single file's changes parsed from git diff.
type FileChange struct {
	Path      string
	OldPath   string // Only set for renames
	Status    FileStatus
	Additions int
	Deletions int
	IsBinary  bool
}

// Analyzer implements port.Ingester for git diff text.
type Analyzer struct{}

// New creates a new git diff Analyzer.
func New() *Analyzer {
	return &Analyzer{}
}

// Ingest parses git diff text and returns ActionRequests for each file change.
func (a *Analyzer) Ingest(_ context.Context, raw domain.RawInput) ([]domain.ActionRequest, error) {
	input, ok := raw.(domain.GitDiffInput)
	if !ok {
		return nil, fmt.Errorf("gitdiff: %w", port.ErrInputNotSupported)
	}

	changes, err := parseDiff(input.DiffText)
	if err != nil {
		return nil, fmt.Errorf("gitdiff: parse diff: %w", err)
	}

	// Also parse stat output for any files that the unified diff might miss
	if input.StatText != "" {
		statChanges := parseStat(input.StatText)
		changes = mergeStatIntoChanges(changes, statChanges)
	}

	now := time.Now().UTC()
	var actions []domain.ActionRequest
	for _, ch := range changes {
		action := domain.ActionRequest{
			ID:         domain.NewID(),
			Timestamp:  now,
			ActionType: actionTypeForStatus(ch.Status),
			Category:   domain.CategoryForType(actionTypeForStatus(ch.Status)),
			Target:     ch.Path,
			Source:     domain.SourceGitDiff,
			Parameters: map[string]any{
				"additions": ch.Additions,
				"deletions": ch.Deletions,
				"status":    string(ch.Status),
			},
		}
		if ch.OldPath != "" {
			action.Parameters["old_path"] = ch.OldPath
		}
		if ch.IsBinary {
			action.Parameters["binary"] = true
		}
		actions = append(actions, action)
	}

	return actions, nil
}

var (
	diffFileHeader = regexp.MustCompile(`^diff --git a/(.+) b/(.+)$`)
	hunkHeader     = regexp.MustCompile(`^@@ -\d+(?:,\d+)? \+\d+(?:,\d+)? @@`)
	statLine       = regexp.MustCompile(`^\s*(.+?)\s*\|\s*(\d+)\s*([+-]+)?\s*$`)
	renameLine     = regexp.MustCompile(`^rename (from|to) (.+)$`)
	newFileLine    = regexp.MustCompile(`^new file mode`)
	deletedLine    = regexp.MustCompile(`^deleted file mode`)
	binaryLine     = regexp.MustCompile(`^Binary files .* differ$`)
)

// parseDiff parses unified diff text into FileChanges.
func parseDiff(text string) ([]FileChange, error) {
	if text == "" {
		return nil, nil
	}

	var changes []FileChange
	var current *FileChange

	scanner := bufio.NewScanner(strings.NewReader(text))
	for scanner.Scan() {
		line := scanner.Text()

		// New file header
		if m := diffFileHeader.FindStringSubmatch(line); m != nil {
			if current != nil {
				changes = append(changes, *current)
			}
			current = &FileChange{
				Path:   m[2],
				Status: StatusModified, // default, may be overridden
			}
			continue
		}

		if current == nil {
			continue
		}

		// Detect new/deleted/renamed files
		if newFileLine.MatchString(line) {
			current.Status = StatusAdded
			continue
		}
		if deletedLine.MatchString(line) {
			current.Status = StatusDeleted
			continue
		}
		if m := renameLine.FindStringSubmatch(line); m != nil {
			current.Status = StatusRenamed
			if m[1] == "from" {
				current.OldPath = m[2]
			}
			continue
		}
		if binaryLine.MatchString(line) {
			current.IsBinary = true
			continue
		}

		// Count additions/deletions in hunk content
		if hunkHeader.MatchString(line) {
			continue
		}
		if strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "+++") {
			current.Additions++
		} else if strings.HasPrefix(line, "-") && !strings.HasPrefix(line, "---") {
			current.Deletions++
		}
	}

	if current != nil {
		changes = append(changes, *current)
	}

	return changes, scanner.Err()
}

// StatChange holds data from `git diff --stat` output.
type StatChange struct {
	Path      string
	TotalDiff int
}

// parseStat parses `git diff --stat` output.
func parseStat(text string) []StatChange {
	var changes []StatChange
	scanner := bufio.NewScanner(strings.NewReader(text))
	for scanner.Scan() {
		line := scanner.Text()
		if m := statLine.FindStringSubmatch(line); m != nil {
			count, _ := strconv.Atoi(m[2])
			changes = append(changes, StatChange{
				Path:      strings.TrimSpace(m[1]),
				TotalDiff: count,
			})
		}
	}
	return changes
}

// mergeStatIntoChanges adds stat-only files that weren't in the unified diff.
func mergeStatIntoChanges(changes []FileChange, stats []StatChange) []FileChange {
	existing := make(map[string]bool, len(changes))
	for _, ch := range changes {
		existing[ch.Path] = true
	}
	for _, st := range stats {
		if !existing[st.Path] {
			changes = append(changes, FileChange{
				Path:      st.Path,
				Status:    StatusModified,
				Additions: st.TotalDiff / 2, // rough estimate
				Deletions: st.TotalDiff / 2,
			})
		}
	}
	return changes
}

func actionTypeForStatus(status FileStatus) domain.ActionType {
	switch status {
	case StatusAdded:
		return domain.ActionWriteFile
	case StatusDeleted:
		return domain.ActionDeleteFile
	case StatusRenamed:
		return domain.ActionMoveFile
	default:
		return domain.ActionEditFile
	}
}
