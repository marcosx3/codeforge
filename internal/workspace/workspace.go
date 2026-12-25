package workspace

import (
	"context"

	"github.com/marcosx3/codeforge/internal/domain"
)

// Workspace representa o ambiente isolado de um workflow.
type Workspace interface {
	// Root retorna o diretório raiz do workspace.
	Root() string

	// WriteFiles grava os arquivos gerados pelo Developer.
	WriteFiles(ctx context.Context, files []domain.GeneratedFile) error

	// ReadFile lê um arquivo dentro do workspace.
	ReadFile(ctx context.Context, filePath string) (string, error)

	// ListFiles retorna os arquivos existentes no workspace.
	ListFiles(ctx context.Context) ([]string, error)

	// Cleanup remove o workspace e seu conteúdo.
	Cleanup(ctx context.Context) error
}

// Factory cria workspaces independentes para cada workflow.
type Factory interface {
	Create(ctx context.Context, workflowID string) (Workspace, error)
}
