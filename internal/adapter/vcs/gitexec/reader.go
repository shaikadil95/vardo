// Package gitexec implements port.VCSReader by shelling out to git.
package gitexec

import (
	"fmt"
	"os/exec"
	"strings"
)

// Reader implements port.VCSReader using git subprocesses.
type Reader struct{}

// New returns a Reader.
func New() *Reader { return &Reader{} }

func (r *Reader) ProjectRoot(dir string) (string, error) {
	cmd := exec.Command("git", "rev-parse", "--show-toplevel")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git rev-parse --show-toplevel: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

func (r *Reader) HEAD(dir string) string {
	cmd := exec.Command("git", "rev-parse", "HEAD")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func (r *Reader) Branch(dir string) string {
	cmd := exec.Command("git", "rev-parse", "--abbrev-ref", "HEAD")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	branch := strings.TrimSpace(string(out))
	if branch == "HEAD" {
		return "" // detached HEAD
	}
	return branch
}

func (r *Reader) Diff(dir, fromRef string) (diffText, statText string, err error) {
	args := []string{"diff", "--unified=5"}
	if fromRef != "" {
		args = append(args, fromRef)
	}
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, diffErr := cmd.Output()
	if diffErr != nil {
		return "", "", fmt.Errorf("git diff: %w", diffErr)
	}
	diffText = string(out)

	statArgs := []string{"diff", "--stat"}
	if fromRef != "" {
		statArgs = append(statArgs, fromRef)
	}
	cmd = exec.Command("git", statArgs...)
	cmd.Dir = dir
	out, _ = cmd.Output()
	statText = strings.TrimSpace(string(out))

	return diffText, statText, nil
}
