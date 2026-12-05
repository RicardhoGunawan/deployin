//go:build integration

package feature_test

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/process"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestATerminalRunsCommandsInTheRealContainerAndIsAudited(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	name := "paas-terminal-it"
	if _, err := process.Run(ctx, "docker", "run", "-d", "--rm", "--name", name, "alpine:3.21", "sleep", "120"); err != nil {
		t.Fatal(err)
	}
	defer process.Run(ctx, "docker", "rm", "-f", name)

	admin := client.Create(factories.Membership.State(factories.Role(models.RoleAdmin)))
	service := client.Create(factories.Service.For("environment", factories.Environment.For("project", factories.Project.For("team", admin.Team))), func(s *models.Service) {
		s.Status, s.ContainerName = models.ServiceRunning, &name
	})

	as := client.ActingAs(admin.User)
	id := as.PostJSON("/services/"+service.ID.String()+"/terminals", map[string]any{}).AssertOK().JSON[map[string]string]()["id"]
	as.PutJSON("/terminals/"+id, map[string]any{"cols": 120, "rows": 40}).AssertNoContent()
	as.PutJSON("/terminals/"+id, map[string]any{"data": "\x1b[1;5R"})
	time.Sleep(300 * time.Millisecond) // ash reads the cursor reply before it takes keystrokes, as a person would wait for the prompt
	as.PutJSON("/terminals/"+id, map[string]any{"data": "echo marker-$((40+2)); stty size; exit\n"}).AssertNoContent()

	stream := as.Get("/terminals/" + id).AssertOK().Body
	var output strings.Builder
	for line := range strings.SplitSeq(stream, "\n") {
		if data, ok := strings.CutPrefix(line, "data: "); ok && data != "closed" {
			decoded, _ := base64.StdEncoding.DecodeString(data)
			output.Write(decoded)
		}
	}
	if !strings.Contains(output.String(), "marker-42") || !strings.Contains(output.String(), "40 120") {
		t.Fatalf("expected the command's output in a 120x40 TTY, got %q", output.String())
	}
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "terminal.opened"})
	as.GetJSON("/terminals/" + id).AssertNotFound()
}
