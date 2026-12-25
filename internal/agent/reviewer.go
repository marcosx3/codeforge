package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/marcosx3/codeforge/internal/llm"
)

type ReviewerAgent struct {
	client llm.Client
}

func NewReviewerAgent(client llm.Client) *ReviewerAgent {
	return &ReviewerAgent{
		client: client,
	}
}

func (r *ReviewerAgent) Name() string {
	return "Reviewer"
}

func (r *ReviewerAgent) Execute(
	ctx context.Context,
	input AgentInput,
) (AgentOutput, error) {

	if input.Plan == nil {
		return AgentOutput{}, fmt.Errorf(
			"reviewer requires an implementation plan",
		)
	}

	if len(input.Files) == 0 {
		return AgentOutput{}, fmt.Errorf(
			"reviewer requires generated files",
		)
	}

	filesJSON, err := json.Marshal(input.Files)
	if err != nil {
		return AgentOutput{}, fmt.Errorf(
			"reviewer failed to encode generated files: %w",
			err,
		)
	}

	planJSON, err := json.Marshal(input.Plan)
	if err != nil {
		return AgentOutput{}, fmt.Errorf(
			"reviewer failed to encode implementation plan: %w",
			err,
		)
	}

	instructions := `
Você é o Reviewer do CodeForge.
Sua responsabilidade é revisar criticamente implementações de software.
Analise os arquivos recebidos considerando:
1. Correção lógica.
2. Erros de sintaxe e possíveis problemas de compilação.
3. Organização e qualidade do código.
4. Boas práticas da linguagem Go.
5. Segurança.
6. Atendimento aos requisitos da tarefa.
7. Consistência com o plano de implementação.
REGRAS:
- Não implemente código.
- Não modifique os arquivos.
- Não aprove código apenas porque parece correto.
- Não invente erros que não estejam fundamentados.
- Não afirme que executou testes ou compilou o código.
- Se não puder confirmar algo, informe isso no summary ou findings.
- Seja objetivo e específico.
- Não retorne Markdown.
- Retorne exclusivamente JSON válido.
CRITÉRIO DE APROVAÇÃO:
- approved deve ser false se existir um problema importante.
- approved deve ser true somente se não houver problemas importantes identificados.
- Findings deve conter os problemas encontrados.
- Se não houver problemas, findings deve ser um array vazio.
FORMATO OBRIGATÓRIO:
{
  "approved": false,
  "summary": "Resumo da revisão",
  "findings": [
    "Descrição específica do problema encontrado"
  ]
}
`

	reviewInput := fmt.Sprintf(
		`TAREFA:
Título: %s
Descrição: %s

PLANO:
%s

ARQUIVOS GERADOS:
%s`,
		input.Task.Title,
		input.Task.Description,
		string(planJSON),
		string(filesJSON),
	)

	response, err := r.client.Generate(
		ctx,
		instructions,
		reviewInput,
	)
	if err != nil {
		return AgentOutput{}, fmt.Errorf(
			"reviewer failed to generate review: %w",
			err,
		)
	}

	rawJSON := extractJSON(response)

	var review ReviewResult

	if err := json.Unmarshal([]byte(rawJSON), &review); err != nil {
		return AgentOutput{}, fmt.Errorf(
			"reviewer returned invalid JSON: %w (response: %q)",
			err,
			response,
		)
	}

	if strings.TrimSpace(review.Summary) == "" {
		return AgentOutput{}, fmt.Errorf(
			"reviewer returned an empty summary",
		)
	}

	if !review.Approved && len(review.Findings) == 0 {
		return AgentOutput{}, fmt.Errorf(
			"reviewer rejected implementation without findings",
		)
	}

	return AgentOutput{
		AgentName: r.Name(),
		Content:   review.Summary,
		Status:    "success",
		Review:    &review,
	}, nil
}
