package actions

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func writeZip(t *testing.T, files map[string]string, symlink string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "code.zip")
	out, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(out)
	for name, body := range files {
		f, _ := w.Create(name)
		_, _ = f.Write([]byte(body))
	}
	if symlink != "" {
		header := &zip.FileHeader{Name: symlink}
		header.SetMode(os.ModeSymlink | 0o777)
		f, _ := w.CreateHeader(header)
		_, _ = f.Write([]byte("/etc/passwd"))
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	out.Close()

	return path
}

func TestExtractDropStripsTheSingleRootFolder(t *testing.T) {
	dir := t.TempDir()
	sha, err := ExtractDrop(writeZip(t, map[string]string{"shop-main/Dockerfile": "FROM nginx", "shop-main/src/app.js": "x"}, ""), dir)
	if err != nil || len(sha) != 12 {
		t.Fatalf("extract: %v %q", err, sha)
	}
	if _, err := os.Stat(filepath.Join(dir, "Dockerfile")); err != nil {
		t.Fatal("the Dockerfile should sit at the root:", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "src", "app.js")); err != nil {
		t.Fatal(err)
	}
}

func TestExtractDropRefusesEscapesAndLinks(t *testing.T) {
	for name, archive := range map[string]string{
		"parent path": writeZip(t, map[string]string{"Dockerfile": "x", "../evil": "x"}, ""),
		"absolute":    writeZip(t, map[string]string{"Dockerfile": "x", "/etc/evil": "x"}, ""),
		"symlink":     writeZip(t, map[string]string{"Dockerfile": "x"}, "link"),
	} {
		if _, err := ExtractDrop(archive, t.TempDir()); err == nil {
			t.Errorf("%s: expected the zip to be refused", name)
		}
	}
	if _, err := ExtractDrop(filepath.Join(t.TempDir(), "missing.zip"), t.TempDir()); err == nil {
		t.Error("a missing upload must fail")
	}
}
