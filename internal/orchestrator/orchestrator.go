package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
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
	logger    *log.Logger
}

type Result struct {
	Workflow domain.Workflow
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

// NewOrchestrator mantém compatibilidade com o código existente.
func NewOrchestrator(
	planner agent.Agent,
	developer agent.Agent,
	reviewer agent.Agent,
) *Orchestrator {
	logger := log.New(
		os.Stdout,
		"[CODEFORGE] ",
		log.Ldate|log.Ltime,
	)

	return NewOrchestratorWithLogger(
		planner,
		developer,
		reviewer,
		logger,
	)
}

// NewOrchestratorWithLogger permite injetar um logger personalizado.
func NewOrchestratorWithLogger(
	planner agent.Agent,
	developer agent.Agent,
	reviewer agent.Agent,
	logger *log.Logger,
) *Orchestrator {
	if logger == nil {
		logger = log.New(io.Discard, "", 0)
	}

	return &Orchestrator{
		planner:   planner,
		developer: developer,
		reviewer:  reviewer,
		logger:    logger,
	}
}

func (o *Orchestrator) Run(
	ctx context.Context,
	task domain.Task,
) (Result, error) {
	var result Result

	workflow, err := domain.NewWorkflow(task)
	if err != nil {
		return result, fmt.Errorf("create workflow: %w", err)
	}

	result.Workflow = workflow
	result.Workflow.Task.Status = domain.TaskRunning

	if o.planner == nil || o.developer == nil || o.reviewer == nil {
		err := fmt.Errorf("orchestrator dependencies cannot be nil")
		markWorkflowFailure(&result, err)
		return result, err
	}

	if err := checkContext(ctx); err != nil {
		markWorkflowFailure(&result, err)
		return result, err
	}

	o.logger.Printf(
		"Workflow iniciado | ID: %s | Tarefa: %s",
		result.Workflow.ID,
		task.Title,
	)

	// -------------------------------------------------------------------------
	// PLANNER
	// -------------------------------------------------------------------------

	result.Workflow.SetStatus(domain.WorkflowPlanning)

	o.logger.Println("Etapa: PLANNING")

	planOutput, err := o.planner.Execute(ctx, agent.AgentInput{
		Task: task,
	})

	if ctxErr := checkContext(ctx); ctxErr != nil {
		markWorkflowFailure(&result, ctxErr)
		o.logFailure(result.Workflow, ctxErr)
		return result, ctxErr
	}

	if err != nil {
		err = fmt.Errorf("planner execution failed: %w", err)
		markWorkflowFailure(&result, err)
		o.logFailure(result.Workflow, err)
		return result, err
	}

	if planOutput.Plan == nil {
		err := fmt.Errorf("planner returned an incomplete plan")
		markWorkflowFailure(&result, err)
		o.logFailure(result.Workflow, err)
		return result, err
	}

	result.Plan = planOutput.Plan

	o.logger.Println("Planner concluiu o planejamento.")

	var previousFiles []domain.GeneratedFile
	var previousReview *agent.ReviewResult

	// -------------------------------------------------------------------------
	// DEVELOPER + REVIEWER
	// -------------------------------------------------------------------------

	for attempt := 1; attempt <= maxAttempts; attempt++ {
		if err := checkContext(ctx); err != nil {
			markWorkflowFailure(&result, err)
			o.logFailure(result.Workflow, err)
			return result, err
		}

		result.Workflow.Attempts = attempt
		result.Attempts = attempt

		o.logger.Printf(
			"========== TENTATIVA %d/%d ==========",
			attempt,
			maxAttempts,
		)

		// ---------------------------------------------------------------------
		// DEVELOPER
		// ---------------------------------------------------------------------

		result.Workflow.SetStatus(domain.WorkflowDeveloping)

		o.logger.Println("Etapa: DEVELOPING")

		developerOutput, err := o.developer.Execute(ctx, agent.AgentInput{
			Task:   task,
			Plan:   result.Plan,
			Files:  previousFiles,
			Review: previousReview,
		})

		if ctxErr := checkContext(ctx); ctxErr != nil {
			markWorkflowFailure(&result, ctxErr)
			o.logFailure(result.Workflow, ctxErr)
			return result, ctxErr
		}

		if err != nil {
			err = fmt.Errorf("developer execution failed: %w", err)
			markWorkflowFailure(&result, err)
			o.logFailure(result.Workflow, err)
			return result, err
		}

		if len(developerOutput.Files) == 0 {
			err := fmt.Errorf("developer returned no files")
			markWorkflowFailure(&result, err)
			o.logFailure(result.Workflow, err)
			return result, err
		}

		// ---------------------------------------------------------------------
		// REVIEWER
		// ---------------------------------------------------------------------

		if err := checkContext(ctx); err != nil {
			markWorkflowFailure(&result, err)
			o.logFailure(result.Workflow, err)
			return result, err
		}

		result.Workflow.SetStatus(domain.WorkflowReviewing)

		o.logger.Println("Etapa: REVIEWING")

		reviewerOutput, err := o.reviewer.Execute(ctx, agent.AgentInput{
			Task:  task,
			Plan:  result.Plan,
			Files: developerOutput.Files,
		})

		if ctxErr := checkContext(ctx); ctxErr != nil {
			markWorkflowFailure(&result, ctxErr)
			o.logFailure(result.Workflow, ctxErr)
			return result, ctxErr
		}

		if err != nil {
			err = fmt.Errorf("reviewer execution failed: %w", err)
			markWorkflowFailure(&result, err)
			o.logFailure(result.Workflow, err)
			return result, err
		}

		if reviewerOutput.Review == nil {
			err := fmt.Errorf("reviewer returned no review result")
			markWorkflowFailure(&result, err)
			o.logFailure(result.Workflow, err)
			return result, err
		}

		// ---------------------------------------------------------------------
		// RESULTADO DA TENTATIVA
		// ---------------------------------------------------------------------

		review := reviewerOutput.Review

		changes := compareFiles(previousFiles, developerOutput.Files)

		result.Files = developerOutput.Files
		result.Review = review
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

		o.logger.Printf("Arquivos gerados: %d", len(developerOutput.Files))
		o.logger.Printf("Alterações identificadas: %d", len(changes))
		o.logger.Printf("Aprovado pelo Reviewer: %t", review.Approved)
		o.logger.Printf("Problemas encontrados: %d", len(review.Findings))

		if review.Approved {
			result.Workflow.SetStatus(domain.WorkflowAwaitingApproval)

			o.logger.Println("Implementação aprovada pelo Reviewer.")
			o.logger.Println("Workflow aguardando aprovação humana.")

			return result, nil
		}

		o.logger.Println("Implementação reprovada. Preparando nova tentativa.")

		previousFiles = developerOutput.Files
		previousReview = review
	}

	err = fmt.Errorf("maximum number of attempts (%d) reached", maxAttempts)

	markWorkflowFailure(&result, err)

	o.logger.Printf(
		"Limite de %d tentativas atingido. Workflow reprovado.",
		maxAttempts,
	)

	// O workflow terminou sem aprovação, mas não ocorreu erro operacional.
	return result, nil
}

// logFailure registra uma falha do workflow.
func (o *Orchestrator) logFailure(
	workflow domain.Workflow,
	err error,
) {
	o.logger.Printf(
		"Workflow finalizado com estado %s | ID: %s | Erro: %v",
		workflow.Status,
		workflow.ID,
		err,
	)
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

// markWorkflowFailure atualiza o estado final conforme o tipo de erro.
func markWorkflowFailure(result *Result, err error) {
	if errors.Is(err, context.Canceled) ||
		errors.Is(err, context.DeadlineExceeded) {
		result.Workflow.SetStatus(domain.WorkflowCanceled)
	} else {
		result.Workflow.SetStatus(domain.WorkflowFailed)
	}

	result.Workflow.Task.Status = domain.TaskFailed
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
