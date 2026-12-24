package main

import (
	"context"
	"encoding/json"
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

	llmClient := llm.NewOllamaClient(model)

	planner := agent.NewPlannerAgent(llmClient)

	_ = orchestrator.NewOrchestrator(planner)

	task := domain.Task{
		ID:          "task-001",
		Title:       "Implementar autenticação JWT",
		Description: "Adicionar autenticação JWT na API Go, incluindo middleware, validação de tokens e testes.",
		Status:      domain.TaskPending,
		CreatedAt:   time.Now(),
	}

	ctx, cancel := context.WithTimeout(
		context.Background(),
		2*time.Minute,
	)
	defer cancel()

	input := agent.AgentInput{
		Task: task,
	}

	output, err := planner.Execute(ctx, input)
	if err != nil {
		log.Fatal(err)
	}

	result, err := json.MarshalIndent(
		output.Plan,
		"",
		"  ",
	)
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println("CodeForge - Planner")
	fmt.Println(string(result))
}
