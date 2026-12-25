package workspace

import (
	"context"

	"github.com/marcosx3/codeforge/internal/domain"
)

type Workspace interface {
	Root() string
	WriteFiles(ctx context.Context, files []domain.GeneratedFile) error
	ReplaceFiles(ctx context.Context, files []domain.GeneratedFile) error
	ReadFile(ctx context.Context, filePath string) (string, error)
	ListFiles(ctx context.Context) ([]string, error)
	Cleanup(ctx context.Context) error
}

type Factory interface {
	Create(ctx context.Context, workflowID string) (Workspace, error)
}
