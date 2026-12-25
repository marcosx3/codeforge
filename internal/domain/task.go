package domain

import "time"

type Task struct {
	ID          string
	Title       string
	Description string
	Status      TaskStatus
	CreatedAt   time.Time
}
type ImplementationPlan struct {
	Summary        string     `json:"summary"`
	Steps          []PlanStep `json:"steps"`
	FilesToInspect []string   `json:"files_to_inspect"`
	Risks          []string   `json:"risks"`
}

type PlanStep struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Order       int    `json:"order"`
}
type TaskStatus string

const (
	TaskPending   TaskStatus = "pending"
	TaskRunning   TaskStatus = "running"
	TaskCompleted TaskStatus = "completed"
	TaskFailed    TaskStatus = "failed"
)

// Essa estrutura representa um arquivo que o Developer deseja criar ou modificar.
type GeneratedFile struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}
