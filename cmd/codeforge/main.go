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
)

func main() {
	model := os.Getenv("OLLAMA_MODEL")
	if model == "" {
		model = "qwen2.5-coder:3b"
	}

	client := llm.NewOllamaClient(model)

	// Inicializa os agentes
	planner := agent.NewPlannerAgent(client)
	developer := agent.NewDeveloperAgent(client)
	reviewer := agent.NewReviewerAgent(client)

	// Inicializa o orquestrador
	flow := orchestrator.NewOrchestrator(
		planner,
		developer,
		reviewer,
	)

	task := domain.Task{
		ID:          "task-001",
		Title:       "Implementar autenticação JWT",
		Description: "Criar autenticação JWT em uma API Go, incluindo geração e validação de tokens e testes.",
		Status:      domain.TaskPending,
		CreatedAt:   time.Now(),
	}

	ctx, cancel := context.WithTimeout(
		context.Background(),
		10*time.Minute,
	)
	defer cancel()

	fmt.Println("========== CODEFORGE ==========")
	fmt.Println("Iniciando workflow...")

	result, err := flow.Run(ctx, task)
	if err != nil {
		log.Fatalf("Workflow failed: %v", err)
	}

	fmt.Println("\n========== RESULTADO ==========")
	fmt.Printf("Tentativas: %d\n", result.Attempts)
	fmt.Printf("Aprovado: %t\n", result.Approved)

	if result.Review != nil {
		fmt.Printf("\nResumo da revisão: %s\n", result.Review.Summary)

		if len(result.Review.Findings) > 0 {
			fmt.Println("\nProblemas encontrados:")
			for _, finding := range result.Review.Findings {
				fmt.Printf("- %s\n", finding)
			}
		}
	}

	fmt.Println("\nArquivos gerados:")
	for _, file := range result.Files {
		fmt.Printf("- %s\n", file.Path)
	}
}
