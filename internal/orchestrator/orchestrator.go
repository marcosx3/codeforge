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
	"github.com/marcosx3/codeforge/internal/runner"
	"github.com/marcosx3/codeforge/internal/workspace"
)

const maxAttempts = 3

type Orchestrator struct {
	planner          agent.Agent
	developer        agent.Agent
	reviewer         agent.Agent
	tester           agent.Agent
	testRunner       runner.TestRunner
	logger           *log.Logger
	workspaceFactory workspace.Factory
}

type Result struct {
	Workflow      domain.Workflow
	Plan          *domain.ImplementationPlan
	Files         []domain.GeneratedFile
	Review        *agent.ReviewResult
	Test          *agent.TestResult
	TestReport    *domain.TestReport
	Attempts      int
	Approved      bool
	History       []AttemptResult
	WorkspacePath string
}

type AttemptResult struct {
	Number         int
	FilesCount     int
	Approved       bool
	ReviewApproved bool
	TestApproved   bool
	Findings       []string
	TestFindings   []string
	Summary        string
	TestSummary    string
	Changes        []FileChange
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
	logger := log.New(os.Stdout, "[CODEFORGE] ", log.Ldate|log.Ltime)

	return NewOrchestratorWithWorkspace(
		planner, developer, reviewer, logger, nil,
	)
}

func NewOrchestratorWithLogger(
	planner agent.Agent,
	developer agent.Agent,
	reviewer agent.Agent,
	logger *log.Logger,
) *Orchestrator {
	return NewOrchestratorWithWorkspace(
		planner, developer, reviewer, logger, nil,
	)
}

func NewOrchestratorWithWorkspace(
	planner agent.Agent,
	developer agent.Agent,
	reviewer agent.Agent,
	logger *log.Logger,
	workspaceFactory workspace.Factory,
) *Orchestrator {
	if logger == nil {
		logger = log.New(io.Discard, "", 0)
	}

	return &Orchestrator{
		planner:          planner,
		developer:        developer,
		reviewer:         reviewer,
		logger:           logger,
		workspaceFactory: workspaceFactory,
	}
}

func NewOrchestratorWithTesting(
	planner agent.Agent,
	developer agent.Agent,
	reviewer agent.Agent,
	tester agent.Agent,
	testRunner runner.TestRunner,
	logger *log.Logger,
	workspaceFactory workspace.Factory,
) *Orchestrator {
	o := NewOrchestratorWithWorkspace(
		planner,
		developer,
		reviewer,
		logger,
		workspaceFactory,
	)

	o.tester = tester
	o.testRunner = testRunner

	return o
}

