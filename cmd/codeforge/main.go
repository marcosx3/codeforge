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
	"github.com/marcosx3/codeforge/internal/workspace"
)

func main() {
	model := os.Getenv("OLLAMA_MODEL")

	if model == "" {
		model = "qwen2.5-coder:3b"
	}

	log.Printf("Modelo LLM: %s", model)

	// Cliente LLM.
	client := llm.NewOllamaClient(model)

	// Agentes.
	planner := agent.NewPlannerAgent(client)
	developer := agent.NewDeveloperAgent(client)
	reviewer := agent.NewReviewerAgent(client)

	// Factory responsável por criar workspaces.
	workspaceFactory, err := workspace.NewLocalWorkspaceFactory(
		"./workspaces",
	)
	if err != nil {
		log.Fatalf("Erro ao criar workspace factory: %v", err)
	}

	// Orchestrator com Workspace habilitado.
	flow := orchestrator.NewOrchestratorWithWorkspace(
		planner,
		developer,
		reviewer,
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

	if result.WorkspacePath != "" {
		fmt.Printf("Workspace: %s\n", result.WorkspacePath)
	}

	if result.Plan != nil {
		fmt.Printf("\nPlano: %s\n", result.Plan.Summary)
	}

	if result.Review != nil {
		fmt.Printf("\nResumo da revisão: %s\n", result.Review.Summary)

		if len(result.Review.Findings) > 0 {
			fmt.Println("\nProblemas encontrados:")

			for _, finding := range result.Review.Findings {
				fmt.Printf("- %s\n", finding)
			}
		}
	}

	fmt.Printf("\nArquivos gerados: %d\n", len(result.Files))

	for _, file := range result.Files {
		fmt.Printf("- %s\n", file.Path)
	}

	if len(result.History) > 0 {
		fmt.Println("\n========== HISTÓRICO ==========")

		for _, attempt := range result.History {
			fmt.Printf(
				"\nTentativa %d | Aprovada: %t | Arquivos: %d\n",
				attempt.Number,
				attempt.Approved,
				attempt.FilesCount,
			)

			for _, change := range attempt.Changes {
				fmt.Printf(
					"  [%s] %s\n",
					change.Status,
					change.Path,
				)
			}
		}
	}

	if result.Workflow.Status == domain.WorkflowAwaitingApproval {
		fmt.Println("\nA implementação está aguardando aprovação humana.")
	}
}
