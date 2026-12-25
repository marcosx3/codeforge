package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/marcosx3/codeforge/internal/agent"
	"github.com/marcosx3/codeforge/internal/domain"
	"github.com/marcosx3/codeforge/internal/llm"
	"github.com/marcosx3/codeforge/internal/orchestrator"
)

func main() {
	// 1. Configuração do modelo
	model := os.Getenv("OLLAMA_MODEL")

	if model == "" {
		model = "qwen2.5-coder:3b"
	}

	// 2. Inicialização do cliente LLM
	client := llm.NewOllamaClient(model)

	// 3. Inicialização dos agentes
	planner := agent.NewPlannerAgent(client)
	developer := agent.NewDeveloperAgent(client)
	reviewer := agent.NewReviewerAgent(client)

	// 4. Inicialização do Orchestrator
	flow := orchestrator.NewOrchestrator(
		planner,
		developer,
		reviewer,
	)

	// 5. Definição da tarefa
	task := domain.Task{
		ID:          "task-001",
		Title:       "Implementar autenticação JWT",
		Description: "Criar autenticação JWT em uma API Go, incluindo geração e validação de tokens e testes.",
		Status:      domain.TaskPending,
		CreatedAt:   time.Now(),
	}

	// 6. Contexto com timeout
	ctx, cancel := context.WithTimeout(
		context.Background(),
		10*time.Minute,
	)
	defer cancel()

	// 7. Apresentação inicial
	printHeader("CODEFORGE")

	fmt.Println("Modelo:", model)
	fmt.Println("Tarefa:", task.Title)
	fmt.Println("\nIniciando workflow...")

	// 8. Execução do workflow
	result, err := flow.Run(ctx, task)
	if err != nil {
		log.Fatalf("Workflow failed: %v", err)
	}

	// 9. Resultado final
	printHeader("RESULTADO FINAL")

	fmt.Printf("Tentativas: %d\n", result.Attempts)
	fmt.Printf("Aprovado: %t\n", result.Approved)

	if result.Approved {
		fmt.Println("Status: Aprovado")
	} else {
		fmt.Println("Status: Necessita revisão humana")
	}

	// 10. Histórico das tentativas
	printHeader("HISTÓRICO DO WORKFLOW")

	for _, attempt := range result.History {
		fmt.Printf(
			"\n========== TENTATIVA %d/3 ==========\n",
			attempt.Number,
		)

		fmt.Printf("Arquivos gerados: %d\n", attempt.FilesCount)
		fmt.Printf("Aprovado: %t\n", attempt.Approved)

		fmt.Println("\nResumo:")
		fmt.Println(attempt.Summary)

		// Problemas encontrados
		if len(attempt.Findings) > 0 {
			fmt.Println("\nProblemas encontrados:")

			for _, finding := range attempt.Findings {
				fmt.Printf("- %s\n", finding)
			}
		} else {
			fmt.Println("\nNenhum problema reportado.")
		}

		// Alterações nos arquivos
		fmt.Println("\nAlterações nos arquivos:")

		if len(attempt.Changes) == 0 {
			fmt.Println("Nenhuma alteração registrada.")
		}

		for _, change := range attempt.Changes {
			fmt.Printf(
				"[%s] %s\n",
				strings.ToUpper(change.Status),
				change.Path,
			)
		}
	}

	// 11. Arquivos da última implementação
	printHeader("ARQUIVOS FINAIS")

	for _, file := range result.Files {
		fmt.Printf("- %s\n", file.Path)
	}

	fmt.Println("\nWorkflow finalizado.")
}

func printHeader(title string) {
	fmt.Println("\n===================================")
	fmt.Printf("          %s\n", title)
	fmt.Println("===================================")
}
