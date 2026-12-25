package agent

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/marcosx3/codeforge/internal/domain"
)

// Mock exclusivo dos testes do Developer.
type developerTestLLM struct {
	response string
	err      error
}

func (f *developerTestLLM) Generate(
	ctx context.Context,
	instructions string,
	input string,
) (string, error) {
	return f.response, f.err
}

// Executa o Developer com uma lista de arquivos simulada.
func runDeveloperWithFiles(files []domain.GeneratedFile) error {
	data := struct {
		Summary string                 `json:"summary"`
		Files   []domain.GeneratedFile `json:"files"`
	}{
		Summary: "Implementação JWT",
		Files:   files,
	}

	encoded, err := json.Marshal(data)
	if err != nil {
		return err
	}

	developer := NewDeveloperAgent(&developerTestLLM{
		response: string(encoded),
	})

	_, err = developer.Execute(
		context.Background(),
		AgentInput{
			Plan: &domain.ImplementationPlan{
				Summary: "Implementar JWT",
			},
		},
	)

	return err
}

// Não permite caminhos com padrões glob.
func TestDeveloperRejectsGlobPath(t *testing.T) {
	err := runDeveloperWithFiles([]domain.GeneratedFile{
		{
			Path:    "tests/*.go",
			Content: "package tests",
		},
	})

	if err == nil || !strings.Contains(err.Error(), "glob pattern") {
		t.Fatalf("expected glob path rejection, got: %v", err)
	}
}

// Não permite arquivos vazios.
func TestDeveloperRejectsEmptyFile(t *testing.T) {
	err := runDeveloperWithFiles([]domain.GeneratedFile{
		{
			Path:    "tests/auth_test.go",
			Content: "",
		},
	})

	if err == nil || !strings.Contains(err.Error(), "empty file") {
		t.Fatalf("expected empty file rejection, got: %v", err)
	}
}

// Não permite caminhos que saiam do workspace.
func TestDeveloperRejectsPathTraversal(t *testing.T) {
	err := runDeveloperWithFiles([]domain.GeneratedFile{
		{
			Path:    "../main.go",
			Content: "package main",
		},
	})

	if err == nil {
		t.Fatal("expected path traversal to be rejected")
	}
}

// Não permite caminhos absolutos.
func TestDeveloperRejectsAbsolutePath(t *testing.T) {
	err := runDeveloperWithFiles([]domain.GeneratedFile{
		{
			Path:    "C:/projeto/main.go",
			Content: "package main",
		},
	})

	if err == nil {
		t.Fatal("expected absolute path to be rejected")
	}
}

// Não permite caminhos duplicados, mesmo com diferenças
// entre letras maiúsculas e minúsculas.
func TestDeveloperRejectsDuplicatePaths(t *testing.T) {
	err := runDeveloperWithFiles([]domain.GeneratedFile{
		{
			Path:    "internal/main.go",
			Content: "package main",
		},
		{
			Path:    "INTERNAL/MAIN.GO",
			Content: "package main",
		},
	})

	if err == nil {
		t.Fatal("expected duplicate paths to be rejected")
	}
}

// Não permite segmentos vazios no caminho.
func TestDeveloperRejectsEmptyPathSegment(t *testing.T) {
	err := runDeveloperWithFiles([]domain.GeneratedFile{
		{
			Path:    "internal//main.go",
			Content: "package main",
		},
	})

	if err == nil {
		t.Fatal("expected empty path segment to be rejected")
	}
}

// Não permite respostas com UTF-8 inválido.
func TestDeveloperRejectsInvalidUTF8(t *testing.T) {
	rawResponse := []byte(
		`{"summary":"Implementação JWT","files":[{"path":"internal/main.go","content":"`,
	)

	// Insere um byte inválido diretamente na resposta.
	rawResponse = append(rawResponse, 0xff)

	rawResponse = append(
		rawResponse,
		[]byte(`"}]}`)...,
	)

	developer := NewDeveloperAgent(&developerTestLLM{
		response: string(rawResponse),
	})

	_, err := developer.Execute(
		context.Background(),
		AgentInput{
			Plan: &domain.ImplementationPlan{
				Summary: "Implementar JWT",
			},
		},
	)

	if err == nil {
		t.Fatal("expected invalid UTF-8 response to be rejected")
	}

	if !strings.Contains(err.Error(), "invalid UTF-8") {
		t.Fatalf("unexpected error: %v", err)
	}
}
