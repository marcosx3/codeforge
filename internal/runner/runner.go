package runner

import (
	"context"

	"github.com/marcosx3/codeforge/internal/domain"
)

// TestRunner define o contrato para execução de verificações
// automatizadas no workspace de um workflow.
type TestRunner interface {
	Run(
		ctx context.Context,
		workspacePath string,
	) (domain.TestReport, error)
}
