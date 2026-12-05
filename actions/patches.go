package actions

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"go.laravel.com/model"

	"app/models"
)

// applyPatches edits the cloned code through an os.Root, so neither the path nor a symlink in the repository can reach outside dir.
func applyPatches(ctx context.Context, svc *models.Service, dir string, log deploymentLog) error {
	owner := svc.ID
	if svc.PreviewOf != nil {
		owner = *svc.PreviewOf
	}
	patches, err := model.Query[models.ServicePatch]().WhereEq("service_id", owner).WhereEq("enabled", true).OrderBy("file_path").Get(ctx)
	if err != nil || len(patches) == 0 {
		return err
	}

	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()

	for _, p := range patches {
		log.Printf("Applying patch: %s %s\n", p.Type, p.FilePath)
		if err := applyPatch(root, &p); err != nil {
			return fmt.Errorf("patch %s: %w", p.FilePath, err)
		}
	}

	return nil
}

func applyPatch(root *os.Root, p *models.ServicePatch) error {
	switch p.Type {
	case models.PatchDelete:
		if err := root.Remove(p.FilePath); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	case models.PatchUpdate:
		if _, err := root.Stat(p.FilePath); err != nil {
			return err
		}
	}
	if err := root.MkdirAll(filepath.Dir(p.FilePath), 0o755); err != nil {
		return err
	}

	return root.WriteFile(p.FilePath, []byte(p.Content), 0o644)
}
