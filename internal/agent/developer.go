package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"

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

	if d == nil || d.client == nil {
		return AgentOutput{}, fmt.Errorf(
			"developer requires an LLM client",
		)
	}

	if input.Plan == nil {
		return AgentOutput{}, fmt.Errorf(
			"developer requires an implementation plan",
		)
	}

	instructions := `
Você é o Developer do CodeForge, um agente especializado em engenharia
de software.
Sua responsabilidade é implementar e corrigir código a partir da tarefa,
do plano de implementação e das evidências fornecidas.
OBJETIVO:
Produzir uma implementação completa, coerente, organizada e compatível
com os requisitos da tarefa.
REGRAS DE IMPLEMENTAÇÃO:
- Gere código funcional, legível e organizado.
- Siga o plano de implementação.
- Implemente os requisitos solicitados.
- Não invente funcionalidades desnecessárias.
- Gere arquivos completos, nunca fragmentos.
- Não retorne pseudocódigo.
- Não utilize comentários como substitutos de implementações.
- Não deixe funções necessárias sem implementação.
- Não afirme que executou testes ou compilação.
- Não afirme que inspecionou arquivos que não recebeu.
- Preserve implementações anteriores que estejam corretas.
- Não substitua arquivos válidos por arquivos vazios.
- Não recomece a implementação sem necessidade.
CONTRATO DOS ARQUIVOS:
O campo "files" deve representar o conjunto COMPLETO e ATUALIZADO
dos arquivos necessários para a implementação.
Isso significa:
- Inclua todos os arquivos necessários para a solução.
- Inclua novamente os arquivos anteriores que devem ser preservados.
- Inclua os arquivos corrigidos.
- Inclua os arquivos novos.
- Não retorne somente os arquivos modificados.
- Não omita arquivos anteriores que continuam fazendo parte
  da implementação.
- Não invente arquivos que não sejam necessários.
CAMINHOS DOS ARQUIVOS:
- Cada item deve representar exatamente um arquivo.
- Utilize caminhos relativos à raiz do workspace.
- Utilize "/" como separador.
- Utilize nomes concretos de arquivos.
- Não utilize caminhos absolutos.
- Não utilize caminhos que saiam do workspace.
- Não utilize segmentos "." ou "..".
- Não utilize padrões glob ou curingas.
- Não utilize diretórios como se fossem arquivos.

EXEMPLOS DE CAMINHOS INVÁLIDOS:
tests/*.go
internal/**/*.go
*.go
../main.go
C:/projeto/main.go
/var/tmp/main.go
EXEMPLOS DE CAMINHOS VÁLIDOS:
cmd/api/main.go
internal/middleware/jwt.go
internal/middleware/jwt_test.go
CONTEÚDO:
- Cada arquivo deve possuir conteúdo completo.
- Nenhum conteúdo pode estar vazio.
- Não utilize espaços ou quebras de linha como conteúdo de arquivo.
- Respeite o package e os imports necessários.
- Mantenha consistência entre os arquivos.
- Não retorne arquivos com conteúdo placeholder.
- Não retorne arquivos apenas com comentários.

CORREÇÕES E REVISÕES:
Quando receber uma implementação anterior, uma revisão do Reviewer,
um relatório do Test Runner ou uma análise do Tester, você estará
trabalhando em uma nova tentativa de implementação.
Sua responsabilidade é corrigir a implementação existente,
não simplesmente gerar uma solução diferente.

REGRAS OBRIGATÓRIAS:
1. Analise individualmente todos os problemas recebidos.
2. Para cada finding do Reviewer:
   - Identifique o problema técnico.
   - Identifique quais arquivos precisam ser modificados.
   - Corrija o problema.
   - Preserve funcionalidades que já estejam corretas.
3. Para falhas do Test Runner:
   - Analise o comando que falhou.
   - Utilize a saída apresentada como evidência.
   - Corrija a causa da falha.
   - Não tente esconder ou ignorar falhas.
4. Para findings do Tester:
   - Analise a avaliação.
   - Compare-a com o relatório automatizado.
   - Corrija os problemas aplicáveis.
5. Não remova funcionalidades existentes para contornar
   problemas encontrados durante a revisão.
6. Não altere arquivos sem necessidade técnica.
7. Não invente correções para problemas que não foram identificados.
8. Se um finding estiver tecnicamente incorreto, não implemente
   uma alteração prejudicial apenas para satisfazê-lo.
   Preserve a solução correta.
9. Retorne novamente todos os arquivos necessários,
   incluindo os que não foram modificados.
10. Nunca declare que uma correção foi testada ou aprovada
    sem evidências do Test Runner.
CRITÉRIO DE CONCLUSÃO:
A implementação deve atender à tarefa original e corrigir
todos os problemas aplicáveis identificados nas avaliações anteriores.
FORMATO DE RESPOSTA:
Retorne exclusivamente um objeto JSON válido.
Não utilize Markdown.
Não utilize blocos de código.
Não escreva explicações antes ou depois do JSON.

O formato obrigatório é:

{
  "summary": "Descrição objetiva da implementação",
  "files": [
    {
      "path": "internal/exemplo/exemplo.go",
      "content": "package exemplo\n\n"
    }
  ]
}

REGRAS DE JSON:

- Utilize exatamente os campos "summary", "files", "path" e "content".
- Escape aspas duplas dentro das strings.
- Represente quebras de linha com \n.
- Represente tabulações com \t.
- Não retorne comentários fora do JSON.
- Não retorne propriedades adicionais.

VALIDAÇÃO ANTES DE RESPONDER:

Confira mentalmente:

1. O JSON está completo e válido?
2. O resumo descreve a implementação?
3. Todos os caminhos são relativos e concretos?
4. Todos os arquivos possuem conteúdo completo?
5. Existem arquivos duplicados?
6. Todos os arquivos necessários foram incluídos?
7. Os arquivos são coerentes entre si?

Retorne somente o JSON.
`

	// 1. Serializa o plano.
	planJSON, err := json.Marshal(input.Plan)
	if err != nil {
		return AgentOutput{}, fmt.Errorf(
			"developer failed to encode plan: %w",
			err,
		)
	}

	// 2. Monta a descrição original da tarefa.
	taskDescription := fmt.Sprintf(
		"TAREFA:\nTítulo: %s\nDescrição: %s\n\n"+
			"PLANO DE IMPLEMENTAÇÃO:\n%s",
		input.Task.Title,
		input.Task.Description,
		string(planJSON),
	)

	// 3. Envia os arquivos da implementação anterior.
	if len(input.Files) > 0 {
		previousFilesJSON, err := json.Marshal(input.Files)
		if err != nil {
			return AgentOutput{}, fmt.Errorf(
				"developer failed to encode previous files: %w",
				err,
			)
		}

		taskDescription += fmt.Sprintf(
			"\n\nARQUIVOS COMPLETOS DA IMPLEMENTAÇÃO ANTERIOR:\n%s\n"+
				"Os arquivos acima representam a implementação anterior. "+
				"Preserve o que estiver correto, corrija o que for necessário "+
				"e retorne novamente o conjunto completo e atualizado "+
				"da implementação.",
			string(previousFilesJSON),
		)
	}

	// 4. Envia a revisão anterior.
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
				"Analise todos os findings e corrija os problemas aplicáveis. "+
				"Não ignore os problemas identificados.",
			string(reviewJSON),
		)
	}

	// 5. Envia o relatório do Test Runner.
	if input.TestReport != nil {
		reportJSON, err := json.Marshal(input.TestReport)
		if err != nil {
			return AgentOutput{}, fmt.Errorf(
				"developer failed to encode test report: %w",
				err,
			)
		}

		taskDescription += fmt.Sprintf(
			"\n\nRELATÓRIO DO TEST RUNNER:\n%s\n"+
				"Utilize os resultados como evidência. "+
				"Investigue as falhas e corrija os problemas identificados.",
			string(reportJSON),
		)
	}

	// 6. Envia a análise anterior do Tester.
	if input.Test != nil {
		testJSON, err := json.Marshal(input.Test)
		if err != nil {
			return AgentOutput{}, fmt.Errorf(
				"developer failed to encode tester result: %w",
				err,
			)
		}

		taskDescription += fmt.Sprintf(
			"\n\nANÁLISE ANTERIOR DO TESTER:\n%s\n"+
				"Investigue os findings e corrija os problemas aplicáveis.",
			string(testJSON),
		)
	}

	// 7. Solicita a implementação ao LLM.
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

	// 8. Valida o UTF-8 da resposta original.
	// Essa verificação precisa acontecer antes do JSON Unmarshal,
	// pois o encoding/json pode substituir bytes inválidos.
	if !utf8.ValidString(response) {
		return AgentOutput{}, fmt.Errorf(
			"developer returned an invalid UTF-8 response",
		)
	}

	// 9. Extrai e interpreta o JSON.
	rawJSON := extractJSON(response)

	var result developerResponse

	if err := json.Unmarshal([]byte(rawJSON), &result); err != nil {
		return AgentOutput{}, fmt.Errorf(
			"developer returned invalid JSON: %w; response: %q",
			err,
			responsePreview(response),
		)
	}

	// 10. Valida o resumo.
	if strings.TrimSpace(result.Summary) == "" {
		return AgentOutput{}, fmt.Errorf(
			"developer returned an empty summary; response: %q",
			responsePreview(response),
		)
	}

	// 11. Valida a quantidade de arquivos.
	if len(result.Files) == 0 {
		return AgentOutput{}, fmt.Errorf(
			"developer returned no generated files; response: %q",
			responsePreview(response),
		)
	}

	// 12. Valida os caminhos e conteúdos.
	seenPaths := make(map[string]struct{})

	for i := range result.Files {
		file := &result.Files[i]

		filePath := strings.TrimSpace(file.Path)

		if filePath == "" {
			return AgentOutput{}, fmt.Errorf(
				"developer returned a file with empty path at index %d; response: %q",
				i,
				responsePreview(response),
			)
		}

		normalizedPath := strings.ReplaceAll(
			filePath,
			"\\",
			"/",
		)

		// Não permite caminhos absolutos.
		if path.IsAbs(normalizedPath) ||
			strings.HasPrefix(normalizedPath, "/") ||
			(len(normalizedPath) >= 2 && normalizedPath[1] == ':') {
			return AgentOutput{}, fmt.Errorf(
				"developer returned an absolute or invalid file path: %s; response: %q",
				filePath,
				responsePreview(response),
			)
		}

		// Não permite padrões glob.
		if strings.ContainsAny(normalizedPath, "*?[]") {
			return AgentOutput{}, fmt.Errorf(
				"developer returned a glob pattern instead of a concrete file path: %s; response: %q",
				filePath,
				responsePreview(response),
			)
		}

		// Não permite caracteres inválidos ou de controle.
		for _, char := range normalizedPath {
			if unicode.IsControl(char) ||
				strings.ContainsRune(`<>:"|`, char) {
				return AgentOutput{}, fmt.Errorf(
					"developer returned an invalid character in file path: %q; response: %q",
					filePath,
					responsePreview(response),
				)
			}
		}

		// Não permite segmentos vazios, "." ou "..".
		segments := strings.Split(normalizedPath, "/")

		for _, segment := range segments {
			if segment == "" ||
				segment == "." ||
				segment == ".." {
				return AgentOutput{}, fmt.Errorf(
					"developer returned an unsafe file path: %s; response: %q",
					filePath,
					responsePreview(response),
				)
			}

			// Evita nomes com comportamento diferente no Windows.
			if strings.HasSuffix(segment, ".") ||
				strings.HasSuffix(segment, " ") {
				return AgentOutput{}, fmt.Errorf(
					"developer returned a non-portable file path: %s",
					filePath,
				)
			}
		}

		cleanPath := path.Clean(normalizedPath)

		// Verificação adicional contra path traversal.
		if cleanPath == "." ||
			cleanPath == ".." ||
			strings.HasPrefix(cleanPath, "../") {
			return AgentOutput{}, fmt.Errorf(
				"developer returned an unsafe file path: %s",
				filePath,
			)
		}

		// Não permite conteúdo vazio.
		if strings.TrimSpace(file.Content) == "" {
			return AgentOutput{}, fmt.Errorf(
				"developer returned an empty file: %s; response: %q",
				filePath,
				responsePreview(response),
			)
		}

		// Não permite conteúdo com UTF-8 inválido.
		if !utf8.ValidString(file.Content) {
			return AgentOutput{}, fmt.Errorf(
				"developer returned invalid UTF-8 content: %s",
				filePath,
			)
		}

		// Detecta duplicidade ignorando diferenças de maiúsculas
		// e minúsculas, importante para compatibilidade com Windows.
		duplicateKey := strings.ToLower(cleanPath)

		if _, exists := seenPaths[duplicateKey]; exists {
			return AgentOutput{}, fmt.Errorf(
				"developer returned duplicated file path: %s",
				filePath,
			)
		}

		seenPaths[duplicateKey] = struct{}{}

		file.Path = cleanPath
	}

	// 13. Retorna a implementação.
	return AgentOutput{
		AgentName: d.Name(),
		Content:   result.Summary,
		Status:    "success",
		Files:     result.Files,
	}, nil
}

// responsePreview limita a quantidade de texto armazenada
// nas mensagens de erro, preservando caracteres UTF-8.
func responsePreview(response string) string {
	const maxLength = 1500

	runes := []rune(response)

	if len(runes) <= maxLength {
		return response
	}

	return string(runes[:maxLength]) + "... [truncated]"
}
