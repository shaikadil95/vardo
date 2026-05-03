package app

import (
	"context"
	"errors"
	"fmt"

	"github.com/vardotech/sentinel/internal/domain"
	"github.com/vardotech/sentinel/internal/port"
)

// ExportService dispatches export requests to the appropriate format-specific exporter.
type ExportService struct {
	store     port.ReadableSessionStore
	exporters []port.Exporter
	filter    *NoiseFilter
}

// NewExportService creates an ExportService.
func NewExportService(store port.ReadableSessionStore, exporters []port.Exporter, filter *NoiseFilter) *ExportService {
	return &ExportService{store: store, exporters: exporters, filter: filter}
}

// Export generates output for a session in the given format.
// It loads the session and actions, applies noise filter, then routes to the matching exporter.
func (s *ExportService) Export(ctx context.Context, sessionID string, format domain.ExportFormat) ([]byte, error) {
	session, err := s.store.GetSession(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("getting session: %w", err)
	}

	actions, err := s.store.GetActions(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("getting actions: %w", err)
	}

	if s.filter != nil {
		actions = s.filter.Filter(actions)
	}

	return s.dispatch(ctx, session, actions, format)
}

// ExportSession is like Export but takes an already-loaded session and actions.
// Useful when the caller already has the data (e.g., from a recap).
func (s *ExportService) ExportSession(ctx context.Context, session domain.Session, actions []domain.ActionRequest, format domain.ExportFormat) ([]byte, error) {
	if s.filter != nil {
		actions = s.filter.Filter(actions)
	}

	return s.dispatch(ctx, session, actions, format)
}

// dispatch tries each exporter until one handles the format.
func (s *ExportService) dispatch(ctx context.Context, session domain.Session, actions []domain.ActionRequest, format domain.ExportFormat) ([]byte, error) {
	for _, exp := range s.exporters {
		data, err := exp.Export(ctx, session, actions, format)
		if errors.Is(err, domain.ErrInvalidInput) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("exporting %s: %w", format, err)
		}
		return data, nil
	}

	return nil, fmt.Errorf("unsupported export format: %s", format)
}
