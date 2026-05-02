package detector

import (
	"os"
	"os/exec"
	"path/filepath"
	"sort"
)

// DetectedAgent holds information about a detected AI agent or IDE.
type DetectedAgent struct {
	Name       string   // "claude", "copilot", "vscode", "cursor"
	Confidence string   // "high", "medium", "low"
	Indicators []string // What triggered detection ("env:CLAUDE_CODE", "dir:.claude/", "path:claude")
	ConfigPath string   // Where hook config should be written
}

// confidenceRank returns a numeric rank for sorting (lower = higher confidence).
func confidenceRank(c string) int {
	switch c {
	case "high":
		return 0
	case "medium":
		return 1
	case "low":
		return 2
	default:
		return 3
	}
}

// Detect scans for known AI agents and IDEs in the current environment.
// projectRoot is the root of the project being analyzed.
func Detect(projectRoot string) []DetectedAgent {
	var agents []DetectedAgent

	if a := detectClaude(projectRoot); a != nil {
		agents = append(agents, *a)
	}
	if a := detectCopilot(projectRoot); a != nil {
		agents = append(agents, *a)
	}
	if a := detectVSCode(projectRoot); a != nil {
		agents = append(agents, *a)
	}
	if a := detectCursor(projectRoot); a != nil {
		agents = append(agents, *a)
	}

	sort.Slice(agents, func(i, j int) bool {
		return confidenceRank(agents[i].Confidence) < confidenceRank(agents[j].Confidence)
	})

	return agents
}

func detectClaude(projectRoot string) *DetectedAgent {
	var indicators []string
	confidence := ""

	if os.Getenv("CLAUDE_CODE") != "" {
		indicators = append(indicators, "env:CLAUDE_CODE")
		confidence = "high"
	}

	if dirExists(filepath.Join(projectRoot, ".claude")) {
		indicators = append(indicators, "dir:.claude/")
		if confidence == "" {
			confidence = "medium"
		}
	}

	if _, err := exec.LookPath("claude"); err == nil {
		indicators = append(indicators, "path:claude")
		if confidence == "" {
			confidence = "low"
		}
	}

	if len(indicators) == 0 {
		return nil
	}

	return &DetectedAgent{
		Name:       "claude",
		Confidence: confidence,
		Indicators: indicators,
		ConfigPath: ".claude/settings.json",
	}
}

func detectCopilot(projectRoot string) *DetectedAgent {
	var indicators []string
	confidence := ""

	if os.Getenv("GITHUB_COPILOT") != "" {
		indicators = append(indicators, "env:GITHUB_COPILOT")
		confidence = "high"
	}

	if dirExists(filepath.Join(projectRoot, ".github")) {
		hasCopilot := false
		if _, err := exec.LookPath("copilot"); err == nil {
			hasCopilot = true
		}
		if _, err := exec.LookPath("gh"); err == nil {
			hasCopilot = true
		}
		if hasCopilot {
			indicators = append(indicators, "dir:.github/")
			if confidence == "" {
				confidence = "medium"
			}
		}
	}

	homeDir, err := os.UserHomeDir()
	if err == nil {
		if dirExists(filepath.Join(homeDir, ".copilot")) {
			indicators = append(indicators, "dir:~/.copilot/")
			if confidence == "" {
				confidence = "low"
			}
		}
	}

	if len(indicators) == 0 {
		return nil
	}

	return &DetectedAgent{
		Name:       "copilot",
		Confidence: confidence,
		Indicators: indicators,
		ConfigPath: ".github/hooks/sentinel.json",
	}
}

func detectVSCode(projectRoot string) *DetectedAgent {
	var indicators []string
	confidence := ""

	if os.Getenv("VSCODE_PID") != "" {
		indicators = append(indicators, "env:VSCODE_PID")
		confidence = "high"
	}

	if dirExists(filepath.Join(projectRoot, ".vscode")) {
		indicators = append(indicators, "dir:.vscode/")
		if confidence == "" {
			confidence = "medium"
		}
	}

	if _, err := exec.LookPath("code"); err == nil {
		indicators = append(indicators, "path:code")
		if confidence == "" {
			confidence = "low"
		}
	}

	if len(indicators) == 0 {
		return nil
	}

	return &DetectedAgent{
		Name:       "vscode",
		Confidence: confidence,
		Indicators: indicators,
		ConfigPath: ".vscode/settings.json",
	}
}

func detectCursor(projectRoot string) *DetectedAgent {
	var indicators []string
	confidence := ""

	if os.Getenv("CURSOR_SESSION") != "" {
		indicators = append(indicators, "env:CURSOR_SESSION")
		confidence = "high"
	}

	if dirExists(filepath.Join(projectRoot, ".cursor")) {
		indicators = append(indicators, "dir:.cursor/")
		if confidence == "" {
			confidence = "medium"
		}
	}

	if len(indicators) == 0 {
		return nil
	}

	return &DetectedAgent{
		Name:       "cursor",
		Confidence: confidence,
		Indicators: indicators,
		ConfigPath: ".cursor/settings.json",
	}
}

func dirExists(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	return info.IsDir()
}
