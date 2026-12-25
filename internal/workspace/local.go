package workspace

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/marcosx3/codeforge/internal/domain"
)

var (
	ErrInvalidPath = errors.New("caminho inválido")
	ErrSymlink     = errors.New("links simbólicos não são permitidos")
)

type LocalWorkspaceFactory struct {
	baseDir string
}

type LocalWorkspace struct {
	root string
}

func NewLocalWorkspaceFactory(baseDir string) (*LocalWorkspaceFactory, error) {
	if strings.TrimSpace(baseDir) == "" {
		return nil, errors.New("diretório base não informado")
	}

	absDir, err := filepath.Abs(baseDir)
	if err != nil {
		return nil, fmt.Errorf("resolver diretório base: %w", err)
	}

	if err := os.MkdirAll(absDir, 0755); err != nil {
		return nil, fmt.Errorf("criar diretório base: %w", err)
	}

	absDir, err = filepath.EvalSymlinks(absDir)
	if err != nil {
		return nil, fmt.Errorf("resolver links do diretório base: %w", err)
	}

	return &LocalWorkspaceFactory{
		baseDir: absDir,
	}, nil
}

func (f *LocalWorkspaceFactory) Create(
	ctx context.Context,
	workflowID string,
) (Workspace, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if !validWorkflowID(workflowID) {
		return nil, fmt.Errorf("%w: ID do workflow", ErrInvalidPath)
	}

	root := filepath.Join(f.baseDir, workflowID)

	if err := os.Mkdir(root, 0755); err != nil {
		return nil, fmt.Errorf("criar workspace: %w", err)
	}

	return &LocalWorkspace{
		root: root,
	}, nil
}

func (w *LocalWorkspace) Root() string {
	return w.root
}

func (w *LocalWorkspace) WriteFiles(
	ctx context.Context,
	files []domain.GeneratedFile,
) error {
	seen := make(map[string]struct{})

	for _, file := range files {
		if err := ctx.Err(); err != nil {
			return err
		}

		target, relativePath, err := w.resolvePath(file.Path)
		if err != nil {
			return err
		}

		if _, exists := seen[relativePath]; exists {
			return fmt.Errorf(
				"%w: arquivo duplicado: %s",
				ErrInvalidPath,
				file.Path,
			)
		}

		seen[relativePath] = struct{}{}

		if err := w.ensureParentDirectories(relativePath); err != nil {
			return err
		}

		info, err := os.Lstat(target)

		if err == nil && info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%w: %s", ErrSymlink, file.Path)
		}

		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("verificar arquivo %s: %w", file.Path, err)
		}

		if err := ctx.Err(); err != nil {
			return err
		}

		if err := os.WriteFile(target, []byte(file.Content), 0644); err != nil {
			return fmt.Errorf("gravar arquivo %s: %w", file.Path, err)
		}
	}

	return nil
}

// ReplaceFiles substitui o conjunto inteiro de arquivos do workspace.
//
// Os arquivos são preparados em um diretório temporário. O workspace atual
// só é movido depois que todos os arquivos novos foram preparados.
func (w *LocalWorkspace) ReplaceFiles(
	ctx context.Context,
	files []domain.GeneratedFile,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	info, err := os.Lstat(w.root)
	if err != nil {
		return fmt.Errorf("verificar raiz do workspace: %w", err)
	}

	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return fmt.Errorf(
			"%w: raiz do workspace não é um diretório seguro",
			ErrInvalidPath,
		)
	}

	parent := filepath.Dir(w.root)

	// Prepara a nova versão em um diretório temporário.
	stageRoot, err := os.MkdirTemp(parent, ".codeforge-stage-")
	if err != nil {
		return fmt.Errorf("criar diretório temporário: %w", err)
	}

	defer os.RemoveAll(stageRoot)

	stagedWorkspace := &LocalWorkspace{
		root: stageRoot,
	}

	// Se algum arquivo for inválido, o workspace original permanece intacto.
	if err := stagedWorkspace.WriteFiles(ctx, files); err != nil {
		return fmt.Errorf("preparar novos arquivos: %w", err)
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	// Reserva um caminho para o backup.
	backupRoot, err := os.MkdirTemp(parent, ".codeforge-backup-")
	if err != nil {
		return fmt.Errorf("criar diretório de backup: %w", err)
	}

	if err := os.Remove(backupRoot); err != nil {
		return fmt.Errorf("preparar caminho do backup: %w", err)
	}

	// Move o workspace atual para o backup.
	if err := os.Rename(w.root, backupRoot); err != nil {
		return fmt.Errorf("mover workspace atual para backup: %w", err)
	}

	// Publica a nova versão.
	if err := os.Rename(stageRoot, w.root); err != nil {
		rollbackErr := os.Rename(backupRoot, w.root)

		if rollbackErr != nil {
			return fmt.Errorf(
				"publicar novo workspace: %w; restaurar backup: %v",
				err,
				rollbackErr,
			)
		}

		return fmt.Errorf("publicar novo workspace: %w", err)
	}

	// A nova versão já está publicada. Remove a versão anterior.
	if err := os.RemoveAll(backupRoot); err != nil {
		return fmt.Errorf(
			"workspace atualizado, mas não foi possível remover o backup %s: %w",
			backupRoot,
			err,
		)
	}

	return nil
}

