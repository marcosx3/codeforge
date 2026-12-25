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

type Result struct {
	Plan     *domain.ImplementationPlan
	Files    []domain.GeneratedFile
	Review   *agent.ReviewResult
	Attempts int
	Approved bool
	History  []AttemptResult
}

type AttemptResult struct {
	Number     int
	FilesCount int
	Approved   bool
	Findings   []string
	Summary    string
	Changes    []FileChange
}

type FileChange struct {
	Path   string
	Status string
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
	var result Result

	// Verifica se todas as dependências foram configuradas.
	if o.planner == nil || o.developer == nil || o.reviewer == nil {
		return result, fmt.Errorf("orchestrator dependencies cannot be nil")
	}

	// Verifica se a execução já foi cancelada.
	if err := checkContext(ctx); err != nil {
		return result, err
	}

	// -------------------------------------------------------------------------
	// PLANNER
	// -------------------------------------------------------------------------

	fmt.Println("\n========== PLANNER ==========")

	planOutput, err := o.planner.Execute(ctx, agent.AgentInput{
		Task: task,
	})

	// Verifica o contexto imediatamente após a execução do Planner.
	if ctxErr := checkContext(ctx); ctxErr != nil {
		return result, ctxErr
	}

	if err != nil {
		return result, fmt.Errorf("planner execution failed: %w", err)
	}

	if planOutput.Plan == nil {
		return result, fmt.Errorf("planner returned an incomplete plan")
	}

	result.Plan = planOutput.Plan

	var previousFiles []domain.GeneratedFile
	var previousReview *agent.ReviewResult

	// -------------------------------------------------------------------------
	// DEVELOPER + REVIEWER
	// -------------------------------------------------------------------------

	for attempt := 1; attempt <= maxAttempts; attempt++ {
		// Não inicia uma nova tentativa se o contexto foi cancelado.
		if err := checkContext(ctx); err != nil {
			return result, err
		}

		fmt.Printf("\n========== TENTATIVA %d/%d ==========\n", attempt, maxAttempts)

		// ---------------------------------------------------------------------
		// DEVELOPER
		// ---------------------------------------------------------------------

		fmt.Println("\n========== DEVELOPER ==========")

		developerOutput, err := o.developer.Execute(ctx, agent.AgentInput{
			Task:   task,
			Plan:   result.Plan,
			Files:  previousFiles,
			Review: previousReview,
		})

		// Verifica o contexto depois da execução do Developer.
		if ctxErr := checkContext(ctx); ctxErr != nil {
			return result, ctxErr
		}

		if err != nil {
			return result, fmt.Errorf("developer execution failed: %w", err)
		}

		if len(developerOutput.Files) == 0 {
			return result, fmt.Errorf("developer returned no files")
		}

		// ---------------------------------------------------------------------
		// REVIEWER
		// ---------------------------------------------------------------------

		// Verifica novamente antes de iniciar o Reviewer.
		if err := checkContext(ctx); err != nil {
			return result, err
		}

		fmt.Println("\n========== REVIEWER ==========")

		reviewerOutput, err := o.reviewer.Execute(ctx, agent.AgentInput{
			Task:  task,
			Plan:  result.Plan,
			Files: developerOutput.Files,
		})

		// Verifica o contexto depois da execução do Reviewer.
		if ctxErr := checkContext(ctx); ctxErr != nil {
			return result, ctxErr
		}

		if err != nil {
			return result, fmt.Errorf("reviewer execution failed: %w", err)
		}

		if reviewerOutput.Review == nil {
			return result, fmt.Errorf("reviewer returned no review result")
		}

		// ---------------------------------------------------------------------
		// RESULTADO DA TENTATIVA
		// ---------------------------------------------------------------------

		review := reviewerOutput.Review

		changes := compareFiles(previousFiles, developerOutput.Files)

		result.Files = developerOutput.Files
		result.Review = review
		result.Attempts = attempt
		result.Approved = review.Approved

		attemptResult := AttemptResult{
			Number:     attempt,
			FilesCount: len(developerOutput.Files),
			Approved:   review.Approved,
			Findings:   review.Findings,
			Summary:    review.Summary,
			Changes:    changes,
		}

		result.History = append(result.History, attemptResult)

		fmt.Printf("\nArquivos gerados: %d\n", len(developerOutput.Files))
		fmt.Printf("Arquivos alterados: %d\n", len(changes))
		fmt.Printf("Aprovado: %t\n", review.Approved)
		fmt.Printf("Problemas encontrados: %d\n", len(review.Findings))

		if review.Approved {
			fmt.Println("\nImplementação aprovada!")
			return result, nil
		}

		fmt.Println("\nImplementação reprovada. Preparando nova tentativa...")

		// Guarda os arquivos e o feedback para a próxima execução do Developer.
		previousFiles = developerOutput.Files
		previousReview = review
	}

	fmt.Printf(
		"\nLimite de %d tentativas atingido. Implementação não aprovada.\n",
		maxAttempts,
	)

	return result, nil
}

// checkContext centraliza a verificação de cancelamento.
func checkContext(ctx context.Context) error {
	if ctx == nil {
		return fmt.Errorf("workflow context cannot be nil")
	}

	if err := ctx.Err(); err != nil {
		return fmt.Errorf("workflow canceled: %w", err)
	}

	return nil
}

// compareFiles compara os arquivos da implementação anterior com a atual.
func compareFiles(
	previous []domain.GeneratedFile,
	current []domain.GeneratedFile,
) []FileChange {
	previousMap := make(map[string]domain.GeneratedFile, len(previous))
	currentMap := make(map[string]domain.GeneratedFile, len(current))

	for _, file := range previous {
		key := normalizePath(file.Path)
		previousMap[key] = file
	}

	for _, file := range current {
		key := normalizePath(file.Path)
		currentMap[key] = file
	}

	var changes []FileChange

	// Identifica arquivos criados, modificados ou inalterados.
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

// normalizePath padroniza os caminhos para comparação.
func normalizePath(filePath string) string {
	return path.Clean(strings.ReplaceAll(filePath, "\\", "/"))
}
