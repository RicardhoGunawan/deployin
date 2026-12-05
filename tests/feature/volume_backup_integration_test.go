//go:build integration

package feature_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"io"
	"testing"

	"go.laravel.com/process"

	"app/services"
	"app/tests"
)

// Run with: go test -tags integration ./tests/feature -run DockerArchives
func TestDockerArchivesARealVolumeReadOnly(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	volume := "paas-test-archive"
	t.Cleanup(func() { _, _ = process.Run(ctx, "docker", "volume", "rm", "-f", volume) })
	if _, err := process.EnsureSuccessful().Run(ctx, "docker", "run", "--rm", "--volume", volume+":/v", "alpine:3.22", "sh", "-c", "mkdir -p /v/uploads && echo hello > /v/uploads/a.txt"); err != nil {
		t.Fatal(err)
	}

	var archive bytes.Buffer
	if err := services.From(ctx).Docker.ArchiveVolume(ctx, volume, &archive); err != nil {
		t.Fatal(err)
	}

	gz, err := gzip.NewReader(&archive)
	if err != nil {
		t.Fatal(err)
	}
	files := tar.NewReader(gz)
	for {
		header, err := files.Next()
		if err == io.EOF {
			t.Fatal("the archive has no uploads/a.txt")
		}
		if err != nil {
			t.Fatal(err)
		}
		if header.Name == "./uploads/a.txt" {
			data, _ := io.ReadAll(files)
			if string(data) != "hello\n" {
				t.Fatalf("unexpected content %q", data)
			}
			return
		}
	}
}
