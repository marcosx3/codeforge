package orchestrator

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/marcosx3/codeforge/internal/agent"
	"github.com/marcosx3/codeforge/internal/domain"
	"github.com/marcosx3/codeforge/internal/workspace"
)

// -----------------------------------------------------------------------------
// Mocks e helpers compartilhados
// -----------------------------------------------------------------------------

type fakeAgent struct {
	name         string
	outputs      []agent.AgentOutput
	err          error
	calls        int
	inputs       []agent.AgentInput
	afterExecute func()
}

func (f *fakeAgent) Name() string {
	return f.name
}

func (f *fakeAgent) Execute(
	ctx context.Context,
	input agent.AgentInput,
) (agent.AgentOutput, error) {
	f.calls++
	f.inputs = append(f.inputs, input)

	if err := ctx.Err(); err != nil {
		return agent.AgentOutput{}, err
	}

	if f.err != nil {
		return agent.AgentOutput{}, f.err
	}

	index := f.calls - 1

	if index >= len(f.outputs) {
		return agent.AgentOutput{}, errors.New("no fake output configured")
	}

	output := f.outputs[index]

	if f.afterExecute != nil {
		f.afterExecute()
	}

	return output, nil
}

func validPlan() agent.AgentOutput {
	return agent.AgentOutput{
		AgentName: "planner",
		Status:    "success",
		Content:   "Plano de implementação",
		Plan: &domain.ImplementationPlan{
			Summary: "Implementar autenticação JWT",
			Steps: []domain.PlanStep{
				{
					Title:       "Criar middleware",
					Description: "Implementar validação JWT",
					Order:       1,
				},
			},
		},
	}
}

func generatedFiles() []domain.GeneratedFile {
	return []domain.GeneratedFile{
		{
			Path:    "internal/auth/jwt.go",
			Content: "package auth\n\nfunc ValidateToken() bool { return true }\n",
		},
		{
			Path:    "internal/api/api.go",
			Content: "package api\n",
		},
	}
}

func newSuccessfulOrchestrator() *Orchestrator {
	planner := &fakeAgent{
		name:    "planner",
		outputs: []agent.AgentOutput{validPlan()},
	}

	developer := &fakeAgent{
		name: "developer",
		outputs: []agent.AgentOutput{
			{
				AgentName: "developer",
				Status:    "success",
				Content:   "Implementação concluída",
				Files:     generatedFiles(),
			},
		},
	}

	reviewer := &fakeAgent{
		name: "reviewer",
		outputs: []agent.AgentOutput{
			{
				AgentName: "reviewer",
				Status:    "success",
				Content:   "Implementação aprovada",
				Review: &agent.ReviewResult{
					Approved: true,
					Summary:  "Código aprovado",
					Findings: []string{},
				},
			},
		},
	}

	return NewOrchestrator(planner, developer, reviewer)
}

// -----------------------------------------------------------------------------
// Testes originais de sucesso
// -----------------------------------------------------------------------------

func TestOrchestratorApprovedOnFirstAttempt(t *testing.T) {
	orchestrator := newSuccessfulOrchestrator()

	result, err := orchestrator.Run(
		context.Background(),
		domain.Task{
			Title:       "Implementar autenticação JWT",
			Description: "Adicionar autenticação JWT na API",
		},
	)

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if !result.Approved {
		t.Fatal("expected implementation to be approved")
	}

	if result.Attempts != 1 {
		t.Fatalf("expected 1 attempt, got %d", result.Attempts)
	}

	if len(result.Files) == 0 {
		t.Fatal("expected generated files")
	}

	if len(result.History) != 1 {
		t.Fatalf("expected 1 history entry, got %d", len(result.History))
	}
}

