package agent

import (
	"context"

	"github.com/marcosx3/codeforge/internal/domain"
)

type Agent interface {
	Name() string
	Execute(ctx context.Context, input AgentInput) (AgentOutput, error)
}

type AgentInput struct {
	Task   domain.Task
	Plan   *domain.ImplementationPlan
	Code   string
	Review *ReviewResult
}

type AgentOutput struct {
	AgentName string
	Content   string
	Status    string

	Plan   *domain.ImplementationPlan
	Code   string
	Review *ReviewResult
}
type ReviewResult struct {
	Approved bool     `json:"approved"`
	Findings []string `json:"findings"`
	Summary  string   `json:"summary"`
}
