package domain

import "time"

// CheckStatus representa o resultado de uma verificação.
type CheckStatus string

const (
	CheckPassed  CheckStatus = "passed"
	CheckFailed  CheckStatus = "failed"
	CheckSkipped CheckStatus = "skipped"
)

// CheckResult representa o resultado de uma verificação individual.
type CheckResult struct {
	Name     string        `json:"name"`
	Status   CheckStatus   `json:"status"`
	Output   string        `json:"output,omitempty"`
	Error    string        `json:"error,omitempty"`
	Duration time.Duration `json:"duration"`
}

// TestReport reúne os resultados de todas as verificações
// realizadas durante uma execução.
type TestReport struct {
	Checks     []CheckResult `json:"checks"`
	StartedAt  time.Time     `json:"started_at"`
	FinishedAt time.Time     `json:"finished_at"`
}

// AllPassed informa se todas as verificações foram aprovadas.
//
// Um relatório vazio ou com verificações ignoradas não é considerado aprovado.
func (r TestReport) AllPassed() bool {
	if len(r.Checks) == 0 {
		return false
	}

	for _, check := range r.Checks {
		if check.Status != CheckPassed {
			return false
		}
	}

	return true
}

// HasFailures informa se pelo menos uma verificação falhou.
func (r TestReport) HasFailures() bool {
	for _, check := range r.Checks {
		if check.Status == CheckFailed {
			return true
		}
	}

	return false
}