func (o *Orchestrator) Run(
	ctx context.Context,
	task domain.Task,
) (Result, error) {
	workflow, err := domain.NewWorkflow(task)
	if err != nil {
		return Result{}, fmt.Errorf("criar workflow: %w", err)
	}

	result := Result{
		Workflow: workflow,
		History:  make([]AttemptResult, 0),
	}

	result.Workflow.Task.Status = domain.TaskRunning

	o.logger.Printf(
		"Workflow iniciado | ID: %s | Tarefa: %s",
		result.Workflow.ID,
		result.Workflow.Task.Title,
	)

	if err := o.validateDependencies(); err != nil {
		o.markWorkflowFailure(&result, err)
		return result, err
	}

	if err := checkContext(ctx); err != nil {
		o.markWorkflowFailure(&result, err)
		return result, err
	}

	// PLANNER
	result.Workflow.SetStatus(domain.WorkflowPlanning)
	o.logger.Println("========== PLANNING ==========")

	plannerOutput, err := o.planner.Execute(ctx, agent.AgentInput{
		Task: result.Workflow.Task,
	})
	if err != nil {
		err = fmt.Errorf("planner: %w", err)
		o.markWorkflowFailure(&result, err)
		return result, err
	}

	if plannerOutput.Plan == nil {
		err = errors.New("planner returned an incomplete plan")
		o.markWorkflowFailure(&result, err)
		return result, err
	}

	result.Plan = plannerOutput.Plan

	o.logger.Printf("Plano criado: %s", result.Plan.Summary)

	if err := checkContext(ctx); err != nil {
		o.markWorkflowFailure(&result, err)
		return result, err
	}

	// WORKSPACE
	var currentWorkspace workspace.Workspace

	if o.workspaceFactory != nil {
		currentWorkspace, err = o.workspaceFactory.Create(
			ctx,
			result.Workflow.ID,
		)
		if err != nil {
			err = fmt.Errorf("criar workspace: %w", err)
			o.markWorkflowFailure(&result, err)
			return result, err
		}

		result.WorkspacePath = currentWorkspace.Root()

		o.logger.Printf("Workspace criado: %s", result.WorkspacePath)
	}

	var previousFiles []domain.GeneratedFile
	var previousReview *agent.ReviewResult
	var previousTest *agent.TestResult
	var previousTestReport *domain.TestReport

	// CICLO DE DESENVOLVIMENTO
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		if err := checkContext(ctx); err != nil {
			o.markWorkflowFailure(&result, err)
			return result, err
		}

		result.Attempts = attempt
		result.Workflow.Attempts = attempt

		o.logger.Printf(
			"========== TENTATIVA %d/%d ==========",
			attempt,
			maxAttempts,
		)

		// DEVELOPER
		result.Workflow.SetStatus(domain.WorkflowDeveloping)
		o.logger.Println("========== DEVELOPING ==========")

		developerOutput, err := o.developer.Execute(ctx, agent.AgentInput{
			Task:       result.Workflow.Task,
			Plan:       result.Plan,
			Files:      previousFiles,
			Review:     previousReview,
			Test:       previousTest,
			TestReport: previousTestReport,
		})
		if err != nil {
			err = fmt.Errorf("developer na tentativa %d: %w", attempt, err)
			o.markWorkflowFailure(&result, err)
			return result, err
		}

		if len(developerOutput.Files) == 0 {
			err = fmt.Errorf(
				"developer não gerou arquivos na tentativa %d",
				attempt,
			)
			o.markWorkflowFailure(&result, err)
			return result, err
		}

		if err := validateGeneratedFiles(developerOutput.Files); err != nil {
			err = fmt.Errorf("saída do developer: %w", err)
			o.markWorkflowFailure(&result, err)
			return result, err
		}

		changes := compareFiles(previousFiles, developerOutput.Files)

		o.logger.Printf("Arquivos gerados: %d", len(developerOutput.Files))

		for _, change := range changes {
			o.logger.Printf(
				"Arquivo: %s | Status: %s",
				change.Path,
				change.Status,
			)
		}

		// WORKSPACE
		if currentWorkspace != nil {
			if err := checkContext(ctx); err != nil {
				o.markWorkflowFailure(&result, err)
				return result, err
			}

			if err := currentWorkspace.ReplaceFiles(
				ctx,
				developerOutput.Files,
			); err != nil {
				err = fmt.Errorf(
					"gravar arquivos no workspace na tentativa %d: %w",
					attempt,
					err,
				)
				o.markWorkflowFailure(&result, err)
				return result, err
			}
		}

		if err := checkContext(ctx); err != nil {
			o.markWorkflowFailure(&result, err)
			return result, err
		}

		// REVIEWER
		result.Workflow.SetStatus(domain.WorkflowReviewing)
		o.logger.Println("========== REVIEWING ==========")

		reviewerOutput, err := o.reviewer.Execute(ctx, agent.AgentInput{
			Task:  result.Workflow.Task,
			Plan:  result.Plan,
			Files: developerOutput.Files,
		})
		if err != nil {
			err = fmt.Errorf("reviewer na tentativa %d: %w", attempt, err)
			o.markWorkflowFailure(&result, err)
			return result, err
		}

		review := reviewerOutput.Review

		if review == nil {
			err = fmt.Errorf(
				"reviewer não retornou resultado na tentativa %d",
				attempt,
			)
			o.markWorkflowFailure(&result, err)
			return result, err
		}

		if strings.TrimSpace(review.Summary) == "" {
			err = fmt.Errorf(
				"reviewer retornou resumo vazio na tentativa %d",
				attempt,
			)
			o.markWorkflowFailure(&result, err)
			return result, err
		}

		if !review.Approved && len(review.Findings) == 0 {
			err = fmt.Errorf(
				"reviewer rejeitou a implementação sem informar problemas na tentativa %d",
				attempt,
			)
			o.markWorkflowFailure(&result, err)
			return result, err
		}

		result.Files = developerOutput.Files
		result.Review = review
		result.Test = nil
		result.TestReport = nil
		result.Approved = false

		attemptResult := AttemptResult{
			Number:         attempt,
			FilesCount:     len(developerOutput.Files),
			ReviewApproved: review.Approved,
			Findings:       append([]string(nil), review.Findings...),
			Summary:        review.Summary,
			Changes:        changes,
		}

		o.logger.Printf("Resumo da revisão: %s", review.Summary)

		// REVISÃO REPROVADA: retorna ao Developer.
		if !review.Approved {
			o.logger.Println("Reviewer reprovou a implementação.")

			attemptResult.Approved = false
			result.History = append(result.History, attemptResult)

			previousFiles = developerOutput.Files
			previousReview = review
			previousTest = nil
			previousTestReport = nil

			continue
		}

		o.logger.Println("Implementação aprovada pelo Reviewer.")

		// MODO COMPATIBILIDADE:
		// construtores antigos não habilitam testes.
		if o.tester == nil {
			attemptResult.Approved = true
			result.History = append(result.History, attemptResult)

			result.Approved = true
			result.Workflow.SetStatus(domain.WorkflowAwaitingApproval)
			result.Workflow.Task.Status = domain.TaskRunning

			o.logger.Println("Workflow aguardando aprovação humana.")
			return result, nil
		}

		// TEST RUNNER
		if err := checkContext(ctx); err != nil {
			o.markWorkflowFailure(&result, err)
			return result, err
		}

		result.Workflow.SetStatus(domain.WorkflowTesting)
		o.logger.Println("========== TEST RUNNER ==========")

		report, err := o.testRunner.Run(ctx, result.WorkspacePath)
		if err != nil {
			err = fmt.Errorf("test runner na tentativa %d: %w", attempt, err)
			o.markWorkflowFailure(&result, err)
			return result, err
		}

		result.TestReport = &report

		// TESTER AGENT
		if err := checkContext(ctx); err != nil {
			o.markWorkflowFailure(&result, err)
			return result, err
		}

		o.logger.Println("========== TESTER ==========")

		testerOutput, err := o.tester.Execute(ctx, agent.AgentInput{
			Task:       result.Workflow.Task,
			Plan:       result.Plan,
			Files:      developerOutput.Files,
			Review:     review,
			TestReport: &report,
		})
		if err != nil {
			err = fmt.Errorf("tester na tentativa %d: %w", attempt, err)
			o.markWorkflowFailure(&result, err)
			return result, err
		}

		testResult := testerOutput.Test

		if testResult == nil {
			err = fmt.Errorf(
				"tester não retornou resultado na tentativa %d",
				attempt,
			)
			o.markWorkflowFailure(&result, err)
			return result, err
		}

		if strings.TrimSpace(testResult.Summary) == "" {
			err = fmt.Errorf(
				"tester retornou resumo vazio na tentativa %d",
				attempt,
			)
			o.markWorkflowFailure(&result, err)
			return result, err
		}

		if !testResult.Approved && len(testResult.Findings) == 0 {
			err = fmt.Errorf(
				"tester reprovou sem informar problemas na tentativa %d",
				attempt,
			)
			o.markWorkflowFailure(&result, err)
			return result, err
		}

		result.Test = testResult
		result.TestReport = &report

		attemptResult.TestApproved = testResult.Approved
		attemptResult.TestFindings = append(
			[]string(nil),
			testResult.Findings...,
		)
		attemptResult.TestSummary = testResult.Summary

		// As duas aprovações são necessárias.
		attemptResult.Approved = review.Approved && testResult.Approved
		result.Approved = attemptResult.Approved

		result.History = append(result.History, attemptResult)

		o.logger.Printf("Resumo dos testes: %s", testResult.Summary)

		if result.Approved {
			o.logger.Println("Reviewer e Tester aprovaram a implementação.")
			o.logger.Println("Workflow aguardando aprovação humana.")

			result.Workflow.SetStatus(domain.WorkflowAwaitingApproval)
			result.Workflow.Task.Status = domain.TaskRunning

			return result, nil
		}

		// TESTER REPROVOU: retorna ao Developer com os dois feedbacks.
		o.logger.Println("Tester reprovou a implementação.")

		for _, finding := range testResult.Findings {
			o.logger.Printf("- %s", finding)
		}

		previousFiles = developerOutput.Files
		previousReview = review
		previousTest = testResult
		previousTestReport = &report
	}

	// LIMITE DE TENTATIVAS
	result.Approved = false
	result.Workflow.SetStatus(domain.WorkflowFailed)
	result.Workflow.Task.Status = domain.TaskFailed

	o.logger.Println("Limite máximo de tentativas atingido.")

	return result, nil
}

