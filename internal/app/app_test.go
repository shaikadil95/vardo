package app

import (
	"testing"
	"time"

	"github.com/vardotech/sentinel/internal/domain"
)

func TestNoiseFilter_ModerateRemovesDirListings(t *testing.T) {
	f := NewNoiseFilter(FilterModerate, nil)

	actions := []domain.ActionRequest{
		{ActionType: domain.ActionListDir, Target: "/src", Category: domain.CategoryObservation},
		{ActionType: domain.ActionWriteFile, Target: "main.go", Category: domain.CategoryMutation},
		{ActionType: domain.ActionRunCommand, Target: "go test ./...", Category: domain.CategoryMutation},
	}

	result := f.Filter(actions)
	if len(result) != 2 {
		t.Fatalf("expected 2 actions after moderate filter, got %d", len(result))
	}
	if result[0].Target != "main.go" {
		t.Errorf("expected main.go first, got %s", result[0].Target)
	}
}

func TestNoiseFilter_AggressiveRemovesObservations(t *testing.T) {
	f := NewNoiseFilter(FilterAggressive, nil)

	actions := []domain.ActionRequest{
		{ActionType: domain.ActionReadFile, Target: "main.go", Category: domain.CategoryObservation},
		{ActionType: domain.ActionWriteFile, Target: "main.go", Category: domain.CategoryMutation},
		{ActionType: domain.ActionListDir, Target: "/src", Category: domain.CategoryObservation},
		{ActionType: domain.ActionInstallPkg, Target: "express", Category: domain.CategoryMutation},
	}

	result := f.Filter(actions)
	if len(result) != 2 {
		t.Fatalf("expected 2 actions after aggressive filter, got %d", len(result))
	}
}

func TestNoiseFilter_VerboseKeepsEverything(t *testing.T) {
	f := NewNoiseFilter(FilterVerbose, nil)

	actions := []domain.ActionRequest{
		{ActionType: domain.ActionReadFile, Target: "a.go"},
		{ActionType: domain.ActionListDir, Target: "/"},
		{ActionType: domain.ActionWriteFile, Target: "b.go"},
	}

	result := f.Filter(actions)
	if len(result) != 3 {
		t.Fatalf("verbose should keep all, got %d", len(result))
	}
}

func TestNoiseFilter_ExcludePatterns(t *testing.T) {
	f := NewNoiseFilter(FilterVerbose, []string{"*.log", "node_modules/**"})

	actions := []domain.ActionRequest{
		{ActionType: domain.ActionWriteFile, Target: "app.log"},
		{ActionType: domain.ActionWriteFile, Target: "node_modules/express/index.js"},
		{ActionType: domain.ActionWriteFile, Target: "src/main.go"},
	}

	result := f.Filter(actions)
	if len(result) != 1 {
		t.Fatalf("expected 1 action after pattern exclusion, got %d", len(result))
	}
	if result[0].Target != "src/main.go" {
		t.Errorf("expected src/main.go, got %s", result[0].Target)
	}
}

func TestNoiseFilter_DoubleStarSuffix(t *testing.T) {
	f := NewNoiseFilter(FilterVerbose, []string{"**/*.log", "**/*.tmp"})

	actions := []domain.ActionRequest{
		{ActionType: domain.ActionWriteFile, Target: "logs/app.log"},
		{ActionType: domain.ActionWriteFile, Target: "deep/nested/dir/debug.tmp"},
		{ActionType: domain.ActionWriteFile, Target: "src/main.go"},
		{ActionType: domain.ActionWriteFile, Target: "server.log"},
	}

	result := f.Filter(actions)
	if len(result) != 1 {
		t.Fatalf("expected 1 action after **/*.ext exclusion, got %d", len(result))
	}
	if result[0].Target != "src/main.go" {
		t.Errorf("expected src/main.go, got %s", result[0].Target)
	}
}

func TestDeduplicate(t *testing.T) {
	r := &RecapService{}

	now := time.Now()
	actions := []domain.ActionRequest{
		{Target: "main.go", ActionType: domain.ActionWriteFile, Timestamp: now, Source: domain.SourceGitDiff},
		{Target: "main.go", ActionType: domain.ActionWriteFile, Timestamp: now.Add(2 * time.Second), Source: domain.SourceHook},
		{Target: "other.go", ActionType: domain.ActionWriteFile, Timestamp: now, Source: domain.SourceGitDiff},
	}

	result := r.deduplicate(actions)
	if len(result) != 2 {
		t.Fatalf("expected 2 actions after dedup, got %d", len(result))
	}

	// The main.go entry should be the hook source (higher priority).
	for _, a := range result {
		if a.Target == "main.go" && a.Source != domain.SourceHook {
			t.Errorf("expected hook source for main.go dedup winner, got %s", a.Source)
		}
	}
}

func TestBuildSummary(t *testing.T) {
	r := &RecapService{}

	actions := []domain.ActionRequest{
		{ActionType: domain.ActionWriteFile, Target: "new.go", Category: domain.CategoryMutation},
		{ActionType: domain.ActionEditFile, Target: "existing.go", Category: domain.CategoryMutation, Parameters: map[string]any{"additions": 10, "deletions": 3}},
		{ActionType: domain.ActionInstallPkg, Target: "express@4.18.0", Category: domain.CategoryMutation, Parameters: map[string]any{"version": "4.18.0"}},
		{ActionType: domain.ActionRunCommand, Target: "npm test", Category: domain.CategoryMutation},
		{ActionType: domain.ActionReadFile, Target: "readme.md", Category: domain.CategoryObservation},
	}

	summary := r.buildSummary(actions)

	if summary.TotalActions != 5 {
		t.Errorf("total: got %d, want 5", summary.TotalActions)
	}
	if summary.Mutations != 4 {
		t.Errorf("mutations: got %d, want 4", summary.Mutations)
	}
	if summary.Observations != 1 {
		t.Errorf("observations: got %d, want 1", summary.Observations)
	}
	if len(summary.PackagesAdded) != 1 {
		t.Errorf("packages: got %d, want 1", len(summary.PackagesAdded))
	}
	if len(summary.FilesCreated) != 1 {
		t.Errorf("created: got %d, want 1", len(summary.FilesCreated))
	}
	if len(summary.FilesModified) != 1 {
		t.Errorf("modified: got %d, want 1", len(summary.FilesModified))
	}
	if len(summary.CommandsRun) != 1 {
		t.Errorf("commands: got %d, want 1", len(summary.CommandsRun))
	}
}
