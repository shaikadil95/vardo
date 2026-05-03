package port

// VCSReader reads metadata from a version-control repository.
// Implementations are expected to call out to git (or another VCS).
// All methods accept a directory so callers can work across multiple repos.
type VCSReader interface {
	// ProjectRoot returns the repository root that contains dir.
	// Returns an error when dir is not inside a repository.
	ProjectRoot(dir string) (string, error)

	// HEAD returns the current HEAD commit SHA, or "" when the repo
	// has no commits or the call fails.
	HEAD(dir string) string

	// Branch returns the current branch name, or "" in detached-HEAD state
	// or when the call fails.
	Branch(dir string) string

	// Diff returns the unified diff and --stat output from fromRef to HEAD.
	// fromRef may be empty ("" means diff against the working tree only).
	Diff(dir, fromRef string) (diffText, statText string, err error)
}
