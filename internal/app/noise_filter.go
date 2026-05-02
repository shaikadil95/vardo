package app

import (
	"path/filepath"
	"strings"

	"github.com/vardotech/sentinel/internal/domain"
)

// FilterLevel controls how aggressively the noise filter removes actions.
type FilterLevel string

const (
	FilterAggressive FilterLevel = "aggressive"
	FilterModerate   FilterLevel = "moderate"
	FilterVerbose    FilterLevel = "verbose"
)

// NoiseFilter removes or suppresses uninteresting actions from a recap.
type NoiseFilter struct {
	Level           FilterLevel
	ExcludePatterns []string
}

// NewNoiseFilter creates a NoiseFilter with the given settings.
func NewNoiseFilter(level FilterLevel, excludePatterns []string) *NoiseFilter {
	return &NoiseFilter{
		Level:           level,
		ExcludePatterns: excludePatterns,
	}
}

// Filter removes noise from an action list based on the configured level.
func (f *NoiseFilter) Filter(actions []domain.ActionRequest) []domain.ActionRequest {
	var result []domain.ActionRequest

	for _, a := range actions {
		if f.shouldExclude(a) {
			continue
		}
		result = append(result, a)
	}

	return result
}

// shouldExclude returns true if the action should be filtered out.
func (f *NoiseFilter) shouldExclude(a domain.ActionRequest) bool {
	// Always apply user exclude patterns.
	if f.matchesExcludePattern(a.Target) {
		return true
	}

	switch f.Level {
	case FilterAggressive:
		return f.aggressiveFilter(a)
	case FilterModerate:
		return f.moderateFilter(a)
	case FilterVerbose:
		return false // verbose shows everything
	default:
		return f.moderateFilter(a)
	}
}

// aggressiveFilter removes observations and low-signal actions.
func (f *NoiseFilter) aggressiveFilter(a domain.ActionRequest) bool {
	// Remove all observations.
	if a.Category == domain.CategoryObservation {
		return true
	}

	// Remove lockfile internals (only keep top-level package changes).
	if f.isLockfileInternal(a) {
		return true
	}

	// Remove repeated read operations.
	if a.ActionType == domain.ActionReadFile || a.ActionType == domain.ActionListDir {
		return true
	}

	return false
}

// moderateFilter removes obvious noise while keeping signal.
func (f *NoiseFilter) moderateFilter(a domain.ActionRequest) bool {
	// Remove lockfile internals.
	if f.isLockfileInternal(a) {
		return true
	}

	// Remove directory listings (low signal).
	if a.ActionType == domain.ActionListDir {
		return true
	}

	return false
}

// isLockfileInternal returns true for transitive dependency lockfile entries.
func (f *NoiseFilter) isLockfileInternal(a domain.ActionRequest) bool {
	if a.ActionType != domain.ActionInstallPkg {
		return false
	}
	// If it came from lockfile parsing and is marked as transitive, filter it.
	if a.Source == domain.SourceGitDiff {
		if v, ok := a.Parameters["transitive"]; ok {
			if b, ok := v.(bool); ok && b {
				return true
			}
		}
	}
	return false
}

// matchesExcludePattern checks if a target matches any exclude glob.
func (f *NoiseFilter) matchesExcludePattern(target string) bool {
	if target == "" {
		return false
	}

	for _, pattern := range f.ExcludePatterns {
		// Try matching the full path.
		if matched, _ := filepath.Match(pattern, target); matched {
			return true
		}
		// Try matching just the filename.
		if matched, _ := filepath.Match(pattern, filepath.Base(target)); matched {
			return true
		}
		// Handle ** glob (not natively supported by filepath.Match).
		if strings.Contains(pattern, "**") {
			parts := strings.SplitN(pattern, "**", 2)
			prefix := parts[0]
			suffix := ""
			if len(parts) > 1 {
				suffix = strings.TrimPrefix(parts[1], "/")
			}

			// Match: prefix matches start AND suffix matches end/basename.
			prefixOK := prefix == "" || strings.HasPrefix(target, prefix)
			suffixOK := suffix == ""
			if !suffixOK {
				// Try matching suffix as a glob against the basename or path tail.
				if matched, _ := filepath.Match(suffix, filepath.Base(target)); matched {
					suffixOK = true
				}
				if matched, _ := filepath.Match(suffix, target); matched {
					suffixOK = true
				}
			}
			if prefixOK && suffixOK {
				return true
			}
		}
	}

	return false
}
