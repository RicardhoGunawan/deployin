package docker

import (
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// TestAttachGivesAnInteractiveTTY needs a local Docker daemon, and skips without one.
func TestAttachGivesAnInteractiveTTY(t *testing.T) {
	if exec.Command("docker", "info").Run() != nil {
		t.Skip("no docker daemon")
	}
	name := "paas-exec-test"
	if out, err := exec.Command("docker", "run", "-d", "--rm", "--name", name, "alpine:3.21", "sleep", "60").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	defer exec.Command("docker", "rm", "-f", name).Run()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	session, err := Engine{}.Attach(ctx, name)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if err := session.Resize(ctx, 100, 30); err != nil {
		t.Fatal(err)
	}
	if _, err := session.Write([]byte("tty; stty size; exit\n")); err != nil {
		t.Fatal(err)
	}

	var out strings.Builder
	buf := make([]byte, 4096)
	for !strings.Contains(out.String(), "30 100") {
		n, err := session.Read(buf)
		out.Write(buf[:n])
		if err != nil {
			t.Fatalf("expected a TTY sized 30x100, got %q (%v)", out.String(), err)
		}
	}
	if !strings.Contains(out.String(), "/dev/pts/") {
		t.Fatalf("expected a pseudo-terminal, got %q", out.String())
	}
}
