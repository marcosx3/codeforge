package orchestrator

import (
	"context"
	"fmt"

	"github.com/marcosx3/codeforge/internal/agent"
	"github.com/marcosx3/codeforge/internal/domain"
)

const maxAttempts = 3

type Orchestrator struct {
	planner   agent.Agent
	developer agent.Agent
	reviewer  agent.Agent
}

type Result struct {
	Plan     *domain.ImplementationPlan
	Files    []domain.GeneratedFile
	Review   *agent.ReviewResult
	Attempts int
	Approved bool
}

func NewOrchestrator(
	planner agent.Agent,
	developer agent.Agent,
	reviewer agent.Agent,
) *Orchestrator {
	return &Orchestrator{
		planner:   planner,
		developer: developer,
		reviewer:  reviewer,
	}
}

func (o *Orchestrator) Run(
	ctx context.Context,
	task domain.Task,
) (Result, error) {

	if o.planner == nil || o.developer == nil || o.reviewer == nil {
		return Result{}, fmt.Errorf("orchestrator: missing agent dependency")
	}

	// 1. Planejamento
	planOutput, err := o.planner.Execute(ctx, agent.AgentInput{
		Task: task,
	})
	if err != nil {
		return Result{}, fmt.Errorf("planner execution failed: %w", err)
	}

	if planOutput.Plan == nil {
		return Result{}, fmt.Errorf("planner returned an incomplete plan")
	}

	result := Result{
		Plan: planOutput.Plan,
	}

	var previousFiles []domain.GeneratedFile
	var previousReview *agent.ReviewResult

	// 2. Implementação e revisão
	for attempt := 1; attempt <= maxAttempts; attempt++ {

		result.Attempts = attempt

		// Developer
		developerOutput, err := o.developer.Execute(ctx, agent.AgentInput{
			Task:   task,
			Plan:   result.Plan,
			Files:  previousFiles,
			Review: previousReview,
		})
		if err != nil {
			return result, fmt.Errorf(
				"developer execution failed on attempt %d: %w",
				attempt,
				err,
			)
		}

		if len(developerOutput.Files) == 0 {
			return result, fmt.Errorf(
				"developer returned no files on attempt %d",
				attempt,
			)
		}

		// Reviewer
		reviewerOutput, err := o.reviewer.Execute(ctx, agent.AgentInput{
			Task:  task,
			Plan:  result.Plan,
			Files: developerOutput.Files,
		})
		if err != nil {
			return result, fmt.Errorf(
				"reviewer execution failed on attempt %d: %w",
				attempt,
				err,
			)
		}

		if reviewerOutput.Review == nil {
			return result, fmt.Errorf(
				"reviewer returned no review on attempt %d",
				attempt,
			)
		}

		// Atualiza o resultado
		result.Files = developerOutput.Files
		result.Review = reviewerOutput.Review
		result.Approved = reviewerOutput.Review.Approved

		// Código aprovado: encerra o fluxo
		if result.Approved {
			return result, nil
		}

		// Guarda os dados para a próxima correção
		previousFiles = developerOutput.Files
		previousReview = reviewerOutput.Review
	}

	// Limite de tentativas atingido
	return result, nil
}
