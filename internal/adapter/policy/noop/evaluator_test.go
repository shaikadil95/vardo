package noop_test

import (
	"context"
	"testing"
	"time"

	"github.com/vardotech/sentinel/internal/adapter/policy/noop"
	"github.com/vardotech/sentinel/internal/domain"
	"github.com/vardotech/sentinel/internal/port"
)

// Compile-time check: Evaluator implements port.PolicyEvaluator.
var _ port.PolicyEvaluator = (*noop.Evaluator)(nil)

func TestEvaluate_AlwaysAllows(t *testing.T) {
	tests := []struct {
		name string
		req  domain.ActionRequest
	}{
		{
			name: "write_file action",
			req: domain.ActionRequest{
				ID:         "test-1",
				ActionType: domain.ActionWriteFile,
				Target:     "main.go",
				Timestamp:  time.Now(),
			},
		},
		{
			name: "run_command action",
			req: domain.ActionRequest{
				ID:         "test-2",
				ActionType: domain.ActionRunCommand,
				Target:     "rm -rf /",
				Timestamp:  time.Now(),
			},
		},
		{
			name: "install_package action",
			req: domain.ActionRequest{
				ID:         "test-3",
				ActionType: domain.ActionInstallPkg,
				Target:     "evil-package",
				RiskClass:  domain.RiskCritical,
				Timestamp:  time.Now(),
			},
		},
		{
			name: "empty action request",
			req:  domain.ActionRequest{},
		},
	}

	eval := noop.New()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			decision, err := eval.Evaluate(context.Background(), tt.req)

			if err != nil {
				t.Fatalf("expected nil error, got %v", err)
			}
			if decision.Decision != domain.DecisionAllow {
				t.Errorf("expected DecisionAllow, got %q", decision.Decision)
			}
			if decision.PolicyRef != "noop/always-allow" {
				t.Errorf("expected PolicyRef %q, got %q", "noop/always-allow", decision.PolicyRef)
			}
			if decision.Reason != "" {
				t.Errorf("expected empty Reason, got %q", decision.Reason)
			}
			if decision.Suggestion != "" {
				t.Errorf("expected empty Suggestion, got %q", decision.Suggestion)
			}
		})
	}
}
