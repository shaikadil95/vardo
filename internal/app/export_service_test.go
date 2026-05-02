package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/vardotech/sentinel/internal/domain"
)

// --- mock store ---

type mockExportStore struct {
	session domain.Session
	actions []domain.ActionRequest
	sessErr error
	actErr  error
}

func (m *mockExportStore) GetSession(_ context.Context, _ string) (domain.Session, error) {
	return m.session, m.sessErr
}

func (m *mockExportStore) GetActions(_ context.Context, _ string) ([]domain.ActionRequest, error) {
	return m.actions, m.actErr
}

func (m *mockExportStore) CreateSession(context.Context, domain.Session) error { return nil }
func (m *mockExportStore) EndSession(context.Context, string) error            { return nil }
func (m *mockExportStore) ListSessions(context.Context, domain.SessionFilter) ([]domain.Session, error) {
	return nil, nil
}
func (m *mockExportStore) DeleteSession(context.Context, string) error { return nil }
func (m *mockExportStore) RecordAction(context.Context, string, domain.ActionRequest) error {
	return nil
}
func (m *mockExportStore) PruneBefore(context.Context, time.Time) (int, error) { return 0, nil }
func (m *mockExportStore) SetActiveSession(context.Context, string) error      { return nil }
func (m *mockExportStore) GetActiveSession(context.Context) (string, error)    { return "", nil }
func (m *mockExportStore) ClearActiveSession(context.Context) error            { return nil }

// --- mock exporter ---

type mockExporter struct {
	format domain.ExportFormat
	output []byte
	err    error
}

func (m *mockExporter) Export(_ context.Context, _ domain.Session, _ []domain.ActionRequest, format domain.ExportFormat) ([]byte, error) {
	if format != m.format {
		return nil, domain.ErrInvalidInput
	}
	return m.output, m.err
}

// --- helpers ---

func testSession() domain.Session {
	return domain.Session{
		ID:        "sess-1",
		StartedAt: time.Now().Add(-time.Hour),
		Agent:     "test-agent",
		Project:   "/test",
	}
}

func testActions() []domain.ActionRequest {
	return []domain.ActionRequest{
		{ID: "a1", ActionType: domain.ActionWriteFile, Target: "main.go", Category: domain.CategoryMutation},
		{ID: "a2", ActionType: domain.ActionRunCommand, Target: "go test", Category: domain.CategoryMutation},
		{ID: "a3", ActionType: domain.ActionListDir, Target: "/src", Category: domain.CategoryObservation},
	}
}

func defaultExporters() []mockExporter {
	return []mockExporter{
		{format: domain.FormatMarkdown, output: []byte("# Markdown")},
		{format: domain.FormatBash, output: []byte("#!/bin/bash")},
		{format: domain.FormatJSON, output: []byte(`{"ok":true}`)},
	}
}

func toExporterSlice(mocks []mockExporter) []interface {
	Export(context.Context, domain.Session, []domain.ActionRequest, domain.ExportFormat) ([]byte, error)
} {
	return nil // unused — helper below builds port.Exporter slice
}

func buildService(store *mockExportStore, mocks []mockExporter, filter *NoiseFilter) *ExportService {
	// Build a slice typed through the interface by wrapping pointers.
	exporters := make([]interface {
		Export(context.Context, domain.Session, []domain.ActionRequest, domain.ExportFormat) ([]byte, error)
	}, len(mocks))
	_ = exporters // not used directly

	// We need port.Exporter but can't import port in a test of app.
	// mockExporter already satisfies port.Exporter via duck typing, so we
	// build the ExportService manually.
	svc := &ExportService{
		store:  store,
		filter: filter,
	}
	for i := range mocks {
		svc.exporters = append(svc.exporters, &mocks[i])
	}
	return svc
}

// --- tests ---

func TestExport_Markdown(t *testing.T) {
	store := &mockExportStore{session: testSession(), actions: testActions()}
	mocks := defaultExporters()
	svc := buildService(store, mocks, nil)

	data, err := svc.Export(context.Background(), "sess-1", domain.FormatMarkdown)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(data) != "# Markdown" {
		t.Errorf("got %q, want %q", data, "# Markdown")
	}
}

func TestExport_Bash(t *testing.T) {
	store := &mockExportStore{session: testSession(), actions: testActions()}
	mocks := defaultExporters()
	svc := buildService(store, mocks, nil)

	data, err := svc.Export(context.Background(), "sess-1", domain.FormatBash)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(data) != "#!/bin/bash" {
		t.Errorf("got %q, want %q", data, "#!/bin/bash")
	}
}