func TestOrchestratorApprovedOnSecondAttempt(t *testing.T) {
	planner := &fakeAgent{
		name:    "planner",
		outputs: []agent.AgentOutput{validPlan()},
	}

	developer := &fakeAgent{
		name: "developer",
		outputs: []agent.AgentOutput{
			{
				AgentName: "developer",
				Status:    "success",
				Files:     generatedFiles(),
			},
			{
				AgentName: "developer",
				Status:    "success",
				Files:     generatedFiles(),
			},
		},
	}

	reviewer := &fakeAgent{
		name: "reviewer",
		outputs: []agent.AgentOutput{
			{
				AgentName: "reviewer",
				Status:    "success",
				Review: &agent.ReviewResult{
					Approved: false,
					Summary:  "Problemas encontrados",
					Findings: []string{
						"Falta tratamento de erros",
					},
				},
			},
			{
				AgentName: "reviewer",
				Status:    "success",
				Review: &agent.ReviewResult{
					Approved: true,
					Summary:  "Problemas corrigidos",
				},
			},
		},
	}

	orchestrator := NewOrchestrator(planner, developer, reviewer)

	result, err := orchestrator.Run(
		context.Background(),
		domain.Task{Title: "Implementar autenticação"},
	)

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if !result.Approved {
		t.Fatal("expected implementation to be approved")
	}

	if result.Attempts != 2 {
		t.Fatalf("expected 2 attempts, got %d", result.Attempts)
	}

	if developer.calls != 2 {
		t.Fatalf("expected developer to be called twice, got %d", developer.calls)
	}

	if reviewer.calls != 2 {
		t.Fatalf("expected reviewer to be called twice, got %d", reviewer.calls)
	}

	if len(result.History) != 2 {
		t.Fatalf("expected 2 history entries, got %d", len(result.History))
	}

	if len(developer.inputs[1].Files) == 0 {
		t.Fatal("expected previous files to be sent to developer")
	}

	if developer.inputs[1].Review == nil {
		t.Fatal("expected previous review to be sent to developer")
	}
}

func TestOrchestratorStopsAfterMaxAttempts(t *testing.T) {
	planner := &fakeAgent{
		name:    "planner",
		outputs: []agent.AgentOutput{validPlan()},
	}

	developer := &fakeAgent{
		name: "developer",
		outputs: []agent.AgentOutput{
			{AgentName: "developer", Status: "success", Files: generatedFiles()},
			{AgentName: "developer", Status: "success", Files: generatedFiles()},
			{AgentName: "developer", Status: "success", Files: generatedFiles()},
		},
	}

	reviewer := &fakeAgent{
		name: "reviewer",
		outputs: []agent.AgentOutput{
			{
				AgentName: "reviewer",
				Status:    "success",
				Review: &agent.ReviewResult{
					Approved: false,
					Summary:  "Problemas encontrados",
					Findings: []string{"Problema 1"},
				},
			},
			{
				AgentName: "reviewer",
				Status:    "success",
				Review: &agent.ReviewResult{
					Approved: false,
					Summary:  "Problemas encontrados",
					Findings: []string{"Problema 2"},
				},
			},
			{
				AgentName: "reviewer",
				Status:    "success",
				Review: &agent.ReviewResult{
					Approved: false,
					Summary:  "Problemas encontrados",
					Findings: []string{"Problema 3"},
				},
			},
		},
	}

	orchestrator := NewOrchestrator(planner, developer, reviewer)

	result, err := orchestrator.Run(
		context.Background(),
		domain.Task{Title: "Implementar autenticação"},
	)

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if result.Approved {
		t.Fatal("expected implementation not to be approved")
	}

	if result.Attempts != maxAttempts {
		t.Fatalf("expected %d attempts, got %d", maxAttempts, result.Attempts)
	}

	if developer.calls != maxAttempts {
		t.Fatalf("expected developer to be called %d times, got %d", maxAttempts, developer.calls)
	}

	if reviewer.calls != maxAttempts {
		t.Fatalf("expected reviewer to be called %d times, got %d", maxAttempts, reviewer.calls)
	}
}

func TestCompareFiles(t *testing.T) {
	previous := []domain.GeneratedFile{
		{Path: "created.go", Content: "old content"},
		{Path: "removed.go", Content: "to be removed"},
	}

	current := []domain.GeneratedFile{
		{Path: "created.go", Content: "new content"},
		{Path: "new.go", Content: "new file"},
	}

	changes := compareFiles(previous, current)

	if len(changes) != 3 {
		t.Fatalf("expected 3 changes, got %d", len(changes))
	}

	expected := map[string]string{
		"created.go": "modified",
		"new.go":     "created",
		"removed.go": "removed",
	}

	for _, change := range changes {
		status, exists := expected[change.Path]

		if !exists {
			t.Errorf("unexpected file change: %s", change.Path)
			continue
		}

		if change.Status != status {
			t.Errorf(
				"expected status %q for %s, got %q",
				status,
				change.Path,
				change.Status,
			)
		}
	}
}

