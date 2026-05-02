package risk

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/vardotech/sentinel/internal/domain"
)

// Classifier implements port.Normalizer by classifying actions
// with risk levels and categories based on action type and target.
type Classifier struct {
	// highRiskPaths are path patterns that indicate high-risk file modifications.
	highRiskPaths []string
	// criticalPaths are path patterns that indicate critical-risk modifications.
	criticalPaths []string
	// highRiskCommands are shell command prefixes considered high-risk.
	highRiskCommands []string
}

// New creates a Classifier with default classification rules.
func New() *Classifier {
	return &Classifier{
		highRiskPaths: []string{
			"*.env", "*.pem", "*.key", "*.secret",
			"Dockerfile", "docker-compose*",
			".github/workflows/*",
			"Makefile", "Taskfile*",
		},
		criticalPaths: []string{
			".claude/settings.json",
			".vscode/settings.json",
			"go.mod", "go.sum",
			"package.json", "package-lock.json",
			"yarn.lock", "pnpm-lock.yaml",
			"requirements.txt", "Pipfile.lock",
		},
		highRiskCommands: []string{
			"rm ", "rm -rf", "sudo ", "chmod ", "chown ",
			"curl | sh", "curl | bash", "wget ",
			"npm install -g", "pip install",
			"docker run", "eval ",
		},
	}
}

// Normalize enriches the ActionRequest with Category and RiskClass.
// It does not overwrite fields that are already set.
func (c *Classifier) Normalize(ctx context.Context, req *domain.ActionRequest) error {
	if req == nil {
		return domain.ErrInvalidInput
	}

	// Set category if not already set.
	if req.Category == "" {
		req.Category = domain.CategoryForType(req.ActionType)
	}

	// Set risk class if not already set.
	if req.RiskClass == "" {
		req.RiskClass = c.classifyRisk(req)
	}

	return nil
}

// classifyRisk determines the risk level based on action type and target.
func (c *Classifier) classifyRisk(req *domain.ActionRequest) domain.RiskClass {
	switch req.ActionType {
	case domain.ActionReadFile, domain.ActionListDir:
		return domain.RiskLow

	case domain.ActionWriteFile, domain.ActionEditFile:
		return c.classifyFileRisk(req.Target)

	case domain.ActionDeleteFile, domain.ActionMoveFile:
		risk := c.classifyFileRisk(req.Target)
		if risk == domain.RiskLow {
			return domain.RiskMedium // deletes/moves are inherently riskier
		}
		return risk

	case domain.ActionInstallPkg:
		return domain.RiskHigh // any package install is high-risk

	case domain.ActionRemovePkg:
		return domain.RiskMedium

	case domain.ActionRunCommand, domain.ActionRunScript:
		return c.classifyCommandRisk(req.Target)

	case domain.ActionFetchURL:
		return domain.RiskMedium

	default:
		return domain.RiskMedium
	}
}

// classifyFileRisk evaluates the risk level of a file path.
func (c *Classifier) classifyFileRisk(path string) domain.RiskClass {
	if path == "" {
		return domain.RiskLow
	}

	base := filepath.Base(path)

	// Check critical paths first (exact match or glob).
	for _, pattern := range c.criticalPaths {
		if matched, _ := filepath.Match(pattern, base); matched {
			return domain.RiskCritical
		}
		if matched, _ := filepath.Match(pattern, path); matched {
			return domain.RiskCritical
		}
	}

	// Check high-risk paths.
	for _, pattern := range c.highRiskPaths {
		if matched, _ := filepath.Match(pattern, base); matched {
			return domain.RiskHigh
		}
		if matched, _ := filepath.Match(pattern, path); matched {
			return domain.RiskHigh
		}
	}

	return domain.RiskLow
}

// classifyCommandRisk evaluates the risk level of a shell command.
func (c *Classifier) classifyCommandRisk(cmd string) domain.RiskClass {
	if cmd == "" {
		return domain.RiskLow
	}

	lower := strings.ToLower(strings.TrimSpace(cmd))

	// Check for critical commands.
	if strings.HasPrefix(lower, "rm -rf /") || strings.Contains(lower, "sudo rm") {
		return domain.RiskCritical
	}

	// Check high-risk commands.
	for _, prefix := range c.highRiskCommands {
		if strings.HasPrefix(lower, prefix) || strings.Contains(lower, prefix) {
			return domain.RiskHigh
		}
	}

	// Pipe to sh/bash is dangerous regardless of source.
	if strings.Contains(lower, "| sh") || strings.Contains(lower, "| bash") {
		return domain.RiskHigh
	}

	// Build/test commands are low risk.
	if isLowRiskCommand(lower) {
		return domain.RiskLow
	}

	return domain.RiskMedium
}

// isLowRiskCommand returns true for known safe commands.
func isLowRiskCommand(cmd string) bool {
	safePrefix := []string{
		"go test", "go build", "go fmt", "go vet",
		"npm test", "npm run test", "npm run build", "npm run lint",
		"yarn test", "yarn build", "yarn lint",
		"make test", "make build", "make lint",
		"cat ", "echo ", "ls ", "pwd", "date", "whoami",
		"git status", "git log", "git diff", "git branch",
	}
	for _, p := range safePrefix {
		if strings.HasPrefix(cmd, p) {
			return true
		}
	}
	return false
}
