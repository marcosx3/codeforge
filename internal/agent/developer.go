package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/marcosx3/codeforge/internal/domain"
	"github.com/marcosx3/codeforge/internal/llm"
)

type DeveloperAgent struct {
	client llm.Client
}

func NewDeveloperAgent(client llm.Client) *DeveloperAgent {
	return &DeveloperAgent{
		client: client,
	}
}

func (d *DeveloperAgent) Name() string {
	return "Developer"
}

type developerResponse struct {
	Summary string                 `json:"summary"`
	Files   []domain.GeneratedFile `json:"files"`
}

func (d *DeveloperAgent) Execute(
	ctx context.Context,
	input AgentInput,
) (AgentOutput, error) {

	if input.Plan == nil {
		return AgentOutput{}, fmt.Errorf(
			"developer requires an implementation plan",
		)
	}

	instructions := `
Você é o Developer do CodeForge, um agente especializado em Go.

Sua responsabilidade é implementar uma tarefa com base no plano recebido.
REGRAS IMPORTANTES PARA O JSON:
- O campo content contém código-fonte Go.
- Todas as aspas duplas dentro de content devem ser escapadas
  conforme a especificação JSON.
- Quebras de linha devem ser representadas como \n.
- Tabulações devem ser representadas como \t.
- Não escreva comentários ou explicações fora do JSON.

REGRAS:
- Gere código Go funcional e organizado.
- Siga as etapas do plano.
- Não invente funcionalidades que não foram solicitadas.
- Não afirme que inspecionou arquivos que não recebeu.
- Se não houver contexto da estrutura existente, produza uma proposta
  independente e deixe isso claro no summary.
- Não inclua Markdown ou blocos de código dentro do JSON.
- Retorne exclusivamente JSON válido.
- Use exatamente os nomes dos campos definidos abaixo.

FORMATO OBRIGATÓRIO:

{
  "summary": "Descrição da implementação",
  "files": [
    {
      "path": "internal/exemplo/exemplo.go",
      "content": "package exemplo\n"
    }
  ]
}

O campo files deve ser um array de arquivos.
Cada arquivo deve possuir path e content.
`

	planJSON, err := json.Marshal(input.Plan)
	if err != nil {
		return AgentOutput{}, fmt.Errorf(
			"developer failed to encode plan: %w",
			err,
		)
	}

	taskDescription := fmt.Sprintf(
		"Tarefa:\nTítulo: %s\nDescrição: %s\n\nPlano de implementação:\n%s",
		input.Task.Title,
		input.Task.Description,
		string(planJSON),
	)
	if input.Review != nil {
		reviewJSON, err := json.Marshal(input.Review)
		if err != nil {
			return AgentOutput{}, fmt.Errorf(
				"developer failed to encode review: %w",
				err,
			)
		}

		taskDescription += fmt.Sprintf(
			"\n\nREVISÃO ANTERIOR:\n%s\n"+
				"Corrija os problemas apontados pelo Reviewer. "+
				"Preserve o que já estiver correto.",
			string(reviewJSON),
		)
	}
	response, err := d.client.Generate(
		ctx,
		instructions,
		taskDescription,
	)
	if err != nil {
		return AgentOutput{}, fmt.Errorf(
			"developer failed to generate code: %w",
			err,
		)
	}

	rawJSON := extractJSON(response)

	var result developerResponse

	if err := json.Unmarshal([]byte(rawJSON), &result); err != nil {
		return AgentOutput{}, fmt.Errorf(
			"developer returned invalid JSON: %w (response: %q)",
			err,
			response,
		)
	}

	if strings.TrimSpace(result.Summary) == "" {
		return AgentOutput{}, fmt.Errorf(
			"developer returned an empty summary",
		)
	}

	if len(result.Files) == 0 {
		return AgentOutput{}, fmt.Errorf(
			"developer returned no generated files",
		)
	}

	for i, file := range result.Files {
		if strings.TrimSpace(file.Path) == "" {
			return AgentOutput{}, fmt.Errorf(
				"developer returned a file with empty path at index %d",
				i,
			)
		}

		if strings.TrimSpace(file.Content) == "" {
			return AgentOutput{}, fmt.Errorf(
				"developer returned an empty file: %s",
				file.Path,
			)
		}
	}
	seenPaths := make(map[string]struct{})

	for _, file := range result.Files {
		if _, exists := seenPaths[file.Path]; exists {
			return AgentOutput{}, fmt.Errorf(
				"developer returned duplicated file path: %s",
				file.Path,
			)
		}

		seenPaths[file.Path] = struct{}{}
	}
	return AgentOutput{
		AgentName: d.Name(),
		Content:   result.Summary,
		Status:    "success",
		Files:     result.Files,
	}, nil
}
