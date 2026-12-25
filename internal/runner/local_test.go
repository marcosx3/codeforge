package runner

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/marcosx3/codeforge/internal/domain"
)

type fakeCommandResult struct {
	output   string
	duration time.Duration
	err      error
}

type fakeCommandExecutor struct {
	results []fakeCommandResult
	calls   []string
}

func (f *fakeCommandExecutor) Run(
	ctx context.Context,
	dir string,
	name string,
	args ...string,
) (string, time.Duration, error) {
	command := name + " " + strings.Join(args, " ")
	f.calls = append(f.calls, command)

	index := len(f.calls) - 1

	if index >= len(f.results) {
		return "", 0, errors.New("no fake result configured")
	}

	result := f.results[index]

	return result.output, result.duration, result.err
}

func createWorkspace(t *testing.T) string {
	t.Helper()

	path, err := os.MkdirTemp("", "codeforge-runner-*")
	if err != nil {
		t.Fatalf("failed to create workspace: %v", err)
	}

	t.Cleanup(func() {
		os.RemoveAll(path)
	})

	return path
}

func TestLocalTestRunnerSuccessfulChecks(t *testing.T) {
	executor := &fakeCommandExecutor{
		results: []fakeCommandResult{
			{output: ""},
			{output: ""},
		},
	}

	runner := NewLocalTestRunnerWithExecutor(
		LocalRunnerConfig{},
		executor,
	)

	report, err := runner.Run(
		context.Background(),
		createWorkspace(t),
	)

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if len(report.Checks) != 3 {
		t.Fatalf("expected 3 checks, got %d", len(report.Checks))
	}

	if report.Checks[0].Status != domain.CheckPassed {
		t.Fatal("expected gofmt to pass")
	}

	if report.Checks[1].Status != domain.CheckPassed {
		t.Fatal("expected go vet to pass")
	}

	if report.Checks[2].Status != domain.CheckSkipped {
		t.Fatal("expected go test to be skipped")
	}

	if report.AllPassed() {
		t.Fatal("report with skipped checks must not be considered fully approved")
	}
}

func TestLocalTestRunnerDetectsFormattingProblems(t *testing.T) {
	executor := &fakeCommandExecutor{
		results: []fakeCommandResult{
			{
				output: "internal/example/example.go\n",
			},
			{
				output: "",
			},
		},
	}

	runner := NewLocalTestRunnerWithExecutor(
		LocalRunnerConfig{},
		executor,
	)

	report, err := runner.Run(
		context.Background(),
		createWorkspace(t),
	)

	if err != nil {
		t.Fatalf("expected no execution error, got %v", err)
	}

	if report.Checks[0].Status != domain.CheckFailed {
		t.Fatal("expected gofmt to fail when files are not formatted")
	}

	if report.Checks[0].Error == "" {
		t.Fatal("expected formatting error description")
	}
}

func TestLocalTestRunnerDetectsVetFailure(t *testing.T) {
	executor := &fakeCommandExecutor{
		results: []fakeCommandResult{
			{output: ""},
			{
				output: "example.go:10:2: unreachable code",
				err:    errors.New("exit status 1"),
			},
		},
	}

	runner := NewLocalTestRunnerWithExecutor(
		LocalRunnerConfig{},
		executor,
	)

	report, err := runner.Run(
		context.Background(),
		createWorkspace(t),
	)

	if err != nil {
		t.Fatalf("expected no execution error, got %v", err)
	}

	if report.Checks[1].Status != domain.CheckFailed {
		t.Fatal("expected go vet to fail")
	}
}

func TestLocalTestRunnerExecutesGoTestWhenEnabled(t *testing.T) {
	executor := &fakeCommandExecutor{
		results: []fakeCommandResult{
			{output: ""},
			{output: ""},
			{output: "ok example"},
		},
	}

	runner := NewLocalTestRunnerWithExecutor(
		LocalRunnerConfig{
			EnableGoTest: true,
		},
		executor,
	)

	report, err := runner.Run(
		context.Background(),
		createWorkspace(t),
	)

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if len(report.Checks) != 3 {
		t.Fatalf("expected 3 checks, got %d", len(report.Checks))
	}

	if report.Checks[2].Status != domain.CheckPassed {
		t.Fatal("expected go test to pass")
	}

	if len(executor.calls) != 3 {
		t.Fatalf("expected 3 commands, got %d", len(executor.calls))
	}
}

func TestLocalTestRunnerRejectsEmptyWorkspacePath(t *testing.T) {
	runner := NewLocalTestRunner(LocalRunnerConfig{})

	_, err := runner.Run(
		context.Background(),
		"",
	)

	if err == nil {
		t.Fatal("expected error for empty workspace path")
	}
}

func TestLocalTestRunnerRejectsInvalidWorkspace(t *testing.T) {
	runner := NewLocalTestRunner(LocalRunnerConfig{})

	_, err := runner.Run(
		context.Background(),
		"workspace-that-does-not-exist",
	)

	if err == nil {
		t.Fatal("expected error for invalid workspace")
	}
}

func TestLocalTestRunnerRejectsFileAsWorkspace(t *testing.T) {
	file, err := os.CreateTemp("", "codeforge-workspace-*")
	if err != nil {
		t.Fatal(err)
	}

	filePath := file.Name()
	file.Close()

	t.Cleanup(func() {
		os.Remove(filePath)
	})

	runner := NewLocalTestRunner(LocalRunnerConfig{})

	_, err = runner.Run(
		context.Background(),
		filePath,
	)

	if err == nil {
		t.Fatal("expected error when workspace is a file")
	}
}

func TestLocalTestRunnerHandlesCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	executor := &fakeCommandExecutor{}

	runner := NewLocalTestRunnerWithExecutor(
		LocalRunnerConfig{},
		executor,
	)

	_, err := runner.Run(
		ctx,
		createWorkspace(t),
	)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}

	if len(executor.calls) != 0 {
		t.Fatal("expected no commands to execute")
	}
}
