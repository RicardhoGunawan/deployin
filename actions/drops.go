package actions

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"go.laravel.com/web"

	"app/models"
	"app/services"
)

// An upload unpacks to at most this much, so a small zip bomb can't fill the server's disk.
const (
	dropMaxFiles = 50_000
	dropMaxBytes = 2 << 30
)

func DropPath(ctx context.Context, svc *models.Service) string {
	return filepath.Join(services.From(ctx).DropDir, svc.ID.String()+".zip")
}

// SaveDrop keeps the upload as the service's code, replacing the previous one only once it is fully written.
func SaveDrop(ctx context.Context, svc *models.Service, upload *web.Upload) error {
	target := DropPath(ctx, svc)
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return err
	}
	src, err := upload.Open()
	if err != nil {
		return err
	}
	defer src.Close()
	tmp, err := os.CreateTemp(filepath.Dir(target), "upload-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := io.Copy(tmp, src); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}

	return os.Rename(tmp.Name(), target)
}

// ExtractDrop unpacks the zip into dir and returns a short digest of it, recorded as the deployment's commit. Entries
// that would land outside dir, links, and anything but plain files and folders are refused. A zip whose entries all
// sit in one folder (as GitHub's "Download ZIP" makes) is unpacked from inside that folder.
func ExtractDrop(archive, dir string) (string, error) {
	reader, err := zip.OpenReader(archive)
	if err != nil {
		return "", fmt.Errorf("the upload isn't a readable zip: %w", err)
	}
	defer reader.Close()
	if len(reader.File) > dropMaxFiles {
		return "", fmt.Errorf("the zip holds more than %d files", dropMaxFiles)
	}

	root := commonRoot(reader.File)
	var total int64
	for _, entry := range reader.File {
		name := strings.TrimPrefix(entry.Name, root)
		if name == "" {
			continue
		}
		if !filepath.IsLocal(filepath.FromSlash(name)) {
			return "", fmt.Errorf("%q points outside the upload", entry.Name)
		}
		mode := entry.Mode()
		if !mode.IsDir() && !mode.IsRegular() {
			return "", fmt.Errorf("%q isn't a plain file", entry.Name)
		}
		target := filepath.Join(dir, filepath.FromSlash(name))
		if mode.IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return "", err
			}
			continue
		}
		written, err := extractFile(entry, target, dropMaxBytes-total)
		if err != nil {
			return "", err
		}
		if total += written; total > dropMaxBytes {
			return "", errors.New("the zip unpacks to more than 2 GiB")
		}
	}

	return digest(archive)
}

func extractFile(entry *zip.File, target string, budget int64) (int64, error) {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return 0, err
	}
	src, err := entry.Open()
	if err != nil {
		return 0, err
	}
	defer src.Close()
	dst, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, entry.Mode().Perm()&0o755|0o600)
	if err != nil {
		return 0, err
	}
	defer dst.Close()

	// The size in the zip's header can lie, so the copy itself stops one byte past what's left.
	return io.Copy(dst, io.LimitReader(src, budget+1))
}

func commonRoot(files []*zip.File) string {
	if len(files) == 0 {
		return ""
	}
	first, _, found := strings.Cut(files[0].Name, "/")
	if !found || first == "" {
		return ""
	}
	prefix := first + "/"
	for _, f := range files {
		if !strings.HasPrefix(f.Name, prefix) {
			return ""
		}
	}

	return prefix
}

func digest(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}

	return hex.EncodeToString(hash.Sum(nil))[:12], nil
}
