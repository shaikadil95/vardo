// Package lockfile implements the Ingester interface for parsing lockfile diffs.
// Supports npm (package-lock.json v2/v3) and basic yarn.lock v1.
package lockfile

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/vardotech/sentinel/internal/domain"
	"github.com/vardotech/sentinel/internal/port"
)

// Parser implements port.Ingester for lockfile diffs.
type Parser struct{}

// New creates a new lockfile Parser.
func New() *Parser {
	return &Parser{}
}

// PackageChange represents a detected package modification.
type PackageChange struct {
	Name       string
	OldVersion string // empty for new installs
	NewVersion string // empty for removals
	ChangeType string // "added", "removed", "upgraded", "downgraded"
	Dev        bool
}

// Ingest parses lockfile content and returns ActionRequests for package changes.
func (p *Parser) Ingest(_ context.Context, raw domain.RawInput) ([]domain.ActionRequest, error) {
	input, ok := raw.(domain.LockfileInput)
	if !ok {
		return nil, fmt.Errorf("lockfile: %w", port.ErrInputNotSupported)
	}

	var changes []PackageChange
	var err error

	switch input.Format {
	case "npm":
		changes, err = diffNPMLockfile(input.BeforeContent, input.AfterContent)
	case "yarn":
		changes, err = diffYarnLockfile(input.BeforeContent, input.AfterContent)
	default:
		return nil, fmt.Errorf("lockfile: unsupported format %q", input.Format)
	}

	if err != nil {
		return nil, fmt.Errorf("lockfile: %w", err)
	}

	now := time.Now().UTC()
	var actions []domain.ActionRequest
	for _, ch := range changes {
		actionType := domain.ActionInstallPkg
		if ch.ChangeType == "removed" {
			actionType = domain.ActionRemovePkg
		}

		target := ch.Name
		if ch.NewVersion != "" {
			target = ch.Name + "@" + ch.NewVersion
		}

		action := domain.ActionRequest{
			ID:         domain.NewID(),
			Timestamp:  now,
			ActionType: actionType,
			Category:   domain.CategoryMutation,
			Target:     target,
			Source:     domain.SourceGitDiff,
			Parameters: map[string]any{
				"package":     ch.Name,
				"new_version": ch.NewVersion,
				"old_version": ch.OldVersion,
				"change_type": ch.ChangeType,
				"dev":         ch.Dev,
			},
		}
		actions = append(actions, action)
	}

	return actions, nil
}

// npmLockfileV2 represents package-lock.json v2/v3 structure.
type npmLockfileV2 struct {
	LockfileVersion int                    `json:"lockfileVersion"`
	Packages        map[string]npmPackage  `json:"packages"`
	Dependencies    map[string]npmDepEntry `json:"dependencies"` // v2 fallback
}

type npmPackage struct {
	Version string `json:"version"`
	Dev     bool   `json:"dev"`
}

type npmDepEntry struct {
	Version string `json:"version"`
	Dev     bool   `json:"dev"`
}

// diffNPMLockfile compares before/after package-lock.json content.
func diffNPMLockfile(before, after []byte) ([]PackageChange, error) {
	beforePkgs := extractNPMPackages(before)
	afterPkgs := extractNPMPackages(after)

	var changes []PackageChange

	// Find added or upgraded packages
	for name, afterPkg := range afterPkgs {
		beforePkg, existed := beforePkgs[name]
		if !existed {
			changes = append(changes, PackageChange{
				Name:       name,
				NewVersion: afterPkg.Version,
				ChangeType: "added",
				Dev:        afterPkg.Dev,
			})
		} else if beforePkg.Version != afterPkg.Version {
			changeType := "upgraded"
			if afterPkg.Version < beforePkg.Version {
				changeType = "downgraded"
			}
			changes = append(changes, PackageChange{
				Name:       name,
				OldVersion: beforePkg.Version,
				NewVersion: afterPkg.Version,
				ChangeType: changeType,
				Dev:        afterPkg.Dev,
			})
		}
	}

	// Find removed packages
	for name, beforePkg := range beforePkgs {
		if _, exists := afterPkgs[name]; !exists {
			changes = append(changes, PackageChange{
				Name:       name,
				OldVersion: beforePkg.Version,
				ChangeType: "removed",
				Dev:        beforePkg.Dev,
			})
		}
	}

	return changes, nil
}

// extractNPMPackages extracts top-level package names and versions from package-lock.json.
func extractNPMPackages(data []byte) map[string]npmPackage {
	result := make(map[string]npmPackage)
	if len(data) == 0 {
		return result
	}

	var lockfile npmLockfileV2
	if err := json.Unmarshal(data, &lockfile); err != nil {
		return result
	}

	// v3 format: packages field with "" prefix for root, "node_modules/x" for deps
	if lockfile.Packages != nil {
		for path, pkg := range lockfile.Packages {
			// Skip root package entry
			if path == "" {
				continue
			}
			// Extract package name from "node_modules/<name>" path
			name := extractPackageName(path)
			if name != "" && pkg.Version != "" {
				result[name] = pkg
			}
		}
		return result
	}

	// v2 fallback: dependencies field
	for name, dep := range lockfile.Dependencies {
		result[name] = npmPackage(dep)
	}

	return result
}

// extractPackageName extracts the package name from a node_modules path.
// "node_modules/zod" → "zod"
// "node_modules/@tanstack/react-query" → "@tanstack/react-query"
// Nested deps (node_modules/a/node_modules/b) are skipped (only top-level).
func extractPackageName(path string) string {
	const prefix = "node_modules/"
	if len(path) <= len(prefix) {
		return ""
	}

	rest := path[len(prefix):]

	// Skip nested node_modules (transitive deps)
	if idx := indexAfterPrefix(rest); idx >= 0 {
		return ""
	}

	return rest
}

func indexAfterPrefix(s string) int {
	const marker = "node_modules/"
	for i := 0; i <= len(s)-len(marker); i++ {
		if s[i:i+len(marker)] == marker {
			return i
		}
	}
	return -1
}