func (w *LocalWorkspace) ReadFile(
	ctx context.Context,
	filePath string,
) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}

	target, relativePath, err := w.resolvePath(filePath)
	if err != nil {
		return "", err
	}

	if err := w.checkExistingPath(relativePath); err != nil {
		return "", err
	}

	content, err := os.ReadFile(target)
	if err != nil {
		return "", fmt.Errorf("ler arquivo %s: %w", filePath, err)
	}

	return string(content), nil
}

func (w *LocalWorkspace) ListFiles(
	ctx context.Context,
) ([]string, error) {
	var files []string

	err := filepath.WalkDir(
		w.root,
		func(
			currentPath string,
			entry fs.DirEntry,
			walkErr error,
		) error {
			if err := ctx.Err(); err != nil {
				return err
			}

			if walkErr != nil {
				return walkErr
			}

			if entry.Type()&os.ModeSymlink != 0 {
				return fmt.Errorf("%w: %s", ErrSymlink, currentPath)
			}

			if entry.IsDir() {
				return nil
			}

			relativePath, err := filepath.Rel(w.root, currentPath)
			if err != nil {
				return err
			}

			files = append(files, filepath.ToSlash(relativePath))

			return nil
		},
	)

	if err != nil {
		return nil, fmt.Errorf("listar arquivos do workspace: %w", err)
	}

	return files, nil
}

func (w *LocalWorkspace) Cleanup(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	info, err := os.Lstat(w.root)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}

		return fmt.Errorf("verificar workspace: %w", err)
	}

	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return fmt.Errorf(
			"%w: raiz do workspace não é um diretório seguro",
			ErrInvalidPath,
		)
	}

	if err := os.RemoveAll(w.root); err != nil {
		return fmt.Errorf("remover workspace: %w", err)
	}

	return nil
}

func (w *LocalWorkspace) resolvePath(
	filePath string,
) (string, string, error) {
	if strings.TrimSpace(filePath) == "" ||
		strings.ContainsRune(filePath, '\x00') {
		return "", "", fmt.Errorf(
			"%w: caminho vazio ou inválido",
			ErrInvalidPath,
		)
	}

	normalized := strings.ReplaceAll(filePath, "\\", "/")

	if strings.HasPrefix(normalized, "/") {
		return "", "", fmt.Errorf(
			"%w: caminhos absolutos não são permitidos: %s",
			ErrInvalidPath,
			filePath,
		)
	}

	if len(normalized) >= 2 &&
		((normalized[0] >= 'a' && normalized[0] <= 'z') ||
			(normalized[0] >= 'A' && normalized[0] <= 'Z')) &&
		normalized[1] == ':' {
		return "", "", fmt.Errorf(
			"%w: caminhos com unidade não são permitidos: %s",
			ErrInvalidPath,
			filePath,
		)
	}

	cleaned := filepath.Clean(filepath.FromSlash(normalized))

	if filepath.IsAbs(cleaned) || filepath.VolumeName(cleaned) != "" {
		return "", "", fmt.Errorf(
			"%w: caminhos absolutos não são permitidos: %s",
			ErrInvalidPath,
			filePath,
		)
	}

	if cleaned == "." ||
		cleaned == ".." ||
		strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
		return "", "", fmt.Errorf(
			"%w: caminho fora do workspace: %s",
			ErrInvalidPath,
			filePath,
		)
	}

	target := filepath.Join(w.root, cleaned)

	relative, err := filepath.Rel(w.root, target)
	if err != nil {
		return "", "", fmt.Errorf("%w: %s", ErrInvalidPath, filePath)
	}

	if relative == ".." ||
		strings.HasPrefix(relative, ".."+string(filepath.Separator)) ||
		filepath.IsAbs(relative) {
		return "", "", fmt.Errorf(
			"%w: caminho fora do workspace: %s",
			ErrInvalidPath,
			filePath,
		)
	}

	return target, filepath.ToSlash(relative), nil
}

func (w *LocalWorkspace) ensureParentDirectories(
	relativePath string,
) error {
	parent := filepath.Dir(relativePath)

	if parent == "." {
		return nil
	}

	current := w.root

	for _, segment := range strings.Split(
		parent,
		string(filepath.Separator),
	) {
		current = filepath.Join(current, segment)

		info, err := os.Lstat(current)

		if errors.Is(err, fs.ErrNotExist) {
			if err := os.Mkdir(current, 0755); err != nil {
				return fmt.Errorf("criar diretório %s: %w", current, err)
			}

			continue
		}

		if err != nil {
			return fmt.Errorf("verificar diretório %s: %w", current, err)
		}

		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%w: %s", ErrSymlink, current)
		}

		if !info.IsDir() {
			return fmt.Errorf(
				"%w: componente não é diretório: %s",
				ErrInvalidPath,
				current,
			)
		}
	}

	return nil
}

func (w *LocalWorkspace) checkExistingPath(relativePath string) error {
	current := w.root

	segments := strings.Split(
		filepath.FromSlash(relativePath),
		string(filepath.Separator),
	)

	for _, segment := range segments {
		current = filepath.Join(current, segment)

		info, err := os.Lstat(current)
		if err != nil {
			return fmt.Errorf("verificar caminho %s: %w", current, err)
		}

		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%w: %s", ErrSymlink, current)
		}
	}

	return nil
}

func validWorkflowID(id string) bool {
	if id == "" || id == "." || id == ".." {
		return false
	}

	for _, char := range id {
		if (char >= 'a' && char <= 'z') ||
			(char >= 'A' && char <= 'Z') ||
			(char >= '0' && char <= '9') ||
			char == '-' ||
			char == '_' {
			continue
		}

		return false
	}

	return true
}
