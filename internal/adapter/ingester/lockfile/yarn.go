package lockfile

import (
	"bufio"
	"regexp"
	"strings"

	"github.com/vardotech/sentinel/internal/domain"
)

// yarnEntry holds a parsed yarn.lock entry.
type yarnEntry struct {
	Name    string
	Version string
}

var (
	// Matches: "package-name@^1.0.0":
	yarnPackageHeader = regexp.MustCompile(`^"?(@?[^@"]+)@[^"]*"?:`)
	// Matches:   version "1.2.3"
	yarnVersionLine = regexp.MustCompile(`^\s+version\s+"([^"]+)"`)
)

// diffYarnLockfile compares before/after yarn.lock content.
func diffYarnLockfile(before, after []byte) ([]PackageChange, error) {
	beforePkgs := parseYarnLock(before)
	afterPkgs := parseYarnLock(after)

	var changes []PackageChange

	for name, afterVer := range afterPkgs {
		beforeVer, existed := beforePkgs[name]
		if !existed {
			changes = append(changes, PackageChange{
				Name:       name,
				NewVersion: afterVer,
				ChangeType: "added",
			})
		} else if beforeVer != afterVer {
			changes = append(changes, PackageChange{
				Name:       name,
				OldVersion: beforeVer,
				NewVersion: afterVer,
				ChangeType: "upgraded",
			})
		}
	}

	for name, beforeVer := range beforePkgs {
		if _, exists := afterPkgs[name]; !exists {
			changes = append(changes, PackageChange{
				Name:       name,
				OldVersion: beforeVer,
				ChangeType: "removed",
			})
		}
	}

	return changes, nil
}

// parseYarnLock extracts package name → version from yarn.lock v1 format.
func parseYarnLock(data []byte) map[string]string {
	result := make(map[string]string)
	if len(data) == 0 {
		return result
	}

	// Suppress duplicate entries — yarn.lock may list the same package
	// multiple times with different version constraints resolving to same version.
	_ = domain.SourceGitDiff // keep domain import for consistency

	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	var currentName string

	for scanner.Scan() {
		line := scanner.Text()

		// Skip comments and empty lines
		if strings.HasPrefix(line, "#") || strings.TrimSpace(line) == "" {
			continue
		}

		// Package header line
		if m := yarnPackageHeader.FindStringSubmatch(line); m != nil {
			currentName = m[1]
			continue
		}

		// Version line under a package header
		if currentName != "" {
			if m := yarnVersionLine.FindStringSubmatch(line); m != nil {
				result[currentName] = m[1]
				currentName = ""
			}
		}
	}

	return result
}
