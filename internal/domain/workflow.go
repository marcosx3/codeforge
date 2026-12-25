package domain

import (
	"crypto/rand"
	"encoding/hex"
	"time"
)

type Workflow struct {
	ID        string
	Task      Task
	Status    WorkflowStatus
	Attempts  int
	CreatedAt time.Time
	UpdatedAt time.Time
}

type WorkflowStatus string

const (
	WorkflowPending          WorkflowStatus = "pending"
	WorkflowPlanning         WorkflowStatus = "planning"
	WorkflowDeveloping       WorkflowStatus = "developing"
	WorkflowReviewing        WorkflowStatus = "reviewing"
	WorkflowTesting          WorkflowStatus = "testing"
	WorkflowSecurityAudit    WorkflowStatus = "security_audit"
	WorkflowAwaitingApproval WorkflowStatus = "awaiting_approval"
	WorkflowCompleted        WorkflowStatus = "completed"
	WorkflowFailed           WorkflowStatus = "failed"
	WorkflowCanceled         WorkflowStatus = "canceled"
)

// NewWorkflow cria um novo workflow com identificador único.
func NewWorkflow(task Task) (Workflow, error) {
	idBytes := make([]byte, 16)

	if _, err := rand.Read(idBytes); err != nil {
		return Workflow{}, err
	}

	now := time.Now().UTC()

	task.Status = TaskPending

	return Workflow{
		ID:        hex.EncodeToString(idBytes),
		Task:      task,
		Status:    WorkflowPending,
		Attempts:  0,
		CreatedAt: now,
		UpdatedAt: now,
	}, nil
}

// SetStatus atualiza o estado e a data da última modificação.
func (w *Workflow) SetStatus(status WorkflowStatus) {
	w.Status = status
	w.UpdatedAt = time.Now().UTC()
}
