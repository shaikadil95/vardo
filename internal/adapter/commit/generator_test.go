package commit

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/vardotech/sentinel/internal/domain"
	"github.com/vardotech/sentinel/internal/port"
)

// Compile-time interface check.
var _ port.CommitMessageGenerator = (*Generator)(nil)

func testSession() domain.Session {
	return domain.Session{
		ID:        "01HXYZ1234567890ABCDEF",
		StartedAt: time.Now().Add(-10 * time.Minute),
		Agent:     "copilot",
		Project:   "/home/user/project",
	}
}

func TestGenerate_OnlyNewFiles(t *testing.T) {
	g := New()
	actions := []domain.ActionRequest{
		{ActionType: domain.ActionWriteFile, Target: "internal/server/handler.go"},
		{ActionType: domain.ActionWriteFile, Target: "internal/server/router.go"},
		{ActionType: domain.ActionWriteFile, Target: "internal/server/middleware.go"},
	}

	msg, err := g.Generate(context.Background(), testSession(), actions)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !strings.HasPrefix(msg.Subject, "feat") {
		t.Errorf("expected feat type, got subject: %s", msg.Subject)
	}
}

func TestGenerate_OnlyEdits(t *testing.T) {
	g := New()
	actions := []domain.ActionRequest{
		{ActionType: domain.ActionEditFile, Target: "internal/server/handler.go"},
		{ActionType: domain.ActionEditFile, Target: "internal/server/router.go"},
	}

	msg, err := g.Generate(context.Background(), testSession(), actions)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !strings.HasPrefix(msg.Subject, "fix") {
		t.Errorf("expected fix type for only-edits, got subject: %s", msg.Subject)
	}
}

func TestGenerate_OnlyPackageInstalls(t *testing.T) {
	g := New()
	actions := []domain.ActionRequest{
		{
			ActionType: domain.ActionInstallPkg,
			Target:     "express",
			Parameters: map[string]any{"version": "4.18.2"},
		},
		{
			ActionType: domain.ActionInstallPkg,
			Target:     "helmet",
			Parameters: map[string]any{"version": "7.1.0"},
		},
	}

	msg, err := g.Generate(context.Background(), testSession(), actions)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !strings.HasPrefix(msg.Subject, "build") {
		t.Errorf("expected build type, got subject: %s", msg.Subject)
	}
	if !strings.Contains(msg.Body, "+express@4.18.2") {
		t.Errorf("body should contain package info, got: %s", msg.Body)
	}
	if !strings.Contains(msg.Body, "+helmet@7.1.0") {
		t.Errorf("body should contain package info, got: %s", msg.Body)
	}
}

func TestGenerate_TestCommands(t *testing.T) {
	g := New()
	actions := []domain.ActionRequest{
		{ActionType: domain.ActionRunCommand, Target: "npm test"},
		{ActionType: domain.ActionRunCommand, Target: "npm run test:coverage"},
	}

	msg, err := g.Generate(context.Background(), testSession(), actions)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !strings.HasPrefix(msg.Subject, "test") {
		t.Errorf("expected test type, got subject: %s", msg.Subject)
	}
}

func TestGenerate_DocChanges(t *testing.T) {
	g := New()
	actions := []domain.ActionRequest{
		{ActionType: domain.ActionEditFile, Target: "README.md"},
		{ActionType: domain.ActionWriteFile, Target: "docs/guide.md"},
	}

	msg, err := g.Generate(context.Background(), testSession(), actions)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !strings.HasPrefix(msg.Subject, "docs") {
		t.Errorf("expected docs type, got subject: %s", msg.Subject)
	}
}

