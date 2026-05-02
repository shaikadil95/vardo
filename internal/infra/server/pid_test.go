package server

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/vardotech/sentinel/internal/domain"
)

func TestWritePID_CreatesFileWithCurrentPID(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "sentinel.pid")

	if err := WritePID(path); err != nil {
		t.Fatalf("WritePID: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}

	got, err := strconv.Atoi(string(data))
	if err != nil {
		t.Fatalf("parse PID: %v", err)
	}
	if got != os.Getpid() {
		t.Errorf("PID = %d, want %d", got, os.Getpid())
	}
}

func TestReadPID_ReadsCorrectPID(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sentinel.pid")
	if err := os.WriteFile(path, []byte("12345"), 0o644); err != nil {
		t.Fatal(err)
	}

	pid, err := ReadPID(path)
	if err != nil {
		t.Fatalf("ReadPID: %v", err)
	}
	if pid != 12345 {
		t.Errorf("PID = %d, want 12345", pid)
	}
}

func TestReadPID_ReturnsZeroForMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nonexistent.pid")

	pid, err := ReadPID(path)
	if err != nil {
		t.Fatalf("ReadPID: %v", err)
	}
	if pid != 0 {
		t.Errorf("PID = %d, want 0", pid)
	}
}

func TestRemovePID_DeletesFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sentinel.pid")
	if err := os.WriteFile(path, []byte("1"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := RemovePID(path); err != nil {
		t.Fatalf("RemovePID: %v", err)
	}

	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("PID file still exists after RemovePID")
	}
}

func TestRemovePID_NoOpForMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nonexistent.pid")

	if err := RemovePID(path); err != nil {
		t.Fatalf("RemovePID on missing file: %v", err)
	}
}

func TestCheckRunning_NilWhenNoPIDFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sentinel.pid")

	if err := CheckRunning(path); err != nil {
		t.Fatalf("CheckRunning: %v", err)
	}
}

func TestCheckRunning_CleansUpStalePID(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sentinel.pid")
	// Write a PID that almost certainly doesn't exist.
	if err := os.WriteFile(path, []byte("999999999"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := CheckRunning(path); err != nil {
		t.Fatalf("CheckRunning with stale PID: %v", err)
	}

	// Stale PID file should have been cleaned up.
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("stale PID file was not removed")
	}
}

func TestCheckRunning_ReturnsDaemonRunningForCurrentProcess(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sentinel.pid")
	if err := os.WriteFile(path, []byte(strconv.Itoa(os.Getpid())), 0o644); err != nil {
		t.Fatal(err)
	}

	err := CheckRunning(path)
	if !errors.Is(err, domain.ErrDaemonRunning) {
		t.Fatalf("CheckRunning = %v, want ErrDaemonRunning", err)
	}
}
