package agent

import (
	"context"

	"github.com/marcosx3/codeforge/internal/domain"
)

type Agent interface {
	Name() string

	Execute(
		ctx context.Context,
		task domain.Task,
	) (AgentOutput, error)
}

type AgentOutput struct {
	AgentName string
	Content   string
	Status    string
	Plan      *domain.ImplementationPlan
}
