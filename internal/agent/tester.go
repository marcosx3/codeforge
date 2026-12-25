package agent

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/marcosx3/codeforge/internal/llm"
)

type TesterAgent struct {
	client llm.Client
}

func NewTesterAgent(client llm.Client) *TesterAgent {
	return &TesterAgent{
		client: client,
	}
}

func (a *TesterAgent) Name() string {
	return "Tester"
}

func (a *TesterAgent) Execute(
	ctx context.Context,
	input AgentInput,
) (AgentOutput, error) {

	if input.Plan == nil {
		return AgentOutput{}, fmt.Errorf("tester requires an implementation plan")
	}

	if input.TestReport == nil {
		return AgentOutput{}, fmt.Errorf("tester requires a test report")
	}

	if len(input.TestReport.Checks) == 0 {
		return AgentOutput{}, fmt.Errorf("tester received an empty test report")
	}

	planJSON, err := json.Marshal(input.Plan)
	if err != nil {
		return AgentOutput{}, fmt.Errorf("marshal implementation plan: %w", err)
	}

	reportJSON, err := json.Marshal(input.TestReport)
	if err != nil {
		return AgentOutput{}, fmt.Errorf("marshal test report: %w", err)
	}

	instructions := `
Você é o Tester Agent do CodeForge, um sistema multiagente
para construção, revisão e validação de código.

Sua responsabilidade é analisar os resultados das verificações
automatizadas e avaliar se a implementação atende aos critérios
definidos no plano.

Analise:
1. Se todas as verificações foram executadas.
2. Se alguma verificação falhou.
3. Se alguma verificação foi ignorada.
4. Se os resultados são coerentes com os objetivos do plano.
5. Se existem problemas que precisam ser corrigidos pelo Developer.

REGRAS:
- Não invente resultados de testes.
- Não afirme que uma verificação passou sem evidência no relatório.
- Não confunda verificações ignoradas com verificações aprovadas.
- Não considere uma execução aprovada se houver falhas.
- Não considere uma execução aprovada se o relatório estiver incompleto.
- Seja objetivo ao descrever os problemas encontrados.
- Se houver problemas, forneça findings claros que possam ser
  utilizados pelo Developer para corrigir a implementação.

Responda exclusivamente com JSON válido, sem Markdown,
sem blocos de código e sem explicações fora do JSON.

Formato obrigatório:

{
  "approved": false,
  "summary": "Resumo da análise",
  "findings": [
    "Problema encontrado"
  ]
}

Se não houver problemas, approved deve ser true e findings
deve ser uma lista vazia.
`

	testInput := fmt.Sprintf(`
TAREFA:
%s

PLANO DE IMPLEMENTAÇÃO:
%s

RELATÓRIO DO TEST RUNNER:
%s

Analise os resultados e determine se a implementação pode
ser considerada aprovada.
`,
		input.Task.Title+": "+input.Task.Description,
		string(planJSON),
		string(reportJSON),
	)

	response, err := a.client.Generate(ctx, instructions, testInput)
	if err != nil {
		return AgentOutput{}, fmt.Errorf("tester generation failed: %w", err)
	}

	jsonResponse := extractJSON(response)

	var result TestResult

	if err := json.Unmarshal([]byte(jsonResponse), &result); err != nil {
		return AgentOutput{}, fmt.Errorf(
			"tester returned invalid JSON: %w; response: %s",
			err,
			response,
		)
	}

	if result.Summary == "" {
		return AgentOutput{}, fmt.Errorf("tester returned an incomplete result: missing summary")
	}

	if !result.Approved && len(result.Findings) == 0 {
		return AgentOutput{}, fmt.Errorf(
			"tester rejected implementation without providing findings",
		)
	}

	// Regra determinística: a IA não pode aprovar um relatório
	// que contenha verificações falhas ou ignoradas.
	if !input.TestReport.AllPassed() {
		result.Approved = false

		if len(result.Findings) == 0 {
			result.Findings = append(
				result.Findings,
				"Nem todas as verificações automatizadas foram aprovadas.",
			)
		}
	}

	return AgentOutput{
		AgentName: a.Name(),
		Content:   result.Summary,
		Status:    "success",
		Test:      &result,
	}, nil
}
