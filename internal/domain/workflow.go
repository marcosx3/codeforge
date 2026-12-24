package domain

import "time"

type Workflow struct {
	ID        string
	Task      Task
	Status    WorkflowStatus
	Attempts  int
	CreatedAt time.Time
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
)
