package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/marcosx3/codeforge/internal/agent"
	"github.com/marcosx3/codeforge/internal/domain"
	"github.com/marcosx3/codeforge/internal/llm"
	"github.com/marcosx3/codeforge/internal/orchestrator"
	"github.com/marcosx3/codeforge/internal/runner"
	"github.com/marcosx3/codeforge/internal/workspace"
)

func main() {
	model := os.Getenv("OLLAMA_MODEL")

	if model == "" {
		model = "qwen2.5-coder:3b"
	}

	log.Printf("Modelo LLM: %s", model)

	// Cliente responsável pela comunicação com o Ollama.
	client := llm.NewOllamaClient(model)

	// Agentes do sistema.
	planner := agent.NewPlannerAgent(client)
	developer := agent.NewDeveloperAgent(client)
	reviewer := agent.NewReviewerAgent(client)
	tester := agent.NewTesterAgent(client)

	// Factory responsável por criar workspaces.
	workspaceFactory, err := workspace.NewLocalWorkspaceFactory(
		"./workspaces",
	)
	if err != nil {
		log.Fatalf("Erro ao criar workspace factory: %v", err)
	}

	// TestRunner concreto.
	testRunner := runner.NewLocalTestRunner(
		runner.LocalRunnerConfig{
			Timeout:      2 * time.Minute,
			EnableGoTest: false,
		},
	)

	// Orchestrator com Reviewer, TestRunner e Tester habilitados.
	flow := orchestrator.NewOrchestratorWithTesting(
		planner,
		developer,
		reviewer,
		tester,
		testRunner,
		log.Default(),
		workspaceFactory,
	)

	// Tarefa de exemplo.
	task := domain.Task{
		Title: "Implementar autenticação JWT",
		Description: `
Implementar autenticação JWT em uma API Go.

Requisitos:
- Criar middleware de autenticação.
- Validar tokens JWT.
- Proteger rotas privadas.
- Retornar HTTP 401 para tokens inválidos.
- Criar testes para os cenários principais.
`,
		Status:    domain.TaskPending,
		CreatedAt: time.Now().UTC(),
	}

	// Timeout máximo do workflow.
	ctx, cancel := context.WithTimeout(
		context.Background(),
		10*time.Minute,
	)
	defer cancel()

	fmt.Println()
	fmt.Println("================================")
	fmt.Println("          CODEFORGE")
	fmt.Println("================================")
	fmt.Println()

	result, err := flow.Run(ctx, task)
	if err != nil {
		log.Printf("Erro durante o workflow: %v", err)
	}

	fmt.Println()
	fmt.Println("========== RESULTADO ==========")

	fmt.Printf("Workflow ID: %s\n", result.Workflow.ID)
	fmt.Printf("Status: %s\n", result.Workflow.Status)
	fmt.Printf("Tentativas: %d\n", result.Attempts)
	fmt.Printf("Aprovado pelo Reviewer: %t\n", result.Approved)

	if result.Test != nil {
		fmt.Printf("Aprovado pelo Tester: %t\n", result.Test.Approved)
		fmt.Printf("Resumo do Tester: %s\n", result.Test.Summary)

		if len(result.Test.Findings) > 0 {
			fmt.Println("\nProblemas identificados pelo Tester:")

			for _, finding := range result.Test.Findings {
				fmt.Printf("- %s\n", finding)
			}
		}
	}

	if result.WorkspacePath != "" {
		fmt.Printf("\nWorkspace: %s\n", result.WorkspacePath)
	}

	if result.Plan != nil {
		fmt.Printf("\nPlano: %s\n", result.Plan.Summary)
	}

	if result.Review != nil {
		fmt.Printf("\nResumo da revisão: %s\n", result.Review.Summary)

		if len(result.Review.Findings) > 0 {
			fmt.Println("\nProblemas encontrados pelo Reviewer:")

			for _, finding := range result.Review.Findings {
				fmt.Printf("- %s\n", finding)
			}
		}
	}

	// Resultado das verificações automatizadas.
	if result.TestReport != nil {
		fmt.Println("\n========== TEST REPORT ==========")

		for _, check := range result.TestReport.Checks {
			fmt.Printf(
				"\nVerificação: %s\nStatus: %s\nDuração: %s\n",
				check.Name,
				check.Status,
				check.Duration,
			)

			if check.Error != "" {
				fmt.Printf("Erro: %s\n", check.Error)
			}

			if check.Output != "" {
				fmt.Printf("Saída:\n%s\n", check.Output)
			}
		}

		fmt.Printf(
			"\nTodas as verificações passaram: %t\n",
			result.TestReport.AllPassed(),
		)
	}

	fmt.Printf("\nArquivos gerados: %d\n", len(result.Files))

	for _, file := range result.Files {
		fmt.Printf("- %s\n", file.Path)
	}

	// Histórico das tentativas.
	if len(result.History) > 0 {
		fmt.Println("\n========== HISTÓRICO ==========")

		for _, attempt := range result.History {
			fmt.Printf(
				"\nTentativa %d | Aprovada: %t | Arquivos: %d\n",
				attempt.Number,
				attempt.Approved,
				attempt.FilesCount,
			)

			fmt.Printf(
				"Reviewer aprovado: %t | Tester aprovado: %t\n",
				attempt.ReviewApproved,
				attempt.TestApproved,
			)

			for _, change := range attempt.Changes {
				fmt.Printf(
					"  [%s] %s\n",
					change.Status,
					change.Path,
				)
			}

			for _, finding := range attempt.TestFindings {
				fmt.Printf("  [TESTER] %s\n", finding)
			}
		}
	}

	// Resultado final.
	switch result.Workflow.Status {
	case domain.WorkflowAwaitingApproval:
		fmt.Println("\nImplementação aguardando aprovação humana.")

	case domain.WorkflowCompleted:
		fmt.Println("\nWorkflow concluído.")

	case domain.WorkflowFailed:
		fmt.Println("\nWorkflow encerrado sem aprovação.")

	case domain.WorkflowCanceled:
		fmt.Println("\nWorkflow cancelado.")
	}
}
