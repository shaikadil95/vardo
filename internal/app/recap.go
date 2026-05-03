package app

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/vardotech/sentinel/internal/domain"
	"github.com/vardotech/sentinel/internal/port"
)

// RecapService orchestrates all ingesters, merges results, deduplicates,
// and produces a unified timeline of actions for a session.
type RecapService struct {
	store      port.SessionStore
	ingesters  []port.Ingester
	normalizer port.Normalizer
	filter     *NoiseFilter
}

// NewRecapService creates a RecapService.
func NewRecapService(store port.SessionStore, normalizer port.Normalizer, ingesters []port.Ingester, filter *NoiseFilter) *RecapService {
	return &RecapService{
		store:      store,
		ingesters:  ingesters,
		normalizer: normalizer,
		filter:     filter,
	}
}

// RecapResult holds the output of a recap operation.
type RecapResult struct {
	Session      domain.Session
	Branch       string // set when the recap spans a branch (RecapBranch)
	SessionCount int    // number of sessions aggregated; 1 for single-session recap
	Actions      []domain.ActionRequest
	Summary      RecapSummary
	Duration     time.Duration
	IngestErrors []IngestError
}

// RecapSummary provides high-level stats.
type RecapSummary struct {
	TotalActions  int
	Mutations     int
	Observations  int
	PackagesAdded []PackageInfo
	GhostInstalls []PackageInfo
	FilesModified []FileChange
	FilesCreated  []FileChange
	FilesDeleted  []FileChange
	CommandsRun   []CommandInfo
}

// PackageInfo describes an installed package.
type PackageInfo struct {
	Name    string
	Version string
	Source  domain.Source
}

// FileChange describes a modified file.
type FileChange struct {
	Path     string
	LinesAdd int
	LinesDel int
	Action   domain.ActionType
}

// CommandInfo describes a shell command.
type CommandInfo struct {
	Command  string
	Duration int
	Type     domain.ActionType
}

// IngestError records a non-fatal ingest failure.
type IngestError struct {
	Ingester string
	Err      error
}

// Recap generates a full session recap by running all ingesters and merging results.
func (r *RecapService) Recap(ctx context.Context, sessionID string) (*RecapResult, error) {
	session, err := r.store.GetSession(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("getting session: %w", err)
	}

	// Load actions already stored (from hooks/daemon).
	storedActions, err := r.store.GetActions(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("getting stored actions: %w", err)
	}

	// Collect actions from all ingesters.
	var allActions []domain.ActionRequest
	allActions = append(allActions, storedActions...)

	var ingestErrors []IngestError

	// Build available inputs from session context.
	inputs := r.buildInputs(session)

	// Offer each input to every ingester. Each ingester accepts the input
	// type it handles (via type assertion) and rejects others with an error.
	// This eliminates positional coupling between ingesters and inputs.
	for i, ingester := range r.ingesters {
		for _, input := range inputs {
			actions, err := ingester.Ingest(ctx, input)
			if err != nil {
				// Type mismatch errors are expected and silently skipped.
				// Only track errors where the input type matched but processing failed.
				if !isTypeMismatch(err) {
					ingestErrors = append(ingestErrors, IngestError{
						Ingester: fmt.Sprintf("ingester-%d", i),
						Err:      err,
					})
				}
				continue
			}
			for j := range actions {
				actions[j].SessionID = sessionID
			}
			allActions = append(allActions, actions...)
		}
	}

	// Normalize all actions.
	for i := range allActions {
		if r.normalizer != nil {
			_ = r.normalizer.Normalize(ctx, &allActions[i])
		}
	}

	// Deduplicate.
	allActions = r.deduplicate(allActions)

	// Sort by timestamp.
	sort.Slice(allActions, func(i, j int) bool {
		return allActions[i].Timestamp.Before(allActions[j].Timestamp)
	})

	// Apply noise filter.
	if r.filter != nil {
		allActions = r.filter.Filter(allActions)
	}

	// Build summary.
	summary := r.buildSummary(allActions)

	duration := session.Duration()

	return &RecapResult{
		Session:      session,
		SessionCount: 1,
		Actions:      allActions,
		Summary:      summary,
		Duration:     duration,
		IngestErrors: ingestErrors,
	}, nil
}

