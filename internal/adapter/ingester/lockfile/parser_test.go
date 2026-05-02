package lockfile_test

import (
	"context"
	"testing"

	"github.com/vardotech/sentinel/internal/adapter/ingester/lockfile"
	"github.com/vardotech/sentinel/internal/domain"
)

var beforeNPMLock = []byte(`{
  "name": "test-project",
  "lockfileVersion": 3,
  "packages": {
    "": {
      "name": "test-project",
      "version": "1.0.0"
    },
    "node_modules/typescript": {
      "version": "5.2.2"
    },
    "node_modules/react": {
      "version": "18.2.0"
    }
  }
}`)

var afterNPMLock = []byte(`{
  "name": "test-project",
  "lockfileVersion": 3,
  "packages": {
    "": {
      "name": "test-project",
      "version": "1.0.0"
    },
    "node_modules/typescript": {
      "version": "5.3.3"
    },
    "node_modules/react": {
      "version": "18.2.0"
    },
    "node_modules/zod": {
      "version": "3.22.4"
    },
    "node_modules/@tanstack/react-query": {
      "version": "5.17.1"
    }
  }
}`)

func TestParser_NPM_AddedAndUpgraded(t *testing.T) {
	parser := lockfile.New()
	ctx := context.Background()

	actions, err := parser.Ingest(ctx, domain.LockfileInput{
		Format:        "npm",
		BeforeContent: beforeNPMLock,
		AfterContent:  afterNPMLock,
	})
	if err != nil {
		t.Fatalf("Ingest: %v", err)
	}

	if len(actions) != 3 {
		t.Fatalf("expected 3 actions (2 added + 1 upgraded), got %d", len(actions))
	}

	// Check zod was added
	zod := findByPackage(actions, "zod")
	if zod == nil {
		t.Fatal("missing zod action")
	}
	if zod.ActionType != domain.ActionInstallPkg {
		t.Errorf("zod: expected install_package, got %s", zod.ActionType)
	}
	if zod.Parameters["change_type"] != "added" {
		t.Errorf("zod change_type: got %v", zod.Parameters["change_type"])
	}

	// Check typescript was upgraded
	ts := findByPackage(actions, "typescript")
	if ts == nil {
		t.Fatal("missing typescript action")
	}
	if ts.Parameters["change_type"] != "upgraded" {
		t.Errorf("typescript change_type: got %v", ts.Parameters["change_type"])
	}
	if ts.Parameters["old_version"] != "5.2.2" {
		t.Errorf("typescript old_version: got %v", ts.Parameters["old_version"])
	}
	if ts.Parameters["new_version"] != "5.3.3" {
		t.Errorf("typescript new_version: got %v", ts.Parameters["new_version"])
	}
}

func TestParser_NPM_Removed(t *testing.T) {
	parser := lockfile.New()
	ctx := context.Background()

	actions, err := parser.Ingest(ctx, domain.LockfileInput{
		Format:        "npm",
		BeforeContent: afterNPMLock,
		AfterContent:  beforeNPMLock,
	})
	if err != nil {
		t.Fatalf("Ingest: %v", err)
	}

	// Should detect zod and @tanstack/react-query as removed, typescript downgraded
	removed := 0
	for _, a := range actions {
		if a.ActionType == domain.ActionRemovePkg {
			removed++
		}
	}
	if removed != 2 {
		t.Errorf("expected 2 removed packages, got %d", removed)
	}
}

func TestParser_NPM_EmptyBefore(t *testing.T) {
	parser := lockfile.New()
	actions, err := parser.Ingest(context.Background(), domain.LockfileInput{
		Format:       "npm",
		AfterContent: afterNPMLock,
	})
	if err != nil {
		t.Fatalf("Ingest: %v", err)
	}
	// All packages in afterNPMLock should be "added"
	if len(actions) < 3 {
		t.Errorf("expected at least 3 added packages, got %d", len(actions))
	}
}

func TestParser_NPM_ScopedPackage(t *testing.T) {
	parser := lockfile.New()
	actions, err := parser.Ingest(context.Background(), domain.LockfileInput{
		Format:       "npm",
		AfterContent: afterNPMLock,
	})
	if err != nil {
		t.Fatalf("Ingest: %v", err)
	}

	tanstack := findByPackage(actions, "@tanstack/react-query")
	if tanstack == nil {
		t.Fatal("missing @tanstack/react-query — scoped package not parsed")
	}
}

var beforeYarnLock = []byte(`# yarn lockfile v1

react@^18.2.0:
  version "18.2.0"
  resolved "https://registry.yarnpkg.com/react/-/react-18.2.0.tgz"

typescript@^5.0.0:
  version "5.2.2"
  resolved "https://registry.yarnpkg.com/typescript/-/typescript-5.2.2.tgz"
`)

var afterYarnLock = []byte(`# yarn lockfile v1

react@^18.2.0:
  version "18.2.0"
  resolved "https://registry.yarnpkg.com/react/-/react-18.2.0.tgz"

typescript@^5.0.0:
  version "5.3.3"
  resolved "https://registry.yarnpkg.com/typescript/-/typescript-5.3.3.tgz"

zod@^3.22.0:
  version "3.22.4"
  resolved "https://registry.yarnpkg.com/zod/-/zod-3.22.4.tgz"
`)

func TestParser_Yarn(t *testing.T) {
	parser := lockfile.New()
	actions, err := parser.Ingest(context.Background(), domain.LockfileInput{
		Format:        "yarn",
		BeforeContent: beforeYarnLock,
		AfterContent:  afterYarnLock,
	})
	if err != nil {
		t.Fatalf("Ingest: %v", err)
	}

	if len(actions) != 2 {
		t.Fatalf("expected 2 actions (1 added + 1 upgraded), got %d", len(actions))
	}

	zod := findByPackage(actions, "zod")
	if zod == nil {
		t.Fatal("missing zod in yarn.lock diff")
	}
	if zod.Parameters["new_version"] != "3.22.4" {
		t.Errorf("zod version: got %v", zod.Parameters["new_version"])
	}
}

func TestParser_UnsupportedFormat(t *testing.T) {
	parser := lockfile.New()
	_, err := parser.Ingest(context.Background(), domain.LockfileInput{Format: "cargo"})
	if err == nil {
		t.Fatal("expected error for unsupported format")
	}
}

func TestParser_WrongInputType(t *testing.T) {
	parser := lockfile.New()
	_, err := parser.Ingest(context.Background(), domain.GitDiffInput{})
	if err == nil {
		t.Fatal("expected error for wrong input type")
	}
}

func findByPackage(actions []domain.ActionRequest, name string) *domain.ActionRequest {
	for i := range actions {
		if pkg, ok := actions[i].Parameters["package"]; ok && pkg == name {
			return &actions[i]
		}
	}
	return nil
}
