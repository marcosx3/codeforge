package workspace

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/marcosx3/codeforge/internal/domain"
)

func TestReplaceFilesRemovesOldFiles(t *testing.T) {
	ctx := context.Background()

	factory, err := NewLocalWorkspaceFactory(t.TempDir())
	if err != nil {
		t.Fatalf("criar factory: %v", err)
	}

	ws, err := factory.Create(ctx, "workflow-123")
	if err != nil {
		t.Fatalf("criar workspace: %v", err)
	}

	initialFiles := []domain.GeneratedFile{
		{
			Path:    "main.go",
			Content: "package main\n",
		},
		{
			Path:    "old.go",
			Content: "package main\n",
		},
	}

	if err := ws.WriteFiles(ctx, initialFiles); err != nil {
		t.Fatalf("gravar arquivos iniciais: %v", err)
	}

	newFiles := []domain.GeneratedFile{
		{
			Path:    "main.go",
			Content: "package main\n\nfunc main() {}\n",
		},
	}

	if err := ws.ReplaceFiles(ctx, newFiles); err != nil {
		t.Fatalf("substituir arquivos: %v", err)
	}

	files, err := ws.ListFiles(ctx)
	if err != nil {
		t.Fatalf("listar arquivos: %v", err)
	}

	expected := []string{"main.go"}

	if !reflect.DeepEqual(files, expected) {
		t.Fatalf(
			"arquivos incorretos: esperado %v, recebido %v",
			expected,
			files,
		)
	}

	content, err := ws.ReadFile(ctx, "main.go")
	if err != nil {
		t.Fatalf("ler main.go: %v", err)
	}

	expectedContent := "package main\n\nfunc main() {}\n"

	if content != expectedContent {
		t.Fatalf(
			"conteúdo incorreto: esperado %q, recebido %q",
			expectedContent,
			content,
		)
	}

	if _, err := os.Stat(filepath.Join(ws.Root(), "old.go")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("old.go deveria ter sido removido, erro recebido: %v", err)
	}
}

func TestReplaceFilesRejectsInvalidPathWithoutChangingWorkspace(t *testing.T) {
	ctx := context.Background()

	factory, err := NewLocalWorkspaceFactory(t.TempDir())
	if err != nil {
		t.Fatalf("criar factory: %v", err)
	}

	ws, err := factory.Create(ctx, "workflow-456")
	if err != nil {
		t.Fatalf("criar workspace: %v", err)
	}

	initialFiles := []domain.GeneratedFile{
		{
			Path:    "main.go",
			Content: "conteúdo original",
		},
	}

	if err := ws.WriteFiles(ctx, initialFiles); err != nil {
		t.Fatalf("gravar arquivo inicial: %v", err)
	}

	invalidFiles := []domain.GeneratedFile{
		{
			Path:    "main.go",
			Content: "conteúdo novo",
		},
		{
			Path:    "../outside.txt",
			Content: "não deveria ser gravado",
		},
	}

	err = ws.ReplaceFiles(ctx, invalidFiles)

	if !errors.Is(err, ErrInvalidPath) {
		t.Fatalf(
			"esperado ErrInvalidPath, recebido: %v",
			err,
		)
	}

	content, err := ws.ReadFile(ctx, "main.go")
	if err != nil {
		t.Fatalf("ler main.go: %v", err)
	}

	if content != "conteúdo original" {
		t.Fatalf(
			"workspace original foi alterado: recebido %q",
			content,
		)
	}

	files, err := ws.ListFiles(ctx)
	if err != nil {
		t.Fatalf("listar arquivos: %v", err)
	}

	expected := []string{"main.go"}

	if !reflect.DeepEqual(files, expected) {
		t.Fatalf(
			"arquivos incorretos: esperado %v, recebido %v",
			expected,
			files,
		)
	}
}

func TestReplaceFilesCanceledContextDoesNotChangeWorkspace(t *testing.T) {
	factory, err := NewLocalWorkspaceFactory(t.TempDir())
	if err != nil {
		t.Fatalf("criar factory: %v", err)
	}

	ws, err := factory.Create(context.Background(), "workflow-789")
	if err != nil {
		t.Fatalf("criar workspace: %v", err)
	}

	initialFiles := []domain.GeneratedFile{
		{
			Path:    "main.go",
			Content: "conteúdo original",
		},
	}

	if err := ws.WriteFiles(context.Background(), initialFiles); err != nil {
		t.Fatalf("gravar arquivo inicial: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err = ws.ReplaceFiles(ctx, []domain.GeneratedFile{
		{
			Path:    "main.go",
			Content: "conteúdo novo",
		},
	})

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("esperado context.Canceled, recebido: %v", err)
	}

	content, err := ws.ReadFile(context.Background(), "main.go")
	if err != nil {
		t.Fatalf("ler main.go: %v", err)
	}

	if content != "conteúdo original" {
		t.Fatalf(
			"workspace original foi alterado: recebido %q",
			content,
		)
	}
}