func TestGenerate_SubjectRespectsMaxLength(t *testing.T) {
	g := New(WithMaxSubjectLen(40))
	actions := []domain.ActionRequest{
		{ActionType: domain.ActionWriteFile, Target: "internal/very/deep/nested/directory/structure/handler.go"},
		{ActionType: domain.ActionWriteFile, Target: "internal/very/deep/nested/directory/structure/router.go"},
		{ActionType: domain.ActionWriteFile, Target: "internal/very/deep/nested/directory/structure/middleware.go"},
	}

	msg, err := g.Generate(context.Background(), testSession(), actions)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(msg.Subject) > 40 {
		t.Errorf("subject exceeds max length 40: len=%d, subject=%q", len(msg.Subject), msg.Subject)
	}
}

func TestGenerate_BodyContainsCounts(t *testing.T) {
	g := New()
	actions := []domain.ActionRequest{
		{ActionType: domain.ActionWriteFile, Target: "internal/api/handler.go"},
		{ActionType: domain.ActionEditFile, Target: "internal/api/router.go"},
		{ActionType: domain.ActionDeleteFile, Target: "internal/api/old.go"},
		{
			ActionType: domain.ActionInstallPkg,
			Target:     "express",
			Parameters: map[string]any{"version": "4.18.2"},
		},
		{ActionType: domain.ActionRunCommand, Target: "npm test"},
	}

	msg, err := g.Generate(context.Background(), testSession(), actions)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !strings.Contains(msg.Body, "1 created") {
		t.Errorf("body should mention created files: %s", msg.Body)
	}
	if !strings.Contains(msg.Body, "1 modified") {
		t.Errorf("body should mention modified files: %s", msg.Body)
	}
	if !strings.Contains(msg.Body, "1 deleted") {
		t.Errorf("body should mention deleted files: %s", msg.Body)
	}
	if !strings.Contains(msg.Body, "+express@4.18.2") {
		t.Errorf("body should mention packages: %s", msg.Body)
	}
	// Commands are excluded from the body — they inform type inference only.
	if strings.Contains(msg.Body, "npm test") {
		t.Errorf("body should not contain commands: %s", msg.Body)
	}
}

