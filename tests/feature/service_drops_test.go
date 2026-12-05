package feature_test

import (
	"archive/zip"
	"bytes"
	"os"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/queuetest"
	"go.laravel.com/webtest"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/tests"
)

func zipOf(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for name, body := range files {
		f, _ := w.Create(name)
		_, _ = f.Write([]byte(body))
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	return buf.Bytes()
}

func TestUploadingAZipMakesItTheSourceAndDeploys(t *testing.T) {
	t.Setenv("PAAS_DROP_DIR", t.TempDir())
	client := tests.New(t)
	queued := queuetest.New(client)
	member := client.Create(factories.Membership)
	scope := factories.Environment.For("project", factories.Project.For("team", member.Team))
	service := client.Create(factories.Service.For("environment", scope))
	database := client.Create(factories.Service.For("environment", scope).State(factories.Postgres))
	as := client.ActingAs(member.User)
	code := webtest.File{Field: "code", Name: "shop.zip", Content: zipOf(t, map[string]string{"Dockerfile": "FROM nginx"})}

	as.Upload("/services/"+service.ID.String()+"/drops", nil, webtest.FakeFile("code", "shop.zip", 10)).AssertInvalid("code")
	as.Upload("/services/"+database.ID.String()+"/drops", nil, code).AssertInvalid("code")

	as.Upload("/services/"+service.ID.String()+"/drops", map[string][]string{"build_path": {"."}}, code).AssertRedirectContains("/deployments/")
	client.AssertDatabaseHas("services", db.Values{"id": service.ID, "source_type": models.SourceDrop, "git_repo_url": nil})
	client.AssertDatabaseHas("deployments", db.Values{"service_id": service.ID, "trigger_type": "upload", "status": "queued"})
	queued.AssertPushed(func(job queuetest.Job[actions.RunDeployment]) bool { return true })
	if _, err := os.Stat(actions.DropPath(client.Context(), &service)); err != nil {
		t.Fatal("the zip should be kept for redeploys:", err)
	}
}
