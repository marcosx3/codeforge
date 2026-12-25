package orchestrator

import (
	"context"
	"testing"

	"github.com/marcosx3/codeforge/internal/agent"
	"github.com/marcosx3/codeforge/internal/domain"
)

func TestWorkflowCreatedWithPendingStatus(t *testing.T) {
	task := domain.Task{
		Title: "Implementar autenticação JWT",
	}

	workflow, err := domain.NewWorkflow(task)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if workflow.ID == "" {
		t.Fatal("expected workflow ID")
	}

	if workflow.Status != domain.WorkflowPending {
		t.Fatalf(
			"expected pending status, got %s",
			workflow.Status,
		)
	}

	if workflow.CreatedAt.IsZero() {
		t.Fatal("expected creation timestamp")
	}

	if workflow.UpdatedAt.IsZero() {
		t.Fatal("expected update timestamp")
	}

	if workflow.Task.Status != domain.TaskPending {
		t.Fatalf(
			"expected task pending status, got %s",
			workflow.Task.Status,
		)
	}
}

func TestWorkflowGeneratesUniqueIDs(t *testing.T) {
	first, err := domain.NewWorkflow(domain.Task{
		Title: "First task",
	})
	if err != nil {
		t.Fatalf("failed to create first workflow: %v", err)
	}

	second, err := domain.NewWorkflow(domain.Task{
		Title: "Second task",
	})
	if err != nil {
		t.Fatalf("failed to create second workflow: %v", err)
	}

	if first.ID == second.ID {
		t.Fatal("expected different workflow IDs")
	}
}

func TestWorkflowSetStatusUpdatesTimestamp(t *testing.T) {
	workflow, err := domain.NewWorkflow(domain.Task{
		Title: "Test task",
	})
	if err != nil {
		t.Fatalf("failed to create workflow: %v", err)
	}

	workflow.SetStatus(domain.WorkflowPlanning)

	if workflow.Status != domain.WorkflowPlanning {
		t.Fatalf(
			"expected planning status, got %s",
			workflow.Status,
		)
	}

	if workflow.UpdatedAt.Before(workflow.CreatedAt) {
		t.Fatal("updated timestamp cannot be before creation timestamp")
	}
}

func TestOrchestratorReturnsWorkflowAwaitingApproval(t *testing.T) {
	orchestrator := newSuccessfulOrchestrator()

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
		t.Fatal("expected implementation to be approved")
	}

	if result.Workflow.ID == "" {
		t.Fatal("expected workflow ID")
	}

	if result.Workflow.Status != domain.WorkflowAwaitingApproval {
		t.Fatalf(
			"expected awaiting_approval status, got %s",
			result.Workflow.Status,
		)
	}

	if result.Workflow.Attempts != 1 {
		t.Fatalf(
			"expected 1 workflow attempt, got %d",
			result.Workflow.Attempts,
		)
	}

	if result.Workflow.Task.Status != domain.TaskRunning {
		t.Fatalf(
			"expected task running status, got %s",
			result.Workflow.Task.Status,
		)
	}
}

func TestOrchestratorWorkflowFailsAfterMaxAttempts(t *testing.T) {
	planner := &fakeAgent{
		name:    "planner",
		outputs: []agent.AgentOutput{validPlan()},
	}

	developer := &fakeAgent{
		name: "developer",
		outputs: []agent.AgentOutput{
			{AgentName: "developer", Files: generatedFiles()},
			{AgentName: "developer", Files: generatedFiles()},
			{AgentName: "developer", Files: generatedFiles()},
		},
	}

	reviewer := &fakeAgent{
		name: "reviewer",
		outputs: []agent.AgentOutput{
			{
				AgentName: "reviewer",
				Review: &agent.ReviewResult{
					Approved: false,
					Summary:  "Problemas encontrados",
					Findings: []string{"Problema 1"},
				},
			},
			{
				AgentName: "reviewer",
				Review: &agent.ReviewResult{
					Approved: false,
					Summary:  "Problemas encontrados",
					Findings: []string{"Problema 2"},
				},
			},
			{
				AgentName: "reviewer",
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
		domain.Task{
			Title: "Implementar autenticação JWT",
		},
	)

	if err != nil {
		t.Fatalf("expected no operational error, got %v", err)
	}

	if result.Workflow.Status != domain.WorkflowFailed {
		t.Fatalf(
			"expected failed status, got %s",
			result.Workflow.Status,
		)
	}

	if result.Workflow.Task.Status != domain.TaskFailed {
		t.Fatalf(
			"expected task failed status, got %s",
			result.Workflow.Task.Status,
		)
	}

	if result.Workflow.Attempts != maxAttempts {
		t.Fatalf(
			"expected %d workflow attempts, got %d",
			maxAttempts,
			result.Workflow.Attempts,
		)
	}
}

func TestOrchestratorWorkflowCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	orchestrator := newSuccessfulOrchestrator()

	result, err := orchestrator.Run(
		ctx,
		domain.Task{
			Title: "Test cancellation",
		},
	)

	if err == nil {
		t.Fatal("expected cancellation error")
	}

	if result.Workflow.Status != domain.WorkflowCanceled {
		t.Fatalf(
			"expected canceled status, got %s",
			result.Workflow.Status,
		)
	}

	if result.Workflow.Task.Status != domain.TaskFailed {
		t.Fatalf(
			"expected task failed status, got %s",
			result.Workflow.Task.Status,
		)
	}
}
