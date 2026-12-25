package agent

import (
	"context"

	"github.com/marcosx3/codeforge/internal/domain"
)

// Agent define o contrato comum para todos os agentes do CodeForge.
type Agent interface {
	Name() string
	Execute(ctx context.Context, input AgentInput) (AgentOutput, error)
}

// AgentInput reúne os dados que podem ser enviados a um agente.
type AgentInput struct {
	Task       domain.Task
	Plan       *domain.ImplementationPlan
	Code       string
	Files      []domain.GeneratedFile
	Review     *ReviewResult
	TestReport *domain.TestReport
	Test       *TestResult
}

// AgentOutput reúne os resultados produzidos por um agente.
type AgentOutput struct {
	AgentName string
	Content   string
	Status    string
	Plan      *domain.ImplementationPlan
	Code      string
	Files     []domain.GeneratedFile
	Review    *ReviewResult
	Test      *TestResult
}

// ReviewResult representa a análise realizada pelo Reviewer.
type ReviewResult struct {
	Approved bool     `json:"approved"`
	Summary  string   `json:"summary"`
	Findings []string `json:"findings"`
}

// TestResult representa a análise realizada pelo Tester.
type TestResult struct {
	Approved bool     `json:"approved"`
	Summary  string   `json:"summary"`
	Findings []string `json:"findings"`
}
