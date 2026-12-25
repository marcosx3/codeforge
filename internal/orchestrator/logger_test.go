package orchestrator

import (
	"bytes"
	"context"
	"log"
	"strings"
	"testing"

	"github.com/marcosx3/codeforge/internal/agent"
	"github.com/marcosx3/codeforge/internal/domain"
)

func TestOrchestratorWritesLogs(t *testing.T) {
	var buffer bytes.Buffer

	logger := log.New(&buffer, "[TEST] ", 0)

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

	orchestrator := NewOrchestratorWithLogger(
		planner,
		developer,
		reviewer,
		logger,
	)

	result, err := orchestrator.Run(
		context.Background(),
		domain.Task{
			Title: "Testar logger",
		},
	)

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if !result.Approved {
		t.Fatal("expected implementation to be approved")
	}

	output := buffer.String()

	expectedMessages := []string{
		"Workflow iniciado",
		"PLANNING",
		"DEVELOPING",
		"REVIEWING",
		"Arquivos gerados",
		"aguardando aprovação humana",
	}

	for _, message := range expectedMessages {
		if !strings.Contains(output, message) {
			t.Errorf(
				"expected log to contain %q, got:\n%s",
				message,
				output,
			)
		}
	}
}

func TestOrchestratorWithNilLogger(t *testing.T) {
	orchestrator := NewOrchestratorWithLogger(
		&fakeAgent{name: "planner"},
		&fakeAgent{name: "developer"},
		&fakeAgent{name: "reviewer"},
		nil,
	)

	if orchestrator.logger == nil {
		t.Fatal("expected default logger to be configured")
	}
}
