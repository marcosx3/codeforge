package agent

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/marcosx3/codeforge/internal/domain"
)

// testerMockLLMClient simula o cliente de linguagem.
type testerMockLLMClient struct {
	response string
	err      error
}

func (m *testerMockLLMClient) Generate(
	ctx context.Context,
	instructions string,
	input string,
) (string, error) {
	return m.response, m.err
}

func newTesterInput() AgentInput {
	return AgentInput{
		Task: domain.Task{
			Title:       "Implementar autenticação JWT",
			Description: "Adicionar autenticação JWT à API",
		},
		Plan: &domain.ImplementationPlan{
			Summary: "Implementar autenticação JWT",
			Steps: []domain.PlanStep{
				{
					Title:       "Criar middleware",
					Description: "Implementar validação do token",
					Order:       1,
				},
			},
		},
		TestReport: &domain.TestReport{
			StartedAt:  time.Now(),
			FinishedAt: time.Now(),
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
		},
	}
}

func TestTesterAgentApproved(t *testing.T) {
	client := &testerMockLLMClient{
		response: `{
			"approved": true,
			"summary": "Todas as verificações foram aprovadas.",
			"findings": []
		}`,
	}

	tester := NewTesterAgent(client)

	output, err := tester.Execute(context.Background(), newTesterInput())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if output.Test == nil {
		t.Fatal("expected test result")
	}

	if !output.Test.Approved {
		t.Fatal("expected implementation to be approved")
	}

	if output.AgentName != "Tester" {
		t.Errorf("expected agent name Tester, got %s", output.AgentName)
	}
}

func TestTesterAgentRejectsFailedReport(t *testing.T) {
	input := newTesterInput()

	input.TestReport.Checks[0].Status = domain.CheckFailed

	client := &testerMockLLMClient{
		response: `{
			"approved": false,
			"summary": "Uma verificação falhou.",
			"findings": [
				"A execução de go test apresentou falhas."
			]
		}`,
	}

	tester := NewTesterAgent(client)

	output, err := tester.Execute(context.Background(), input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if output.Test.Approved {
		t.Fatal("expected implementation to be rejected")
	}

	if len(output.Test.Findings) == 0 {
		t.Fatal("expected at least one finding")
	}
}

func TestTesterAgentCannotApproveFailedReport(t *testing.T) {
	input := newTesterInput()

	input.TestReport.Checks[0].Status = domain.CheckFailed

	// Simula a IA aprovando incorretamente a implementação.
	client := &testerMockLLMClient{
		response: `{
			"approved": true,
			"summary": "A implementação parece correta.",
			"findings": []
		}`,
	}

	tester := NewTesterAgent(client)

	output, err := tester.Execute(context.Background(), input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if output.Test.Approved {
		t.Fatal("tester must not approve a report containing failures")
	}

	if len(output.Test.Findings) == 0 {
		t.Fatal("expected a finding explaining the rejection")
	}
}

func TestTesterAgentRejectsSkippedChecks(t *testing.T) {
	input := newTesterInput()

	input.TestReport.Checks[0].Status = domain.CheckSkipped

	client := &testerMockLLMClient{
		response: `{
			"approved": true,
			"summary": "A implementação parece correta.",
			"findings": []
		}`,
	}

	tester := NewTesterAgent(client)

	output, err := tester.Execute(context.Background(), input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if output.Test.Approved {
		t.Fatal("tester must not approve a report containing skipped checks")
	}
}

func TestTesterAgentRejectsInvalidJSON(t *testing.T) {
	client := &testerMockLLMClient{
		response: "Esta não é uma resposta JSON válida.",
	}

	tester := NewTesterAgent(client)

	_, err := tester.Execute(context.Background(), newTesterInput())
	if err == nil {
		t.Fatal("expected error for invalid JSON")
	}

	if !strings.Contains(err.Error(), "invalid JSON") {
		t.Errorf("expected invalid JSON error, got: %v", err)
	}
}

func TestTesterAgentRequiresPlan(t *testing.T) {
	input := newTesterInput()
	input.Plan = nil

	client := &testerMockLLMClient{}
	tester := NewTesterAgent(client)

	_, err := tester.Execute(context.Background(), input)
	if err == nil {
		t.Fatal("expected error when plan is missing")
	}
}

func TestTesterAgentRequiresReport(t *testing.T) {
	input := newTesterInput()
	input.TestReport = nil

	client := &testerMockLLMClient{}
	tester := NewTesterAgent(client)

	_, err := tester.Execute(context.Background(), input)
	if err == nil {
		t.Fatal("expected error when report is missing")
	}
}

func TestTesterAgentRejectsEmptyReport(t *testing.T) {
	input := newTesterInput()
	input.TestReport.Checks = nil

	client := &testerMockLLMClient{}
	tester := NewTesterAgent(client)

	_, err := tester.Execute(context.Background(), input)
	if err == nil {
		t.Fatal("expected error when report is empty")
	}
}

func TestTesterAgentHandlesLLMError(t *testing.T) {
	client := &testerMockLLMClient{
		err: errors.New("Ollama unavailable"),
	}

	tester := NewTesterAgent(client)

	_, err := tester.Execute(context.Background(), newTesterInput())
	if err == nil {
		t.Fatal("expected error from LLM client")
	}

	if !strings.Contains(err.Error(), "tester generation failed") {
		t.Errorf("unexpected error: %v", err)
	}
}