// -----------------------------------------------------------------------------
// Testes originais de falha
// -----------------------------------------------------------------------------

func TestOrchestratorPlannerError(t *testing.T) {
	expectedErr := errors.New("planner failed")

	planner := &fakeAgent{
		name: "planner",
		err:  expectedErr,
	}

	developer := &fakeAgent{name: "developer"}
	reviewer := &fakeAgent{name: "reviewer"}

	orchestrator := NewOrchestrator(planner, developer, reviewer)

	_, err := orchestrator.Run(
		context.Background(),
		domain.Task{Title: "Test task"},
	)

	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected planner error, got %v", err)
	}

	if developer.calls != 0 {
		t.Fatal("developer should not have been called")
	}

	if reviewer.calls != 0 {
		t.Fatal("reviewer should not have been called")
	}
}

func TestOrchestratorPlannerReturnsNilPlan(t *testing.T) {
	planner := &fakeAgent{
		name: "planner",
		outputs: []agent.AgentOutput{
			{
				AgentName: "planner",
				Status:    "success",
				Content:   "Plano incompleto",
				Plan:      nil,
			},
		},
	}

	developer := &fakeAgent{name: "developer"}
	reviewer := &fakeAgent{name: "reviewer"}

	orchestrator := NewOrchestrator(planner, developer, reviewer)

	_, err := orchestrator.Run(
		context.Background(),
		domain.Task{Title: "Test task"},
	)

	if err == nil {
		t.Fatal("expected error when planner returns nil plan")
	}

	if developer.calls != 0 {
		t.Fatal("developer should not have been called")
	}
}

func TestOrchestratorDeveloperError(t *testing.T) {
	expectedErr := errors.New("developer failed")

	planner := &fakeAgent{
		name:    "planner",
		outputs: []agent.AgentOutput{validPlan()},
	}

	developer := &fakeAgent{
		name: "developer",
		err:  expectedErr,
	}

	reviewer := &fakeAgent{name: "reviewer"}

	orchestrator := NewOrchestrator(planner, developer, reviewer)

	_, err := orchestrator.Run(
		context.Background(),
		domain.Task{Title: "Test task"},
	)

	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected developer error, got %v", err)
	}

	if reviewer.calls != 0 {
		t.Fatal("reviewer should not have been called")
	}
}

func TestOrchestratorDeveloperReturnsNoFiles(t *testing.T) {
	planner := &fakeAgent{
		name:    "planner",
		outputs: []agent.AgentOutput{validPlan()},
	}

	developer := &fakeAgent{
		name: "developer",
		outputs: []agent.AgentOutput{
			{
				AgentName: "developer",
				Status:    "success",
				Files:     nil,
			},
		},
	}

	reviewer := &fakeAgent{name: "reviewer"}

	orchestrator := NewOrchestrator(planner, developer, reviewer)

	_, err := orchestrator.Run(
		context.Background(),
		domain.Task{Title: "Test task"},
	)

	if err == nil {
		t.Fatal("expected error when developer returns no files")
	}

	if reviewer.calls != 0 {
		t.Fatal("reviewer should not have been called")
	}
}

func TestOrchestratorReviewerError(t *testing.T) {
	expectedErr := errors.New("reviewer failed")

	planner := &fakeAgent{
		name:    "planner",
		outputs: []agent.AgentOutput{validPlan()},
	}

	developer := &fakeAgent{
		name: "developer",
		outputs: []agent.AgentOutput{
			{
				AgentName: "developer",
				Status:    "success",
				Files:     generatedFiles(),
			},
		},
	}

	reviewer := &fakeAgent{
		name: "reviewer",
		err:  expectedErr,
	}

	orchestrator := NewOrchestrator(planner, developer, reviewer)

	_, err := orchestrator.Run(
		context.Background(),
		domain.Task{Title: "Test task"},
	)

	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected reviewer error, got %v", err)
	}
}