func TestGenerate_FooterWithSessionID(t *testing.T) {
	g := New(WithSessionID(true))
	session := testSession()

	msg, err := g.Generate(context.Background(), session, []domain.ActionRequest{
		{ActionType: domain.ActionEditFile, Target: "main.go"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expected := "[sentinel:" + session.ID + "]"
	if msg.Footer != expected {
		t.Errorf("expected footer %q, got %q", expected, msg.Footer)
	}
}

func TestGenerate_FooterOmittedWhenDisabled(t *testing.T) {
	g := New(WithSessionID(false))

	msg, err := g.Generate(context.Background(), testSession(), []domain.ActionRequest{
		{ActionType: domain.ActionEditFile, Target: "main.go"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if msg.Footer != "" {
		t.Errorf("expected empty footer, got %q", msg.Footer)
	}
}

func TestGenerate_EmptyActions(t *testing.T) {
	g := New()

	msg, err := g.Generate(context.Background(), testSession(), nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if msg.Subject == "" {
		t.Error("subject should not be empty for empty actions")
	}
	if !strings.HasPrefix(msg.Subject, "chore") {
		t.Errorf("expected chore type for empty actions, got: %s", msg.Subject)
	}
}

func TestGenerate_ScopeDetection(t *testing.T) {
	g := New()
	actions := []domain.ActionRequest{
		{ActionType: domain.ActionWriteFile, Target: "internal/server/handler.go"},
		{ActionType: domain.ActionWriteFile, Target: "internal/server/router.go"},
		{ActionType: domain.ActionEditFile, Target: "internal/client/client.go"},
	}

	msg, err := g.Generate(context.Background(), testSession(), actions)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// server has 2 files, client has 1 → scope should be "server"
	if !strings.Contains(msg.Subject, "(server)") {
		t.Errorf("expected scope 'server', got subject: %s", msg.Subject)
	}
}

func TestGenerate_RootFilesNoScope(t *testing.T) {
	g := New()
	actions := []domain.ActionRequest{
		{ActionType: domain.ActionWriteFile, Target: "main.go"},
		{ActionType: domain.ActionWriteFile, Target: "README.md"},
	}

	msg, err := g.Generate(context.Background(), testSession(), actions)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if strings.Contains(msg.Subject, "(") {
		t.Errorf("expected no scope for root files, got subject: %s", msg.Subject)
	}
}

func TestGenerate_FullMethodFormat(t *testing.T) {
	g := New(WithSessionID(true))
	session := testSession()
	actions := []domain.ActionRequest{
		{ActionType: domain.ActionWriteFile, Target: "internal/api/handler.go"},
		{ActionType: domain.ActionEditFile, Target: "internal/api/router.go"},
	}

	msg, err := g.Generate(context.Background(), session, actions)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	full := msg.Full()

	// Should have subject.
	if !strings.Contains(full, msg.Subject) {
		t.Error("Full() should contain subject")
	}
	// Should have body separated by blank line.
	if msg.Body != "" && !strings.Contains(full, "\n\n"+msg.Body) {
		t.Error("Full() should contain body after blank line")
	}
	// Should have footer separated by blank line.
	if msg.Footer != "" && !strings.Contains(full, "\n\n"+msg.Footer) {
		t.Error("Full() should contain footer after blank line")
	}
	// Footer should have sentinel tag.
	if !strings.Contains(full, "[sentinel:") {
		t.Error("Full() should contain sentinel tag in footer")
	}
}

func TestGenerate_ConfigFileChanges(t *testing.T) {
	g := New()
	actions := []domain.ActionRequest{
		{ActionType: domain.ActionEditFile, Target: "config.json"},
		{ActionType: domain.ActionEditFile, Target: "settings.yaml"},
	}

	msg, err := g.Generate(context.Background(), testSession(), actions)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !strings.HasPrefix(msg.Subject, "chore") {
		t.Errorf("expected chore type for config files, got subject: %s", msg.Subject)
	}
}

func TestGenerate_PackageRemoval(t *testing.T) {
	g := New()
	actions := []domain.ActionRequest{
		{ActionType: domain.ActionRemovePkg, Target: "lodash"},
	}

	msg, err := g.Generate(context.Background(), testSession(), actions)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !strings.HasPrefix(msg.Subject, "build") {
		t.Errorf("expected build type for package removal, got subject: %s", msg.Subject)
	}
	if !strings.Contains(msg.Body, "-lodash") {
		t.Errorf("body should show removed package: %s", msg.Body)
	}
}

func TestGenerate_DefaultMaxSubjectLen(t *testing.T) {
	g := New()
	// Generate enough actions to potentially create a long subject.
	actions := make([]domain.ActionRequest, 50)
	for i := range actions {
		actions[i] = domain.ActionRequest{
			ActionType: domain.ActionWriteFile,
			Target:     "internal/server/handler.go",
		}
	}

	msg, err := g.Generate(context.Background(), testSession(), actions)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(msg.Subject) > 72 {
		t.Errorf("subject exceeds default max 72: len=%d, subject=%q", len(msg.Subject), msg.Subject)
	}
}

func TestGenerate_PredominantlyDeletions(t *testing.T) {
	g := New()
	actions := []domain.ActionRequest{
		{ActionType: domain.ActionDeleteFile, Target: "internal/old/a.go"},
		{ActionType: domain.ActionDeleteFile, Target: "internal/old/b.go"},
		{ActionType: domain.ActionDeleteFile, Target: "internal/old/c.go"},
		{ActionType: domain.ActionEditFile, Target: "internal/old/keep.go"},
	}

	msg, err := g.Generate(context.Background(), testSession(), actions)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !strings.HasPrefix(msg.Subject, "refactor") {
		t.Errorf("expected refactor for predominantly deletions, got subject: %s", msg.Subject)
	}
}
