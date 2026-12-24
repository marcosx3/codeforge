package agent

import (
	"context"
	"encoding/json"
	"fmt"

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
	task domain.Task,
) (AgentOutput, error) {

	instructions := `
Você é um arquiteto de software experiente.

Sua responsabilidade é analisar requisitos e criar planos
de implementação para projetos de software.

Analise a tarefa recebida e produza um plano objetivo.

Regras:
- Não implemente o código.
- Divida o trabalho em etapas pequenas.
- Considere arquitetura e boas práticas.
- Identifique arquivos que precisam ser inspecionados.
- Identifique possíveis riscos técnicos.
- Não invente arquivos existentes.
- Se não conhecer a estrutura do projeto, deixe isso claro.

Retorne exclusivamente um JSON válido com esta estrutura:

{
  "summary": "Resumo da implementação",
  "steps": [
    {
      "title": "Título",
      "description": "Descrição",
      "order": 1
    }
  ],
  "files_to_inspect": [],
  "risks": []
}
`

	input := fmt.Sprintf(
		"Título: %s\nDescrição: %s",
		task.Title,
		task.Description,
	)

	response, err := p.client.Generate(
		ctx,
		instructions,
		input,
	)
	if err != nil {
		return AgentOutput{}, fmt.Errorf(
			"planner failed to generate plan: %w",
			err,
		)
	}

	var plan domain.ImplementationPlan

	if err := json.Unmarshal(
		[]byte(response),
		&plan,
	); err != nil {
		return AgentOutput{}, fmt.Errorf(
			"planner returned invalid JSON: %w",
			err,
		)
	}

	if plan.Summary == "" || len(plan.Steps) == 0 {
		return AgentOutput{}, fmt.Errorf(
			"planner returned an incomplete plan",
		)
	}

	return AgentOutput{
		AgentName: p.Name(),
		Content:   plan.Summary,
		Status:    "success",
		Plan:      &plan,
	}, nil
}