// RecapBranch aggregates all sessions on a branch into a single recap.
// It uses the earliest checkpoint across all sessions as the git diff baseline,
// giving the full picture of what changed since the branch was cut.
func (r *RecapService) RecapBranch(ctx context.Context, branch string) (*RecapResult, error) {
	sessions, err := r.store.ListSessions(ctx, domain.SessionFilter{Branch: branch})
	if err != nil {
		return nil, fmt.Errorf("listing sessions for branch %q: %w", branch, err)
	}
	if len(sessions) == 0 {
		return nil, fmt.Errorf("no sessions found for branch %q", branch)
	}

	// Sort ascending so earliest session is first.
	sort.Slice(sessions, func(i, j int) bool {
		return sessions[i].StartedAt.Before(sessions[j].StartedAt)
	})

	earliest := sessions[0]
	latest := sessions[len(sessions)-1]

	// Aggregate stored (hook-captured) actions across all sessions.
	var allActions []domain.ActionRequest
	var ingestErrors []IngestError
	for _, s := range sessions {
		stored, err := r.store.GetActions(ctx, s.ID)
		if err != nil {
			ingestErrors = append(ingestErrors, IngestError{
				Ingester: "store",
				Err:      fmt.Errorf("session %s: %w", s.ID, err),
			})
			continue
		}
		allActions = append(allActions, stored...)
	}

	// Build inputs using the full branch window.
	// Git diff: from earliest checkpoint (branch cut) to HEAD.
	// Shell history: from earliest session start to now.
	inputs := r.buildBranchInputs(earliest)

	for i, ingester := range r.ingesters {
		for _, input := range inputs {
			actions, err := ingester.Ingest(ctx, input)
			if err != nil {
				if !isTypeMismatch(err) {
					ingestErrors = append(ingestErrors, IngestError{
						Ingester: fmt.Sprintf("ingester-%d", i),
						Err:      err,
					})
				}
				continue
			}
			// Tag all ingested actions with the earliest session ID for dedup.
			for j := range actions {
				actions[j].SessionID = earliest.ID
			}
			allActions = append(allActions, actions...)
		}
	}

	// Normalize, deduplicate, sort, filter.
	for i := range allActions {
		if r.normalizer != nil {
			_ = r.normalizer.Normalize(ctx, &allActions[i])
		}
	}
	allActions = r.deduplicate(allActions)
	sort.Slice(allActions, func(i, j int) bool {
		return allActions[i].Timestamp.Before(allActions[j].Timestamp)
	})
	if r.filter != nil {
		allActions = r.filter.Filter(allActions)
	}

	// Total duration: from earliest start to latest end (or now).
	endTime := time.Now()
	if latest.EndedAt != nil {
		endTime = *latest.EndedAt
	}
	totalDuration := endTime.Sub(earliest.StartedAt)

	return &RecapResult{
		Session:      latest, // most recent session as representative
		Branch:       branch,
		SessionCount: len(sessions),
		Actions:      allActions,
		Summary:      r.buildSummary(allActions),
		Duration:     totalDuration,
		IngestErrors: ingestErrors,
	}, nil
}

// buildBranchInputs builds raw inputs scoped to the full branch window.
func (r *RecapService) buildBranchInputs(earliest domain.Session) []domain.RawInput {
	var inputs []domain.RawInput

	if earliest.Project != "" {
		diffText, statText, err := GetGitDiff(earliest.Project, earliest.Checkpoint)
		if err == nil && (diffText != "" || statText != "") {
			inputs = append(inputs, domain.GitDiffInput{
				DiffText: diffText,
				StatText: statText,
				FromRef:  earliest.Checkpoint,
			})
		}
		if input := r.discoverLockfile(earliest.Project); input != nil {
			inputs = append(inputs, *input)
		}
	}

	inputs = append(inputs, &domain.ShellHistoryInput{
		SessionStart: earliest.StartedAt.Unix(),
		SessionEnd:   0, // 0 = now
		Shell:        "zsh",
	})

	return inputs
}

