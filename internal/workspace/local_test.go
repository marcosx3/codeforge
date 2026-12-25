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

func createTestWorkspace(t *testing.T) *LocalWorkspace {
	t.Helper()

	factory, err := NewLocalWorkspaceFactory(filepath.Join(t.TempDir(), "workspaces"))
	if err != nil {
		t.Fatalf("criar factory: %v", err)
	}

	created, err := factory.Create(context.Background(), "workflow-test")
	if err != nil {
		t.Fatalf("criar workspace: %v", err)
	}

	local, ok := created.(*LocalWorkspace)
	if !ok {
		t.Fatal("workspace não é LocalWorkspace")
	}

	return local
}

func TestWriteAndReadFile(t *testing.T) {
	ws := createTestWorkspace(t)

	files := []domain.GeneratedFile{
		{
			Path:    "main.go",
			Content: "package main\n\nfunc main() {}\n",
		},
		{
			Path:    "internal/service/service.go",
			Content: "package service\n",
		},
	}

	if err := ws.WriteFiles(context.Background(), files); err != nil {
		t.Fatalf("gravar arquivos: %v", err)
	}

	content, err := ws.ReadFile(context.Background(), "main.go")
	if err != nil {
		t.Fatalf("ler arquivo: %v", err)
	}

	if content != files[0].Content {
		t.Fatalf("conteúdo incorreto: %q", content)
	}
}

func TestListFiles(t *testing.T) {
	ws := createTestWorkspace(t)

	files := []domain.GeneratedFile{
		{Path: "main.go", Content: "package main"},
		{Path: "internal/app.go", Content: "package internal"},
	}

	if err := ws.WriteFiles(context.Background(), files); err != nil {
		t.Fatalf("gravar arquivos: %v", err)
	}

	got, err := ws.ListFiles(context.Background())
	if err != nil {
		t.Fatalf("listar arquivos: %v", err)
	}

	expected := []string{"internal/app.go", "main.go"}

	if !reflect.DeepEqual(got, expected) {
		t.Fatalf("esperado %v, recebido %v", expected, got)
	}
}

func TestRejectPathTraversal(t *testing.T) {
	ws := createTestWorkspace(t)

	invalidPaths := []string{
		"../outside.txt",
		"../../outside.txt",
		"/tmp/outside.txt",
		`..\outside.txt`,
		`C:\Windows\system.ini`,
		`C:outside.txt`,
		`\\server\share\outside.txt`,
		"",
		".",
	}

	for _, filePath := range invalidPaths {
		t.Run(filePath, func(t *testing.T) {
			err := ws.WriteFiles(context.Background(), []domain.GeneratedFile{
				{Path: filePath, Content: "conteúdo"},
			})

			if !errors.Is(err, ErrInvalidPath) {
				t.Fatalf("esperado ErrInvalidPath, recebido: %v", err)
			}
		})
	}
}

func TestRejectDuplicateFiles(t *testing.T) {
	ws := createTestWorkspace(t)

	err := ws.WriteFiles(context.Background(), []domain.GeneratedFile{
		{Path: "main.go", Content: "primeiro"},
		{Path: "main.go", Content: "segundo"},
	})

	if !errors.Is(err, ErrInvalidPath) {
		t.Fatalf("esperado ErrInvalidPath, recebido: %v", err)
	}
}

func TestCreateRejectsInvalidWorkflowID(t *testing.T) {
	factory, err := NewLocalWorkspaceFactory(t.TempDir())
	if err != nil {
		t.Fatalf("criar factory: %v", err)
	}

	invalidIDs := []string{
		"",
		"../outside",
		"workflow/test",
		"workflow\\test",
	}

	for _, id := range invalidIDs {
		_, err := factory.Create(context.Background(), id)

		if !errors.Is(err, ErrInvalidPath) {
			t.Errorf("ID %q deveria ser rejeitado, erro: %v", id, err)
		}
	}
}

func TestFactoryRejectsExistingWorkspace(t *testing.T) {
	factory, err := NewLocalWorkspaceFactory(t.TempDir())
	if err != nil {
		t.Fatalf("criar factory: %v", err)
	}

	if _, err := factory.Create(context.Background(), "workflow-1"); err != nil {
		t.Fatalf("primeira criação: %v", err)
	}

	if _, err := factory.Create(context.Background(), "workflow-1"); err == nil {
		t.Fatal("esperava erro ao criar workspace existente")
	}
}

func TestCleanup(t *testing.T) {
	ws := createTestWorkspace(t)

	if err := ws.WriteFiles(context.Background(), []domain.GeneratedFile{
		{Path: "main.go", Content: "package main"},
	}); err != nil {
		t.Fatalf("gravar arquivo: %v", err)
	}

	root := ws.Root()

	if err := ws.Cleanup(context.Background()); err != nil {
		t.Fatalf("cleanup: %v", err)
	}

	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatalf("workspace ainda existe: %v", err)
	}
}

func TestWorkspaceRespectsCanceledContext(t *testing.T) {
	ws := createTestWorkspace(t)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := ws.WriteFiles(ctx, []domain.GeneratedFile{
		{Path: "main.go", Content: "package main"},
	})

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("esperado context.Canceled, recebido: %v", err)
	}
}
