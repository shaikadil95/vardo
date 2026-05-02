package server

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/vardotech/sentinel/internal/domain"
)

// WritePID writes the current process PID to the given file path.
func WritePID(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("creating PID dir: %w", err)
	}
	return os.WriteFile(path, []byte(strconv.Itoa(os.Getpid())), 0o644)
}

// ReadPID reads the PID from the file. Returns 0 if file doesn't exist.
func ReadPID(path string) (int, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		return 0, fmt.Errorf("invalid PID file: %w", err)
	}
	return pid, nil
}

// RemovePID deletes the PID file.
func RemovePID(path string) error {
	err := os.Remove(path)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// CheckRunning checks if a daemon is already running.
// Returns nil if no daemon is running (safe to start).
// Returns domain.ErrDaemonRunning if a live daemon is detected.
// Cleans up stale PID files automatically.
func CheckRunning(path string) error {
	pid, err := ReadPID(path)
	if err != nil {
		return err
	}
	if pid == 0 {
		return nil
	}

	proc, err := os.FindProcess(pid)
	if err != nil {
		_ = RemovePID(path)
		return nil
	}

	err = proc.Signal(syscall.Signal(0))
	if err != nil {
		_ = RemovePID(path)
		return nil
	}

	return domain.ErrDaemonRunning
}
