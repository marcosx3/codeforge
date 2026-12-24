package orchestrator

import (
	"github.com/marcosx3/codeforge/internal/agent"
)

type Orchestrator struct {
	agents []agent.Agent
}

func NewOrchestrator(agents ...agent.Agent) *Orchestrator {
	return &Orchestrator{
		agents: agents,
	}
}