// buildInputs creates RawInput values by probing what data is available.
// Returns all discovered inputs; the calling loop offers each to every ingester.
func (r *RecapService) buildInputs(session domain.Session) []domain.RawInput {
	var inputs []domain.RawInput

	// Git diff input.
	if session.Project != "" {
		diffText, statText, err := GetGitDiff(session.Project, session.Checkpoint)
		if err == nil && (diffText != "" || statText != "") {
			inputs = append(inputs, domain.GitDiffInput{
				DiffText: diffText,
				StatText: statText,
				FromRef:  session.Checkpoint,
			})
		}
	}

	// Lockfile input — scan project for known lockfiles.
	if session.Project != "" {
		if input := r.discoverLockfile(session.Project); input != nil {
			inputs = append(inputs, *input)
		}
	}

	// Shell history input.
	inputs = append(inputs, &domain.ShellHistoryInput{
		SessionStart: session.StartedAt.Unix(),
		SessionEnd:   0, // 0 means "now"
		Shell:        "zsh",
	})

	return inputs
}

// discoverLockfile scans the project root for lockfiles and returns a LockfileInput.
func (r *RecapService) discoverLockfile(projectRoot string) *domain.LockfileInput {
	lockfiles := []struct {
		path   string
		format string
	}{
		{"package-lock.json", "npm"},
		{"yarn.lock", "yarn"},
	}

	for _, lf := range lockfiles {
		fullPath := filepath.Join(projectRoot, lf.path)
		data, err := os.ReadFile(fullPath)
		if err != nil {
			continue
		}
		return &domain.LockfileInput{
			Format:       lf.format,
			AfterContent: data,
			FilePath:     fullPath,
		}
	}
	return nil
}

// isTypeMismatch returns true if the error indicates an ingester received
// an input type it doesn't handle (expected behavior, not a real failure).
func isTypeMismatch(err error) bool {
	msg := err.Error()
	return strings.Contains(msg, "expected") && strings.Contains(msg, "got")
}

// RecapFromInputs performs a recap with explicit raw inputs for each ingester.
func (r *RecapService) RecapFromInputs(ctx context.Context, sessionID string, inputs []domain.RawInput) (*RecapResult, error) {
	session, err := r.store.GetSession(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("getting session: %w", err)
	}

	storedActions, err := r.store.GetActions(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("getting stored actions: %w", err)
	}

	var allActions []domain.ActionRequest
	allActions = append(allActions, storedActions...)

	var ingestErrors []IngestError

	for i, ingester := range r.ingesters {
		if i >= len(inputs) || inputs[i] == nil {
			continue
		}
		actions, err := ingester.Ingest(ctx, inputs[i])
		if err != nil {
			ingestErrors = append(ingestErrors, IngestError{
				Ingester: fmt.Sprintf("ingester-%d", i),
				Err:      err,
			})
			continue
		}
		for j := range actions {
			actions[j].SessionID = sessionID
		}
		allActions = append(allActions, actions...)
	}

	// Normalize.
	for i := range allActions {
		if r.normalizer != nil {
			_ = r.normalizer.Normalize(ctx, &allActions[i])
		}
	}

	// Deduplicate and sort.
	allActions = r.deduplicate(allActions)
	sort.Slice(allActions, func(i, j int) bool {
		return allActions[i].Timestamp.Before(allActions[j].Timestamp)
	})

	// Noise filter.
	if r.filter != nil {
		allActions = r.filter.Filter(allActions)
	}

	summary := r.buildSummary(allActions)

	return &RecapResult{
		Session:      session,
		Actions:      allActions,
		Summary:      summary,
		Duration:     session.Duration(),
		IngestErrors: ingestErrors,
	}, nil
}