func TestOrchestratorReviewerReturnsNilReview(t *testing.T) {
	planner := &fakeAgent{
		name:    "planner",
		outputs: []agent.AgentOutput{validPlan()},
	}

	developer := &fakeAgent{
		name: "developer",
		outputs: []agent.AgentOutput{
			{
				AgentName: "developer",
				Status:    "success",
				Files:     generatedFiles(),
			},
		},
	}

	reviewer := &fakeAgent{
		name: "reviewer",
		outputs: []agent.AgentOutput{
			{
				AgentName: "reviewer",
				Status:    "success",
				Review:    nil,
			},
		},
	}

	orchestrator := NewOrchestrator(planner, developer, reviewer)

	_, err := orchestrator.Run(
		context.Background(),
		domain.Task{Title: "Test task"},
	)

	if err == nil {
		t.Fatal("expected error when reviewer returns nil review")
	}
}

func TestOrchestratorCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	planner := &fakeAgent{
		name:    "planner",
		outputs: []agent.AgentOutput{validPlan()},
	}

	developer := &fakeAgent{name: "developer"}
	reviewer := &fakeAgent{name: "reviewer"}

	orchestrator := NewOrchestrator(planner, developer, reviewer)

	_, err := orchestrator.Run(
		ctx,
		domain.Task{Title: "Test task"},
	)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}

	if planner.calls != 0 {
		t.Fatal("planner should not have been called")
	}

	if developer.calls != 0 {
		t.Fatal("developer should not have been called")
	}
}

func TestOrchestratorStopsWhenPlannerCancelsContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	planner := &fakeAgent{
		name:    "planner",
		outputs: []agent.AgentOutput{validPlan()},
		afterExecute: func() {
			cancel()
		},
	}

	developer := &fakeAgent{name: "developer"}
	reviewer := &fakeAgent{name: "reviewer"}

	orchestrator := NewOrchestrator(planner, developer, reviewer)

	_, err := orchestrator.Run(
		ctx,
		domain.Task{Title: "Test task"},
	)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}

	if planner.calls != 1 {
		t.Fatalf("expected planner to be called once, got %d", planner.calls)
	}

	if developer.calls != 0 {
		t.Fatal("developer should not have been called after cancellation")
	}

	if reviewer.calls != 0 {
		t.Fatal("reviewer should not have been called after cancellation")
	}
}

func TestOrchestratorMissingDependency(t *testing.T) {
	planner := &fakeAgent{
		name:    "planner",
		outputs: []agent.AgentOutput{validPlan()},
	}

	developer := &fakeAgent{
		name: "developer",
		outputs: []agent.AgentOutput{
			{
				AgentName: "developer",
				Status:    "success",
				Files:     generatedFiles(),
			},
		},
	}

	orchestrator := NewOrchestrator(planner, developer, nil)

	_, err := orchestrator.Run(
		context.Background(),
		domain.Task{Title: "Test task"},
	)

	if err == nil {
		t.Fatal("expected error when a dependency is missing")
	}

	if planner.calls != 0 {
		t.Fatal("planner should not have been called")
	}
}

// -----------------------------------------------------------------------------
// Testes de integração com TestRunner e Tester
// -----------------------------------------------------------------------------

type fakeTestRunner struct {
	report domain.TestReport
	err    error
	calls  int
}

func (f *fakeTestRunner) Run(
	ctx context.Context,
	workspacePath string,
) (domain.TestReport, error) {
	f.calls++

	if err := ctx.Err(); err != nil {
		return domain.TestReport{}, err
	}

	if f.err != nil {
		return domain.TestReport{}, f.err
	}

	return f.report, nil
}

type fakeWorkspaceFactory struct {
	workspace workspace.Workspace
	err       error
	calls     int
}

func (f *fakeWorkspaceFactory) Create(
	ctx context.Context,
	workflowID string,
) (workspace.Workspace, error) {
	f.calls++

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if f.err != nil {
		return nil, f.err
	}

	return f.workspace, nil
}

type fakeWorkspace struct {
	root string
}

func (f *fakeWorkspace) Root() string {
	return f.root
}

func (f *fakeWorkspace) WriteFiles(
	ctx context.Context,
	files []domain.GeneratedFile,
) error {
	return ctx.Err()
}

func (f *fakeWorkspace) ReplaceFiles(
	ctx context.Context,
	files []domain.GeneratedFile,
) error {
	return ctx.Err()
}

func (f *fakeWorkspace) ReadFile(
	ctx context.Context,
	filePath string,
) (string, error) {
	return "", ctx.Err()
}

