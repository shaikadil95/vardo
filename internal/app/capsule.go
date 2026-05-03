package app

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/vardotech/sentinel/internal/domain"
	"github.com/vardotech/sentinel/internal/port"
)

const (
	findCapsuleLimit    = 100
	maxContextChars     = 9800 // under the 10000 char additionalContext cap
	activationThreshold = 0.55 // minimum similarity score to activate a capsule
)

// CapsuleService manages creation, retrieval, and activation of context capsules.
type CapsuleService struct {
	sessionStore port.SessionStore
	capsuleStore port.CapsuleStore
	evaluator    port.SimilarityEvaluator
}

// NewCapsuleService creates a CapsuleService with the given dependencies.
func NewCapsuleService(
	sessionStore port.SessionStore,
	capsuleStore port.CapsuleStore,
	evaluator port.SimilarityEvaluator,
) *CapsuleService {
	return &CapsuleService{
		sessionStore: sessionStore,
		capsuleStore: capsuleStore,
		evaluator:    evaluator,
	}
}

// CreateFromSession builds and persists a Capsule from a completed session.
// transcriptPath is from domain.HookEvent.TranscriptPath (stored but not read in Phase 1).
// Returns the created capsule; errors are non-fatal for the caller.
func (s *CapsuleService) CreateFromSession(ctx context.Context, sessionID, transcriptPath string) (domain.Capsule, error) {
	session, err := s.sessionStore.GetSession(ctx, sessionID)
	if err != nil {
		return domain.Capsule{}, fmt.Errorf("get session: %w", err)
	}

	actions, err := s.sessionStore.GetActions(ctx, sessionID)
	if err != nil {
		return domain.Capsule{}, fmt.Errorf("get actions: %w", err)
	}

	// Extract unique mutation-target files (not reads — reads add noise).
	fileSet := make(map[string]struct{})
	for _, a := range actions {
		switch a.ActionType {
		case domain.ActionWriteFile, domain.ActionEditFile, domain.ActionDeleteFile, domain.ActionMoveFile:
			if a.Target != "" {
				fileSet[a.Target] = struct{}{}
			}
		}
	}
	files := make([]string, 0, len(fileSet))
	for f := range fileSet {
		files = append(files, f)
	}

	endedAt := time.Now().UTC()
	if session.EndedAt != nil {
		endedAt = *session.EndedAt
	}

	capsule := domain.Capsule{
		ID:        domain.NewID(),
		SessionID: sessionID,
		CreatedAt: time.Now().UTC(),
		Artifact: domain.CapsuleArtifact{
			TranscriptPath: transcriptPath,
			ActionSummary:  buildActionSummary(session, actions),
		},
		SCI: domain.SurroundingContextInfo{
			Branch:     session.Branch,
			Project:    session.Project,
			Files:      files,
			Agent:      session.Agent,
			Checkpoint: session.Checkpoint,
			StartedAt:  session.StartedAt,
			EndedAt:    endedAt,
		},
	}

	if err := s.capsuleStore.SaveCapsule(ctx, capsule); err != nil {
		return domain.Capsule{}, fmt.Errorf("save capsule: %w", err)
	}
	return capsule, nil
}

// FindApplicable returns capsules whose SCI is similar enough to the current context.
// Returns an empty slice (not an error) when no capsules qualify.
func (s *CapsuleService) FindApplicable(ctx context.Context, current domain.SurroundingContextInfo) ([]domain.Capsule, error) {
	candidates, err := s.capsuleStore.FindCapsules(ctx, domain.CapsuleFilter{
		Project: current.Project,
		Limit:   findCapsuleLimit,
	})
	if err != nil {
		return nil, fmt.Errorf("find capsules: %w", err)
	}

	type scored struct {
		capsule domain.Capsule
		score   float64
	}
	var matches []scored
	for _, c := range candidates {
		score := s.evaluator.Score(current, c.SCI)
		if score >= activationThreshold {
			matches = append(matches, scored{c, score})
		}
	}

	sort.Slice(matches, func(i, j int) bool {
		return matches[i].score > matches[j].score
	})

	result := make([]domain.Capsule, len(matches))
	for i, m := range matches {
		result[i] = m.capsule
	}
	return result, nil
}

// BuildHookContext formats applicable capsules as a Claude Code SessionStart hook JSON string.
// If no capsules are applicable it returns the branch-only fallback.
// The output is always valid JSON ready to print to stdout.
func (s *CapsuleService) BuildHookContext(capsules []domain.Capsule, branch string) string {
	var contextStr string
	if len(capsules) == 0 {
		if branch != "" {
			contextStr = "Sentinel recording active | branch: " + branch
		} else {
			contextStr = "Sentinel recording active"
		}
	} else {
		parts := make([]string, 0, 4)
		if branch != "" {
			parts = append(parts, "Sentinel recording active | branch: "+branch)
		} else {
			parts = append(parts, "Sentinel recording active")
		}
		// Inject up to 3 best-scored capsules.
		for i, c := range capsules {
			if i >= 3 {
				break
			}
			if i == 0 {
				parts = append(parts, "Prior session context: "+c.Artifact.ActionSummary)
			} else {
				parts = append(parts, "Also: "+c.Artifact.ActionSummary)
			}
		}
		contextStr = strings.Join(parts, " | ")
	}

	if len(contextStr) > maxContextChars {
		contextStr = contextStr[:maxContextChars]
	}

	output := map[string]any{
		"hookSpecificOutput": map[string]any{
			"hookEventName":     "SessionStart",
			"additionalContext": contextStr,
		},
	}
	data, _ := json.Marshal(output)
	return string(data)
}

// List returns capsules matching the given filter.
func (s *CapsuleService) List(ctx context.Context, filter domain.CapsuleFilter) ([]domain.Capsule, error) {
	return s.capsuleStore.FindCapsules(ctx, filter)
}

// Get returns a single capsule by ID.
func (s *CapsuleService) Get(ctx context.Context, id string) (domain.Capsule, error) {
	return s.capsuleStore.GetCapsule(ctx, id)
}

// Delete removes a capsule by ID.
func (s *CapsuleService) Delete(ctx context.Context, id string) error {
	return s.capsuleStore.DeleteCapsule(ctx, id)
}

// buildActionSummary produces a brief plain-text description of a session's activity.
func buildActionSummary(session domain.Session, actions []domain.ActionRequest) string {
	if len(actions) == 0 {
		return fmt.Sprintf("Session with %s on branch %q — no actions recorded.", session.Agent, session.Branch)
	}

	var mutations int
	fileSet := make(map[string]struct{})
	var cmds int
	for _, a := range actions {
		if a.Category == domain.CategoryMutation {
			mutations++
		}
		switch a.ActionType {
		case domain.ActionWriteFile, domain.ActionEditFile, domain.ActionDeleteFile:
			fileSet[a.Target] = struct{}{}
		case domain.ActionRunCommand, domain.ActionRunScript:
			cmds++
		}
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "Session (%s) on branch %q: %d actions (%d mutations)",
		session.Agent, session.Branch, len(actions), mutations)
	if len(fileSet) > 0 {
		fmt.Fprintf(&sb, ", %d file(s) changed", len(fileSet))
	}
	if cmds > 0 {
		fmt.Fprintf(&sb, ", %d command(s) run", cmds)
	}
	if session.EndedAt != nil {
		fmt.Fprintf(&sb, ". Ended %s.", session.EndedAt.Format("2006-01-02 15:04"))
	}
	return sb.String()
}
