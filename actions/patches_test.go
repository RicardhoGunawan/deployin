package actions

import (
	"os"
	"path/filepath"
	"testing"

	"app/models"
)

func TestApplyPatchWritesUpdatesAndDeletesInsideTheRoot(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "app.conf"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "escape")); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()

	steps := []struct {
		patch   models.ServicePatch
		wantErr bool
	}{
		{models.ServicePatch{Type: models.PatchCreate, FilePath: "config/new.env", Content: "A=1"}, false},
		{models.ServicePatch{Type: models.PatchUpdate, FilePath: "app.conf", Content: "new"}, false},
		{models.ServicePatch{Type: models.PatchUpdate, FilePath: "missing.conf", Content: "x"}, true},
		{models.ServicePatch{Type: models.PatchDelete, FilePath: "gone.txt"}, false},
		{models.ServicePatch{Type: models.PatchCreate, FilePath: "escape/pwned", Content: "x"}, true},
	}
	for _, step := range steps {
		if err := applyPatch(root, &step.patch); (err != nil) != step.wantErr {
			t.Errorf("%s %s: error %v, want error %v", step.patch.Type, step.patch.FilePath, err, step.wantErr)
		}
	}

	if data, _ := os.ReadFile(filepath.Join(dir, "config/new.env")); string(data) != "A=1" {
		t.Errorf("expected the created file, got %q", data)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "app.conf")); string(data) != "new" {
		t.Errorf("expected the updated file, got %q", data)
	}
	if _, err := os.Stat(filepath.Join(outside, "pwned")); !os.IsNotExist(err) {
		t.Errorf("a symlink in the code must not let a patch write outside it: %v", err)
	}
}
