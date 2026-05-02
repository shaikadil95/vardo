package port

import (
	"context"

	"github.com/vardotech/sentinel/internal/domain"
)

// Exporter generates output in a specified format from a session's data.
type Exporter interface {
	// Export generates formatted output for the given session.
	Export(ctx context.Context, session domain.Session, actions []domain.ActionRequest, format domain.ExportFormat) ([]byte, error)
}