// deduplicate removes duplicate actions based on target + timestamp proximity.
// If two actions have the same target and are within 5 seconds of each other,
// keep the one from the more authoritative source (hook > git_diff > shell_history).
func (r *RecapService) deduplicate(actions []domain.ActionRequest) []domain.ActionRequest {
	if len(actions) <= 1 {
		return actions
	}

	// Sort by target + timestamp for grouping.
	sort.Slice(actions, func(i, j int) bool {
		if actions[i].Target != actions[j].Target {
			return actions[i].Target < actions[j].Target
		}
		return actions[i].Timestamp.Before(actions[j].Timestamp)
	})

	var result []domain.ActionRequest
	result = append(result, actions[0])

	for i := 1; i < len(actions); i++ {
		prev := result[len(result)-1]
		curr := actions[i]

		// Same target and within 5 seconds = duplicate.
		if curr.Target == prev.Target &&
			curr.Timestamp.Sub(prev.Timestamp).Abs() < 5*time.Second &&
			curr.ActionType == prev.ActionType {
			// Keep higher-authority source.
			if sourcePriority(curr.Source) > sourcePriority(prev.Source) {
				result[len(result)-1] = curr
			}
			continue
		}

		result = append(result, curr)
	}

	return result
}

// sourcePriority returns the authority ranking of a source (higher = more authoritative).
func sourcePriority(s domain.Source) int {
	switch s {
	case domain.SourceHook:
		return 4
	case domain.SourceMCP:
		return 3
	case domain.SourceGitDiff:
		return 2
	case domain.SourceShellHist:
		return 1
	default:
		return 0
	}
}

// buildSummary constructs a RecapSummary from the final action list.
func (r *RecapService) buildSummary(actions []domain.ActionRequest) RecapSummary {
	var s RecapSummary
	s.TotalActions = len(actions)

	seenFiles := make(map[string]bool)

	for _, a := range actions {
		switch a.Category {
		case domain.CategoryMutation:
			s.Mutations++
		case domain.CategoryObservation:
			s.Observations++
		}

		switch a.ActionType {
		case domain.ActionInstallPkg:
			pkg := PackageInfo{
				Name:   a.Target,
				Source: a.Source,
			}
			if v, ok := a.Parameters["version"]; ok {
				pkg.Version = fmt.Sprint(v)
			}
			s.PackagesAdded = append(s.PackagesAdded, pkg)

		case domain.ActionWriteFile, domain.ActionEditFile:
			if !seenFiles[a.Target] {
				fc := FileChange{
					Path:   a.Target,
					Action: a.ActionType,
				}
				if add, ok := a.Parameters["additions"]; ok {
					if n, ok := add.(int); ok {
						fc.LinesAdd = n
					}
				}
				if del, ok := a.Parameters["deletions"]; ok {
					if n, ok := del.(int); ok {
						fc.LinesDel = n
					}
				}
				if a.ActionType == domain.ActionWriteFile {
					s.FilesCreated = append(s.FilesCreated, fc)
				} else {
					s.FilesModified = append(s.FilesModified, fc)
				}
				seenFiles[a.Target] = true
			}

		case domain.ActionDeleteFile:
			s.FilesDeleted = append(s.FilesDeleted, FileChange{
				Path:   a.Target,
				Action: a.ActionType,
			})

		case domain.ActionRunCommand, domain.ActionRunScript:
			ci := CommandInfo{
				Command: a.Target,
				Type:    a.ActionType,
			}
			if a.Result != nil {
				ci.Duration = int(a.Result.DurationMs / 1000)
			}
			s.CommandsRun = append(s.CommandsRun, ci)
		}
	}

	return s
}

// GetGitDiff executes git diff and returns the raw text.
func GetGitDiff(projectRoot, fromRef string) (diffText, statText string, err error) {
	args := []string{"diff", "--unified=5"}
	if fromRef != "" {
		args = append(args, fromRef)
	}

	cmd := exec.Command("git", args...)
	cmd.Dir = projectRoot
	out, err := cmd.Output()
	if err != nil {
		return "", "", fmt.Errorf("git diff: %w", err)
	}
	diffText = string(out)

	// Get stat
	statArgs := []string{"diff", "--stat"}
	if fromRef != "" {
		statArgs = append(statArgs, fromRef)
	}
	cmd = exec.Command("git", statArgs...)
	cmd.Dir = projectRoot
	out, err = cmd.Output()
	if err != nil {
		return diffText, "", nil // stat is optional
	}
	statText = strings.TrimSpace(string(out))

	return diffText, statText, nil
}