func (o *Orchestrator) validateDependencies() error {
	if o.planner == nil {
		return errors.New("planner não configurado")
	}
	if o.developer == nil {
		return errors.New("developer não configurado")
	}
	if o.reviewer == nil {
		return errors.New("reviewer não configurado")
	}

	if (o.tester == nil) != (o.testRunner == nil) {
		return errors.New("tester e test runner devem ser configurados juntos")
	}

	if o.tester != nil && o.workspaceFactory == nil {
		return errors.New(
			"workspace é obrigatório quando o fluxo de testes está habilitado",
		)
	}

	return nil
}

func validateGeneratedFiles(files []domain.GeneratedFile) error {
	seen := make(map[string]struct{})

	for _, file := range files {
		if strings.TrimSpace(file.Path) == "" {
			return errors.New("arquivo com caminho vazio")
		}
		if strings.TrimSpace(file.Content) == "" {
			return fmt.Errorf("arquivo sem conteúdo: %s", file.Path)
		}

		normalized := normalizePath(file.Path)
		if _, exists := seen[normalized]; exists {
			return fmt.Errorf("arquivo duplicado: %s", file.Path)
		}

		seen[normalized] = struct{}{}
	}

	return nil
}

func checkContext(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("workflow interrompido: %w", err)
	}
	return nil
}

