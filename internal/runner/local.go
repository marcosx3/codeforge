package runner

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/marcosx3/codeforge/internal/domain"
)

// CommandExecutor abstrai a execução de comandos externos.
// Isso permite testar o Runner sem executar processos reais.
type CommandExecutor interface {
	Run(
		ctx context.Context,
		dir string,
		name string,
		args ...string,
	) (string, time.Duration, error)
}

// OSCommandExecutor executa comandos no sistema operacional.
type OSCommandExecutor struct{}

func (e *OSCommandExecutor) Run(
	ctx context.Context,
	dir string,
	name string,
	args ...string,
) (string, time.Duration, error) {
	start := time.Now()

	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir

	output, err := cmd.CombinedOutput()

	duration := time.Since(start)

	return string(output), duration, err
}

// LocalRunnerConfig configura o TestRunner.
type LocalRunnerConfig struct {
	// Timeout máximo para cada comando.
	Timeout time.Duration

	// Habilita a execução de go test.
	// Deve permanecer false até existir isolamento adequado.
	EnableGoTest bool
}

// LocalTestRunner executa verificações automatizadas
// dentro de um Workspace.
type LocalTestRunner struct {
	executor CommandExecutor
	config   LocalRunnerConfig
}

// NewLocalTestRunner cria um TestRunner concreto.
func NewLocalTestRunner(config LocalRunnerConfig) *LocalTestRunner {
	return &LocalTestRunner{
		executor: &OSCommandExecutor{},
		config:   config,
	}
}

// NewLocalTestRunnerWithExecutor permite injetar um executor,
// principalmente para testes automatizados.
func NewLocalTestRunnerWithExecutor(
	config LocalRunnerConfig,
	executor CommandExecutor,
) *LocalTestRunner {
	return &LocalTestRunner{
		executor: executor,
		config:   config,
	}
}

// Run executa as verificações configuradas no Workspace.
func (r *LocalTestRunner) Run(
	ctx context.Context,
	workspacePath string,
) (domain.TestReport, error) {
	startedAt := time.Now()

	report := domain.TestReport{
		Checks:    make([]domain.CheckResult, 0, 3),
		StartedAt: startedAt,
	}

	if err := ctx.Err(); err != nil {
		report.FinishedAt = time.Now()
		return report, err
	}

	if r == nil || r.executor == nil {
		report.FinishedAt = time.Now()
		return report, errors.New("test runner não configurado")
	}

	if strings.TrimSpace(workspacePath) == "" {
		report.FinishedAt = time.Now()
		return report, errors.New("workspace path não informado")
	}

	info, err := os.Stat(workspacePath)
	if err != nil {
		report.FinishedAt = time.Now()
		return report, err
	}

	if !info.IsDir() {
		report.FinishedAt = time.Now()
		return report, errors.New("workspace path não é um diretório")
	}

	// 1. Verifica a formatação do código Go.
	formatResult := r.runCheck(
		ctx,
		workspacePath,
		"gofmt",
		"-l",
		".",
	)

	if formatResult.Status == domain.CheckPassed &&
		strings.TrimSpace(formatResult.Output) != "" {
		formatResult.Status = domain.CheckFailed
		formatResult.Error = "existem arquivos Go que precisam ser formatados"
	}

	report.Checks = append(report.Checks, formatResult)

	if err := ctx.Err(); err != nil {
		report.FinishedAt = time.Now()
		return report, err
	}

	// 2. Executa análise estática.
	vetResult := r.runCheck(
		ctx,
		workspacePath,
		"go",
		"vet",
		"./...",
	)

	report.Checks = append(report.Checks, vetResult)

	if err := ctx.Err(); err != nil {
		report.FinishedAt = time.Now()
		return report, err
	}

	// 3. Executa testes somente quando explicitamente habilitado.
	if r.config.EnableGoTest {
		testResult := r.runCheck(
			ctx,
			workspacePath,
			"go",
			"test",
			"./...",
		)

		report.Checks = append(report.Checks, testResult)
	} else {
		report.Checks = append(report.Checks, domain.CheckResult{
			Name:   "go test ./...",
			Status: domain.CheckSkipped,
			Output: "Execução desabilitada: requer isolamento do código gerado.",
		})
	}

	report.FinishedAt = time.Now()

	return report, nil
}

// runCheck executa um comando com limite de tempo.
func (r *LocalTestRunner) runCheck(
	ctx context.Context,
	workspacePath string,
	name string,
	args ...string,
) domain.CheckResult {
	checkName := name + " " + strings.Join(args, " ")

	timeout := r.config.Timeout
	if timeout <= 0 {
		timeout = 2 * time.Minute
	}

	commandCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	output, duration, err := r.executor.Run(
		commandCtx,
		workspacePath,
		name,
		args...,
	)

	result := domain.CheckResult{
		Name:     checkName,
		Status:   domain.CheckPassed,
		Output:   output,
		Duration: duration,
	}

	if err != nil {
		result.Status = domain.CheckFailed
		result.Error = err.Error()
	}

	return result
}
