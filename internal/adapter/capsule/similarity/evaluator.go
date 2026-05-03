// Package similarity implements port.SimilarityEvaluator using a weighted scoring
// algorithm over branch, project, files (Jaccard), agent, and recency signals.
package similarity

import (
	"time"

	"github.com/vardotech/sentinel/internal/domain"
)

const (
	weightBranch  = 0.40
	weightProject = 0.25
	weightFiles   = 0.20 // Jaccard coefficient of file sets
	weightAgent   = 0.10
	weightRecency = 0.05 // 1.0 for <1h, linear decay to 0.0 at 30 days

	// Threshold is the minimum score for a capsule to be considered applicable.
	// Exported so callers (CapsuleService) can reference a single constant.
	Threshold = 0.55

	recencyFullHours = 1.0
	recencyZeroDays  = 30.0
)

// Evaluator is the weighted similarity scorer. Create via New().
type Evaluator struct{}

// New returns a new Evaluator.
func New() *Evaluator { return &Evaluator{} }

// Score computes a [0.0, 1.0] similarity between current context and a capsule's SCI.
// Weights: branch=0.40, project=0.25, files=0.20 (Jaccard), agent=0.10, recency=0.05.
// Both-empty branch or both-empty files contribute 0.0 (no signal, not perfect match).
func (e *Evaluator) Score(current, candidate domain.SurroundingContextInfo) float64 {
	var score float64

	if current.Branch != "" && current.Branch == candidate.Branch {
		score += weightBranch
	}
	if current.Project != "" && current.Project == candidate.Project {
		score += weightProject
	}

	score += weightFiles * jaccard(current.Files, candidate.Files)

	if current.Agent != "" && current.Agent == candidate.Agent {
		score += weightAgent
	}

	score += weightRecency * recencyWeight(candidate.EndedAt)

	return score
}

// jaccard computes the Jaccard similarity coefficient for two string slices.
// Returns 0.0 when both are empty — empty lists carry no signal.
func jaccard(a, b []string) float64 {
	if len(a) == 0 && len(b) == 0 {
		return 0.0
	}
	setA := make(map[string]struct{}, len(a))
	for _, v := range a {
		setA[v] = struct{}{}
	}
	unionSet := make(map[string]struct{}, len(a)+len(b))
	for _, v := range a {
		unionSet[v] = struct{}{}
	}
	var intersection int
	for _, v := range b {
		unionSet[v] = struct{}{}
		if _, ok := setA[v]; ok {
			intersection++
		}
	}
	if len(unionSet) == 0 {
		return 0.0
	}
	return float64(intersection) / float64(len(unionSet))
}

// recencyWeight returns a [0.0, 1.0] weight based on how recently the capsule ended.
// 1.0 for sessions ended <1h ago, linear decay to 0.0 at 30 days, 0.0 if zero time.
func recencyWeight(endedAt time.Time) float64 {
	if endedAt.IsZero() {
		return 0.0
	}
	hours := time.Since(endedAt).Hours()
	if hours <= recencyFullHours {
		return 1.0
	}
	days := hours / 24.0
	if days >= recencyZeroDays {
		return 0.0
	}
	maxHours := recencyZeroDays * 24.0
	return 1.0 - (hours-recencyFullHours)/(maxHours-recencyFullHours)
}
