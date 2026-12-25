package orchestrator

import (
	"context"
	"fmt"
	"path"
	"strings"

	"github.com/marcosx3/codeforge/internal/agent"
	"github.com/marcosx3/codeforge/internal/domain"
)

const maxAttempts = 3

type Orchestrator struct {
	planner   agent.Agent
	developer agent.Agent
	reviewer  agent.Agent
}

type FileChange struct {
	Path   string
	Status string
}

type AttemptResult struct {
	Number     int
	FilesCount int
	Approved   bool
	Findings   []string
	Summary    string
	Changes    []FileChange
}

type Result struct {
	Plan     *domain.ImplementationPlan
	Files    []domain.GeneratedFile
	Review   *agent.ReviewResult
	Attempts int
	Approved bool
	History  []AttemptResult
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
		return Result{}, fmt.Errorf(
			"orchestrator: missing agent dependency",
		)
	}

	// 1. Planejamento
	planOutput, err := o.planner.Execute(ctx, agent.AgentInput{
		Task: task,
	})
	if err != nil {
		return Result{}, fmt.Errorf(
			"planner execution failed: %w",
			err,
		)
	}

	if planOutput.Plan == nil {
		return Result{}, fmt.Errorf(
			"planner returned an incomplete plan",
		)
	}

	result := Result{
		Plan: planOutput.Plan,
	}

	var previousFiles []domain.GeneratedFile
	var previousReview *agent.ReviewResult

	// 2. Implementação e revisão
	for attempt := 1; attempt <= maxAttempts; attempt++ {

		result.Attempts = attempt

		fmt.Printf(
			"\n========== TENTATIVA %d/%d ==========\n",
			attempt,
			maxAttempts,
		)

		// Developer
		fmt.Println("\n[DEVELOPER]")
		fmt.Println("Gerando implementação...")

		developerOutput, err := o.developer.Execute(
			ctx,
			agent.AgentInput{
				Task:   task,
				Plan:   result.Plan,
				Files:  previousFiles,
				Review: previousReview,
			},
		)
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

		fmt.Printf(
			"Arquivos gerados: %d\n",
			len(developerOutput.Files),
		)

		// Reviewer
		fmt.Println("\n[REVIEWER]")
		fmt.Println("Analisando implementação...")

		reviewerOutput, err := o.reviewer.Execute(
			ctx,
			agent.AgentInput{
				Task:  task,
				Plan:  result.Plan,
				Files: developerOutput.Files,
			},
		)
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

		changes := compareFiles(
			previousFiles,
			developerOutput.Files,
		)

		result.History = append(
			result.History,
			AttemptResult{
				Number:     attempt,
				FilesCount: len(developerOutput.Files),
				Approved:   reviewerOutput.Review.Approved,
				Findings: append(
					[]string(nil),
					reviewerOutput.Review.Findings...,
				),
				Summary: reviewerOutput.Review.Summary,
				Changes: changes,
			},
		)

		fmt.Printf(
			"Aprovado: %t\n",
			result.Approved,
		)

		fmt.Printf(
			"Problemas encontrados: %d\n",
			len(reviewerOutput.Review.Findings),
		)

		// Código aprovado: encerra o fluxo
		if result.Approved {
			fmt.Println("\nImplementação aprovada!")
			return result, nil
		}

		// Guarda os dados para a próxima correção
		previousFiles = developerOutput.Files
		previousReview = reviewerOutput.Review

		fmt.Println("\nImplementação reprovada.")
	}

	// Limite de tentativas atingido
	fmt.Println("\nLimite de tentativas atingido.")

	return result, nil
}

func compareFiles(
	previous []domain.GeneratedFile,
	current []domain.GeneratedFile,
) []FileChange {

	previousMap := make(map[string]domain.GeneratedFile)
	currentMap := make(map[string]domain.GeneratedFile)

	normalizePath := func(filePath string) string {
		return path.Clean(
			strings.ReplaceAll(filePath, "\\", "/"),
		)
	}

	for _, file := range previous {
		previousMap[normalizePath(file.Path)] = file
	}

	for _, file := range current {
		currentMap[normalizePath(file.Path)] = file
	}

	var changes []FileChange

	// Identifica arquivos criados, modificados e inalterados.
	for _, file := range current {
		key := normalizePath(file.Path)

		oldFile, exists := previousMap[key]

		if !exists {
			changes = append(changes, FileChange{
				Path:   file.Path,
				Status: "created",
			})
			continue
		}

		if oldFile.Content != file.Content {
			changes = append(changes, FileChange{
				Path:   file.Path,
				Status: "modified",
			})
			continue
		}

		changes = append(changes, FileChange{
			Path:   file.Path,
			Status: "unchanged",
		})
	}

	// Identifica arquivos removidos.
	for _, file := range previous {
		key := normalizePath(file.Path)

		if _, exists := currentMap[key]; !exists {
			changes = append(changes, FileChange{
				Path:   file.Path,
				Status: "removed",
			})
		}
	}

	return changes
}