func (o *Orchestrator) markWorkflowFailure(result *Result, err error) {
	if errors.Is(err, context.Canceled) ||
		errors.Is(err, context.DeadlineExceeded) {
		result.Workflow.SetStatus(domain.WorkflowCanceled)
	} else {
		result.Workflow.SetStatus(domain.WorkflowFailed)
	}

	result.Workflow.Task.Status = domain.TaskFailed
	o.logFailure(result.Workflow, err)
}

func (o *Orchestrator) logFailure(workflow domain.Workflow, err error) {
	o.logger.Printf(
		"Workflow encerrado com falha | ID: %s | Status: %s | Erro: %v",
		workflow.ID,
		workflow.Status,
		err,
	)
}

func compareFiles(
	previous []domain.GeneratedFile,
	current []domain.GeneratedFile,
) []FileChange {
	previousMap := make(map[string]string)
	currentMap := make(map[string]string)

	for _, file := range previous {
		previousMap[normalizePath(file.Path)] = file.Content
	}
	for _, file := range current {
		currentMap[normalizePath(file.Path)] = file.Content
	}

	changes := make([]FileChange, 0)

	for filePath, content := range currentMap {
		previousContent, exists := previousMap[filePath]

		switch {
		case !exists:
			changes = append(changes, FileChange{
				Path: filePath, Status: "created",
			})
		case previousContent != content:
			changes = append(changes, FileChange{
				Path: filePath, Status: "modified",
			})
		default:
			changes = append(changes, FileChange{
				Path: filePath, Status: "unchanged",
			})
		}
	}

	for filePath := range previousMap {
		if _, exists := currentMap[filePath]; !exists {
			changes = append(changes, FileChange{
				Path: filePath, Status: "removed",
			})
		}
	}

	return changes
}

func normalizePath(filePath string) string {
	normalized := strings.ReplaceAll(filePath, "\\", "/")
	return path.Clean(normalized)
}