func (f *fakeWorkspace) ListFiles(
	ctx context.Context,
) ([]string, error) {
	return nil, ctx.Err()
}

func (f *fakeWorkspace) Cleanup(ctx context.Context) error {
	return ctx.Err()
}

func passedTestReport() domain.TestReport {
	now := time.Now()

	return domain.TestReport{
		StartedAt:  now,
		FinishedAt: now,
		Checks: []domain.CheckResult{
			{
				Name:   "go test",
				Status: domain.CheckPassed,
			},
			{
				Name:   "go vet",
				Status: domain.CheckPassed,
			},
		},
	}
}

func newTestingOrchestrator(
	planner *fakeAgent,
	developer *fakeAgent,
	reviewer *fakeAgent,
	tester *fakeAgent,
	testRunner *fakeTestRunner,
) *Orchestrator {
	factory := &fakeWorkspaceFactory{
		workspace: &fakeWorkspace{
			root: "test-workspace",
		},
	}

	return NewOrchestratorWithTesting(
		planner,
		developer,
		reviewer,
		tester,
		testRunner,
		nil,
		factory,
	)
}

func TestOrchestratorTestingApproved(t *testing.T) {
	planner := &fakeAgent{
		name:    "planner",
		outputs: []agent.AgentOutput{validPlan()},
	}

	developer := &fakeAgent{
		name: "developer",
		outputs: []agent.AgentOutput{
			{
				AgentName: "developer",
				Status:    "success",
				Files:     generatedFiles(),
			},
		},
	}

	reviewer := &fakeAgent{
		name: "reviewer",
		outputs: []agent.AgentOutput{
			{
				AgentName: "reviewer",
				Status:    "success",
				Review: &agent.ReviewResult{
					Approved: true,
					Summary:  "Código aprovado",
				},
			},
		},
	}

	tester := &fakeAgent{
		name: "tester",
		outputs: []agent.AgentOutput{
			{
				AgentName: "tester",
				Status:    "success",
				Test: &agent.TestResult{
					Approved: true,
					Summary:  "Testes aprovados",
				},
			},
		},
	}

	testRunner := &fakeTestRunner{
		report: passedTestReport(),
	}

	orchestrator := newTestingOrchestrator(
		planner,
		developer,
		reviewer,
		tester,
		testRunner,
	)

	result, err := orchestrator.Run(
		context.Background(),
		domain.Task{
			Title: "Implementar autenticação JWT",
		},
	)

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if !result.Approved {
		t.Fatal("expected workflow to be approved")
	}

	if result.Attempts != 1 {
		t.Fatalf("expected 1 attempt, got %d", result.Attempts)
	}

	if result.Test == nil {
		t.Fatal("expected tester result")
	}

	if !result.Test.Approved {
		t.Fatal("expected tester to approve")
	}

	if result.TestReport == nil {
		t.Fatal("expected test report")
	}

	if testRunner.calls != 1 {
		t.Fatalf("expected test runner to be called once, got %d", testRunner.calls)
	}

	if tester.calls != 1 {
		t.Fatalf("expected tester to be called once, got %d", tester.calls)
	}
}

