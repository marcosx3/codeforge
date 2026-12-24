package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/marcosx3/codeforge/internal/domain"
	"github.com/marcosx3/codeforge/internal/llm"
)

type PlannerAgent struct {
	client llm.Client
}

func NewPlannerAgent(client llm.Client) *PlannerAgent {
	return &PlannerAgent{
		client: client,
	}
}

func (p *PlannerAgent) Name() string {
	return "Planner"
}

func (p *PlannerAgent) Execute(
	ctx context.Context,
	input AgentInput,
) (AgentOutput, error) {

	instructions := `
	Você é um agente Planner de um sistema chamado CodeForge.

	Sua única tarefa é criar um plano de implementação.

	IMPORTANTE:
	Sua resposta DEVE conter exatamente estes campos JSON:
	- summary: string
	- steps: array de objetos
	- files_to_inspect: array de strings
	- risks: array de strings

	Cada objeto de steps DEVE conter:
	- title: string
	- description: string
	- order: integer

	REGRAS:
	- Não use campos em português.
	- Não altere os nomes dos campos.
	- Não adicione campos diferentes.
	- Não implemente código.
	- Não invente arquivos existentes.
	- Se não conhecer os arquivos do projeto, use uma lista vazia.
	- Retorne somente JSON válido.
	- Não utilize Markdown.

	EXEMPLO OBRIGATÓRIO DO FORMATO:

	{
  "summary": "Implementar autenticação JWT",
  "steps": [
    {
      "title": "Criar middleware",
      "description": "Implementar middleware de autenticação",
      "order": 1
    }
  ],
  "files_to_inspect": [],
  "risks": [
    "Chave secreta mal configurada"
  ]
	}
	`

	taskDescription := fmt.Sprintf(
		"Título: %s\nDescrição: %s",
		input.Task.Title,
		input.Task.Description,
	)

	response, err := p.client.Generate(
		ctx,
		instructions,
		taskDescription,
	)
	if err != nil {
		return AgentOutput{}, fmt.Errorf(
			"planner failed to generate plan: %w",
			err,
		)
	}

	rawJSON := extractJSON(response)

	var plan domain.ImplementationPlan

	if err := json.Unmarshal([]byte(rawJSON), &plan); err != nil {
		return AgentOutput{}, fmt.Errorf(
			"planner returned invalid JSON: %w (response: %q)",
			err,
			response,
		)
	}

	if strings.TrimSpace(plan.Summary) == "" {
		return AgentOutput{}, fmt.Errorf(
			"planner returned an empty summary",
		)
	}

	if len(plan.Steps) == 0 {
		return AgentOutput{}, fmt.Errorf(
			"planner returned no implementation steps",
		)
	}

	return AgentOutput{
		AgentName: p.Name(),
		Content:   plan.Summary,
		Status:    "success",
		Plan:      &plan,
	}, nil
}

func extractJSON(raw string) string {
	s := strings.TrimSpace(raw)

	if strings.HasPrefix(s, "```") {
		if idx := strings.Index(s, "\n"); idx != -1 {
			s = s[idx+1:]
		}
		if end := strings.LastIndex(s, "```"); end != -1 {
			s = s[:end]
		}
		s = strings.TrimSpace(s)
	}

	start := strings.Index(s, "{")
	end := strings.LastIndex(s, "}")
	if start != -1 && end != -1 && end >= start {
		return s[start : end+1]
	}

	return s
}
