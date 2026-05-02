package shellhist

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestParseZshHistory(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".zsh_history")

	// Simulate zsh extended format
	now := time.Now()
	base := now.Add(-10 * time.Minute)

	content := `: ` + itoa(base.Unix()) + `:0;ls -la
: ` + itoa(base.Add(1*time.Minute).Unix()) + `:2;npm install express
: ` + itoa(base.Add(2*time.Minute).Unix()) + `:5;go test ./...
: ` + itoa(base.Add(3*time.Minute).Unix()) + `:0;git status
: ` + itoa(now.Add(1*time.Hour).Unix()) + `:0;should-be-excluded
`

	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	p := New()
	start := base.Add(-1 * time.Second)
	end := base.Add(5 * time.Minute)

	entries, err := p.ParseFrom(path, start, end)
	if err != nil {
		t.Fatal(err)
	}

	if len(entries) != 4 {
		t.Fatalf("expected 4 entries, got %d", len(entries))
	}

	// Verify first entry
	if entries[0].Command != "ls -la" {
		t.Errorf("got %q, want %q", entries[0].Command, "ls -la")
	}
	if entries[0].Duration != 0 {
		t.Errorf("got duration %d, want 0", entries[0].Duration)
	}

	// Verify npm install
	if entries[1].Command != "npm install express" {
		t.Errorf("got %q", entries[1].Command)
	}
	if entries[1].Duration != 2 {
		t.Errorf("got duration %d, want 2", entries[1].Duration)
	}

	// Verify excluded entry isn't present
	for _, e := range entries {
		if e.Command == "should-be-excluded" {
			t.Error("future entry should have been excluded")
		}
	}
}

func TestParseBashHistory(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".bash_history")

	now := time.Now()
	base := now.Add(-5 * time.Minute)

	content := `#` + itoa(base.Unix()) + `
echo hello
#` + itoa(base.Add(1*time.Minute).Unix()) + `
npm install lodash
#` + itoa(now.Add(1*time.Hour).Unix()) + `
should-be-excluded
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	p := New()
	start := base.Add(-1 * time.Second)
	end := base.Add(3 * time.Minute)

	entries, err := p.ParseFrom(path, start, end)
	if err != nil {
		t.Fatal(err)
	}

	if len(entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(entries))
	}

	if entries[0].Command != "echo hello" {
		t.Errorf("got %q", entries[0].Command)
	}
	if entries[1].Command != "npm install lodash" {
		t.Errorf("got %q", entries[1].Command)
	}
}

func TestClassifyCommand(t *testing.T) {
	tests := []struct {
		cmd  string
		want string
	}{
		{"npm install express", "install_package"},
		{"yarn add react", "install_package"},
		{"pip install flask", "install_package"},
		{"go get github.com/foo/bar", "install_package"},
		{"brew install jq", "install_package"},
		{"go test ./...", "run_script"},
		{"npm run build", "run_script"},
		{"jest --coverage", "run_script"},
		{"git status", "run_command"},
		{"ls -la", "run_command"},
		{"docker compose up", "run_command"},
	}

	for _, tt := range tests {
		t.Run(tt.cmd, func(t *testing.T) {
			got := string(classifyCommand(tt.cmd))
			if got != tt.want {
				t.Errorf("classifyCommand(%q) = %q, want %q", tt.cmd, got, tt.want)
			}
		})
	}
}

func TestParseZshLine(t *testing.T) {
	line := ": 1700000000:5;git commit -m 'test'"
	ts, dur, cmd, ok := parseZshLine(line)
	if !ok {
		t.Fatal("expected ok")
	}
	if ts.Unix() != 1700000000 {
		t.Errorf("got ts %d", ts.Unix())
	}
	if dur != 5 {
		t.Errorf("got duration %d", dur)
	}
	if cmd != "git commit -m 'test'" {
		t.Errorf("got cmd %q", cmd)
	}
}

func itoa(n int64) string {
	return strconv.FormatInt(n, 10)
}