func TestExport_JSON(t *testing.T) {
	store := &mockExportStore{session: testSession(), actions: testActions()}
	mocks := defaultExporters()
	svc := buildService(store, mocks, nil)

	data, err := svc.Export(context.Background(), "sess-1", domain.FormatJSON)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(data) != `{"ok":true}` {
		t.Errorf("got %q, want %q", data, `{"ok":true}`)
	}
}

func TestExport_UnsupportedFormat(t *testing.T) {
	store := &mockExportStore{session: testSession(), actions: testActions()}
	mocks := defaultExporters()
	svc := buildService(store, mocks, nil)

	_, err := svc.Export(context.Background(), "sess-1", domain.ExportFormat("yaml"))
	if err == nil {
		t.Fatal("expected error for unsupported format")
	}
	if got := err.Error(); got != "unsupported export format: yaml" {
		t.Errorf("got %q", got)
	}
}

func TestExport_SessionNotFound(t *testing.T) {
	store := &mockExportStore{sessErr: domain.ErrSessionNotFound}
	svc := buildService(store, defaultExporters(), nil)

	_, err := svc.Export(context.Background(), "missing", domain.FormatMarkdown)
	if err == nil {
		t.Fatal("expected error")
	}
	if !errors.Is(err, domain.ErrSessionNotFound) {
		t.Errorf("expected ErrSessionNotFound wrapped, got %v", err)
	}
}

func TestExport_GetActionsError(t *testing.T) {
	store := &mockExportStore{
		session: testSession(),
		actErr:  errors.New("db read failed"),
	}
	svc := buildService(store, defaultExporters(), nil)

	_, err := svc.Export(context.Background(), "sess-1", domain.FormatMarkdown)
	if err == nil {
		t.Fatal("expected error")
	}
	if got := err.Error(); got != "getting actions: db read failed" {
		t.Errorf("got %q", got)
	}
}

func TestExport_ExporterError(t *testing.T) {
	store := &mockExportStore{session: testSession(), actions: testActions()}
	mocks := []mockExporter{
		{format: domain.FormatMarkdown, err: errors.New("render failed")},
	}
	svc := buildService(store, mocks, nil)

	_, err := svc.Export(context.Background(), "sess-1", domain.FormatMarkdown)
	if err == nil {
		t.Fatal("expected error")
	}
	if got := err.Error(); got != "exporting markdown: render failed" {
		t.Errorf("got %q", got)
	}
}

func TestExportSession_SkipsStore(t *testing.T) {
	// Store errors should never be reached.
	store := &mockExportStore{sessErr: errors.New("should not be called")}
	mocks := []mockExporter{
		{format: domain.FormatBash, output: []byte("#!/bin/bash\necho ok")},
	}
	svc := buildService(store, mocks, nil)

	session := testSession()
	actions := testActions()

	data, err := svc.ExportSession(context.Background(), session, actions, domain.FormatBash)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(data) != "#!/bin/bash\necho ok" {
		t.Errorf("got %q", data)
	}
}

func TestExport_NoiseFilterApplied(t *testing.T) {
	actions := testActions() // includes a ListDir observation
	store := &mockExportStore{session: testSession(), actions: actions}

	// Track what the exporter receives.
	var received []domain.ActionRequest
	mocks := []mockExporter{
		{format: domain.FormatMarkdown, output: []byte("ok")},
	}

	// Replace with a capturing exporter.
	svc := &ExportService{
		store:  store,
		filter: NewNoiseFilter(FilterModerate, nil), // removes ListDir
	}
	capturing := &capturingExporter{
		inner:    &mocks[0],
		received: &received,
	}
	svc.exporters = append(svc.exporters, capturing)

	_, err := svc.Export(context.Background(), "sess-1", domain.FormatMarkdown)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// The moderate filter removes ListDir actions.
	for _, a := range received {
		if a.ActionType == domain.ActionListDir {
			t.Error("noise filter should have removed ListDir action")
		}
	}
	if len(received) != 2 {
		t.Errorf("expected 2 actions after filter, got %d", len(received))
	}
}

// capturingExporter wraps a mockExporter and records the actions it receives.
type capturingExporter struct {
	inner    *mockExporter
	received *[]domain.ActionRequest
}

func (c *capturingExporter) Export(ctx context.Context, session domain.Session, actions []domain.ActionRequest, format domain.ExportFormat) ([]byte, error) {
	*c.received = append(*c.received, actions...)
	return c.inner.Export(ctx, session, actions, format)
}
