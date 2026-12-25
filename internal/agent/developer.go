package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"path"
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

Sua responsabilidade é implementar e corrigir código com base
na tarefa, no plano e no feedback do Reviewer.

REGRAS GERAIS:
- Gere código Go funcional, organizado e legível.
- Siga as etapas do plano de implementação.
- Não invente funcionalidades que não foram solicitadas.
- Não afirme que executou testes ou compilação.
- Não afirme que inspecionou arquivos que não recebeu.
- Não inclua Markdown ou blocos de código dentro do JSON.
- Retorne exclusivamente JSON válido.
- Utilize exatamente os nomes dos campos definidos no formato.

REGRAS DE CORREÇÃO:
- Quando receber arquivos anteriores, analise o conteúdo deles.
- Quando receber uma revisão, trate cada finding como um problema
  que precisa ser investigado e corrigido.
- Preserve implementações que já estejam corretas.
- Não substitua arquivos por versões vazias ou incompletas.
- Não recomece a implementação sem necessidade.
- Corrija os problemas sem remover funcionalidades existentes.
- Se um arquivo anterior precisar ser alterado, devolva seu conteúdo
  completo e atualizado.
- Se precisar criar novos arquivos, inclua-os também.
- A resposta deve conter o conjunto COMPLETO de arquivos da solução,
  incluindo os arquivos anteriores que continuam fazendo parte dela.
- Não retorne apenas diferenças, trechos ou arquivos modificados.

REGRAS IMPORTANTES PARA O JSON:
- O campo content contém código-fonte.
- Aspas duplas dentro de content devem ser escapadas.
- Quebras de linha devem ser representadas como \n.
- Tabulações devem ser representadas como \t.
- Não escreva explicações fora do JSON.

FORMATO OBRIGATÓRIO:

{
  "summary": "Descrição da implementação ou correção",
  "files": [
    {
      "path": "internal/exemplo/exemplo.go",
      "content": "package exemplo\n"
    }
  ]
}

Cada arquivo deve possuir path e content.
O campo files deve conter todos os arquivos da solução.
`

	// 1. Serializa o plano
	planJSON, err := json.Marshal(input.Plan)
	if err != nil {
		return AgentOutput{}, fmt.Errorf(
			"developer failed to encode plan: %w",
			err,
		)
	}

	// 2. Monta a descrição original da tarefa
	taskDescription := fmt.Sprintf(
		"TAREFA:\nTítulo: %s\nDescrição: %s\n\n"+
			"PLANO DE IMPLEMENTAÇÃO:\n%s",
		input.Task.Title,
		input.Task.Description,
		string(planJSON),
	)

	// 3. Envia os arquivos da tentativa anterior
	if len(input.Files) > 0 {
		previousFilesJSON, err := json.Marshal(input.Files)
		if err != nil {
			return AgentOutput{}, fmt.Errorf(
				"developer failed to encode previous files: %w",
				err,
			)
		}

		taskDescription += fmt.Sprintf(
			"\n\nARQUIVOS DA IMPLEMENTAÇÃO ANTERIOR:\n%s\n"+
				"Estes são os arquivos gerados na tentativa anterior. "+
				"Analise seus conteúdos antes de realizar as correções.",
			string(previousFilesJSON),
		)
	}

	// 4. Envia a revisão anterior
	if input.Review != nil {
		reviewJSON, err := json.Marshal(input.Review)
		if err != nil {
			return AgentOutput{}, fmt.Errorf(
				"developer failed to encode review: %w",
				err,
			)
		}

		taskDescription += fmt.Sprintf(
			"\n\nREVISÃO ANTERIOR DO REVIEWER:\n%s\n"+
				"Analise todos os problemas apontados. "+
				"Corrija cada problema aplicável, preserve o código correto "+
				"e devolva a implementação completa e atualizada.",
			string(reviewJSON),
		)
	}

	// 5. Solicita a implementação ao LLM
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

	// 6. Extrai e interpreta o JSON
	rawJSON := extractJSON(response)

	var result developerResponse

	if err := json.Unmarshal([]byte(rawJSON), &result); err != nil {
		return AgentOutput{}, fmt.Errorf(
			"developer returned invalid JSON: %w (response: %q)",
			err,
			response,
		)
	}

	// 7. Valida o resumo
	if strings.TrimSpace(result.Summary) == "" {
		return AgentOutput{}, fmt.Errorf(
			"developer returned an empty summary",
		)
	}

	// 8. Valida os arquivos
	if len(result.Files) == 0 {
		return AgentOutput{}, fmt.Errorf(
			"developer returned no generated files",
		)
	}

	// 9. Verifica caminhos e conteúdos duplicados ou vazios
	seenPaths := make(map[string]struct{})

	for i, file := range result.Files {
		filePath := strings.TrimSpace(file.Path)

		if filePath == "" {
			return AgentOutput{}, fmt.Errorf(
				"developer returned a file with empty path at index %d",
				i,
			)
		}

		if strings.TrimSpace(file.Content) == "" {
			return AgentOutput{}, fmt.Errorf(
				"developer returned an empty file: %s",
				filePath,
			)
		}

		normalizedPath := path.Clean(
			strings.ReplaceAll(filePath, "\\", "/"),
		)

		if _, exists := seenPaths[normalizedPath]; exists {
			return AgentOutput{}, fmt.Errorf(
				"developer returned duplicated file path: %s",
				filePath,
			)
		}

		seenPaths[normalizedPath] = struct{}{}
	}

	// 10. Retorna a implementação
	return AgentOutput{
		AgentName: d.Name(),
		Content:   result.Summary,
		Status:    "success",
		Files:     result.Files,
	}, nil
}