func TestOrchestratorRetriesAfterTesterRejection(t *testing.T) {
	planner := &fakeAgent{
		name:    "planner",
		outputs: []agent.AgentOutput{validPlan()},
	}

	developer := &fakeAgent{
		name: "developer",
		outputs: []agent.AgentOutput{
			{
				AgentName: "developer",
				Status:    "success",
				Files:     generatedFiles(),
			},
			{
				AgentName: "developer",
				Status:    "success",
				Files:     generatedFiles(),
			},
		},
	}

	reviewer := &fakeAgent{
		name: "reviewer",
		outputs: []agent.AgentOutput{
			{
				AgentName: "reviewer",
				Status:    "success",
				Review: &agent.ReviewResult{
					Approved: true,
					Summary:  "Código aprovado",
				},
			},
			{
				AgentName: "reviewer",
				Status:    "success",
				Review: &agent.ReviewResult{
					Approved: true,
					Summary:  "Código aprovado após correções",
				},
			},
		},
	}

	tester := &fakeAgent{
		name: "tester",
		outputs: []agent.AgentOutput{
			{
				AgentName: "tester",
				Status:    "success",
				Test: &agent.TestResult{
					Approved: false,
					Summary:  "Problemas encontrados",
					Findings: []string{
						"Falta cobertura de testes para entradas inválidas",
					},
				},
			},
			{
				AgentName: "tester",
				Status:    "success",
				Test: &agent.TestResult{
					Approved: true,
					Summary:  "Validação concluída",
				},
			},
		},
	}

	testRunner := &fakeTestRunner{
		report: passedTestReport(),
	}

	orchestrator := newTestingOrchestrator(
		planner,
		developer,
		reviewer,
		tester,
		testRunner,
	)

	result, err := orchestrator.Run(
		context.Background(),
		domain.Task{
			Title: "Implementar autenticação JWT",
		},
	)

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if !result.Approved {
		t.Fatal("expected workflow to be approved")
	}

	if result.Attempts != 2 {
		t.Fatalf("expected 2 attempts, got %d", result.Attempts)
	}

	if developer.calls != 2 {
		t.Fatalf("expected developer to be called twice, got %d", developer.calls)
	}

	if tester.calls != 2 {
		t.Fatalf("expected tester to be called twice, got %d", tester.calls)
	}

	if testRunner.calls != 2 {
		t.Fatalf("expected test runner to be called twice, got %d", testRunner.calls)
	}

	if developer.inputs[1].Test == nil {
		t.Fatal("expected previous tester result to be sent to developer")
	}

	if developer.inputs[1].TestReport == nil {
		t.Fatal("expected previous test report to be sent to developer")
	}
}

func TestOrchestratorDoesNotRunTestsWhenReviewerRejects(t *testing.T) {
	planner := &fakeAgent{
		name:    "planner",
		outputs: []agent.AgentOutput{validPlan()},
	}

	developer := &fakeAgent{
		name: "developer",
		outputs: []agent.AgentOutput{
			{
				AgentName: "developer",
				Status:    "success",
				Files:     generatedFiles(),
			},
			{
				AgentName: "developer",
				Status:    "success",
				Files:     generatedFiles(),
			},
		},
	}

	reviewer := &fakeAgent{
		name: "reviewer",
		outputs: []agent.AgentOutput{
			{
				AgentName: "reviewer",
				Status:    "success",
				Review: &agent.ReviewResult{
					Approved: false,
					Summary:  "Problemas encontrados",
					Findings: []string{"Código incompleto"},
				},
			},
			{
				AgentName: "reviewer",
				Status:    "success",
				Review: &agent.ReviewResult{
					Approved: true,
					Summary:  "Código aprovado",
				},
			},
		},
	}

	tester := &fakeAgent{
		name: "tester",
		outputs: []agent.AgentOutput{
			{
				AgentName: "tester",
				Status:    "success",
				Test: &agent.TestResult{
					Approved: true,
					Summary:  "Testes aprovados",
				},
			},
		},
	}

	testRunner := &fakeTestRunner{
		report: passedTestReport(),
	}

	orchestrator := newTestingOrchestrator(
		planner,
		developer,
		reviewer,
		tester,
		testRunner,
	)

	_, err := orchestrator.Run(
		context.Background(),
		domain.Task{
			Title: "Implementar autenticação",
		},
	)

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if testRunner.calls != 1 {
		t.Fatalf("expected tests to run only after reviewer approval, got %d calls", testRunner.calls)
	}

	if tester.calls != 1 {
		t.Fatalf("expected tester to be called only once, got %d calls", tester.calls)
	}
}

func TestOrchestratorTestingRequiresWorkspace(t *testing.T) {
	planner := &fakeAgent{
		name:    "planner",
		outputs: []agent.AgentOutput{validPlan()},
	}

	developer := &fakeAgent{name: "developer"}
	reviewer := &fakeAgent{name: "reviewer"}
	tester := &fakeAgent{name: "tester"}

	testRunner := &fakeTestRunner{
		report: passedTestReport(),
	}

	orchestrator := NewOrchestratorWithTesting(
		planner,
		developer,
		reviewer,
		tester,
		testRunner,
		nil,
		nil,
	)

	_, err := orchestrator.Run(
		context.Background(),
		domain.Task{
			Title: "Implementar autenticação",
		},
	)

	if err == nil {
		t.Fatal("expected error when workspace factory is missing")
	}

	if planner.calls != 0 {
		t.Fatal("planner should not have been called")
	}
}
