package json

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/vardotech/sentinel/internal/domain"
)

// Exporter generates machine-readable JSON output from session data.
type Exporter struct{}

// New creates a new JSON Exporter.
func New() *Exporter { return &Exporter{} }

// exportPayload is the top-level JSON structure.
type exportPayload struct {
	Session  sessionPayload  `json:"session"`
	Actions  []actionPayload `json:"actions"`
	Metadata metadataPayload `json:"metadata"`
}

type sessionPayload struct {
	ID         string              `json:"id"`
	StartedAt  time.Time           `json:"started_at"`
	EndedAt    *time.Time          `json:"ended_at"`
	Agent      string              `json:"agent"`
	Checkpoint string              `json:"checkpoint"`
	Project    string              `json:"project"`
	Stats      domain.SessionStats `json:"stats"`
}

type actionPayload struct {
	ID         string            `json:"id"`
	SessionID  string            `json:"session_id"`
	Timestamp  time.Time         `json:"timestamp"`
	ActionType domain.ActionType `json:"action_type"`
	Category   domain.Category   `json:"category"`
	RiskClass  domain.RiskClass  `json:"risk_class"`
	Target     string            `json:"target"`
	Parameters map[string]any    `json:"parameters"`
	Agent      string            `json:"agent"`
	Source     domain.Source     `json:"source"`
	Decision   domain.Decision   `json:"decision"`
	Result     *domain.Result    `json:"result"`
	DenyReason string            `json:"deny_reason"`
	PolicyRef  string            `json:"policy_ref"`
}

type metadataPayload struct {
	ExportedAt      time.Time `json:"exported_at"`
	SentinelVersion string    `json:"sentinel_version"`
	Format          string    `json:"format"`
}

// Export generates JSON output for the given session and actions.
func (e *Exporter) Export(_ context.Context, session domain.Session, actions []domain.ActionRequest, format domain.ExportFormat) ([]byte, error) {
	if format != domain.FormatJSON {
		return nil, fmt.Errorf("%w: unsupported format %q, expected %q", domain.ErrInvalidInput, format, domain.FormatJSON)
	}

	actionList := make([]actionPayload, 0, len(actions))
	for _, a := range actions {
		actionList = append(actionList, actionPayload{
			ID:         a.ID,
			SessionID:  a.SessionID,
			Timestamp:  a.Timestamp,
			ActionType: a.ActionType,
			Category:   a.Category,
			RiskClass:  a.RiskClass,
			Target:     a.Target,
			Parameters: a.Parameters,
			Agent:      a.Agent,
			Source:     a.Source,
			Decision:   a.Decision,
			Result:     a.Result,
			DenyReason: a.DenyReason,
			PolicyRef:  a.PolicyRef,
		})
	}

	payload := exportPayload{
		Session: sessionPayload{
			ID:         session.ID,
			StartedAt:  session.StartedAt,
			EndedAt:    session.EndedAt,
			Agent:      session.Agent,
			Checkpoint: session.Checkpoint,
			Project:    session.Project,
			Stats:      session.Stats,
		},
		Actions: actionList,
		Metadata: metadataPayload{
			ExportedAt:      time.Now().UTC(),
			SentinelVersion: "dev",
			Format:          string(domain.FormatJSON),
		},
	}

	return json.MarshalIndent(payload, "", "  ")
}
