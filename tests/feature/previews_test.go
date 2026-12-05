package feature_test

import (
	"fmt"
	"net/http"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/processtest"
	"go.laravel.com/queuetest"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/tests"
)

func prEvent(action string, number int, head, headRepo string) string {
	return fmt.Sprintf(`{"action":%q,"number":%d,"pull_request":{"head":{"ref":%q,"repo":{"full_name":%q}},"base":{"ref":"main","repo":{"full_name":"acme/shop"}}}}`,
		action, number, head, headRepo)
}

func TestPullRequestsGetAPreviewThatIsRemovedWhenTheyClose(t *testing.T) {
	client := tests.New(t)
	queued := queuetest.New(client)
	processtest.New(client).Respond("docker ps *", processtest.Result{Output: ""})
	service := client.Create(factories.Service.State(factories.FromGit), func(s *models.Service) { s.PreviewsEnabled = true })
	client.Create(factories.EnvVar.For("service", service), func(v *models.EnvVar) { v.Key = "API_KEY"; v.Value.Value = "s3cret" })
	if err := models.SetSetting(client.Context(), models.SettingBaseDomain, "apps.example.com"); err != nil {
		t.Fatal(err)
	}
	url := "/api/webhooks/" + service.ID.String()
	send := func(body string) int {
		res := client.WithHeader("X-GitHub-Event", "pull_request").WithHeader("X-Hub-Signature-256", "sha256="+sign(body, "webhook-secret")).
			PostBody(url, "application/json", []byte(body))
		return res.Status
	}

	if code := send(prEvent("opened", 7, "feature/login", "acme/shop")); code != http.StatusAccepted {
		t.Fatalf("expected 202, got %d", code)
	}
	preview, err := model.Query[models.Service]().WhereEq("preview_of", service.ID).WhereEq("pr_number", 7).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if *preview.GitBranch != "feature/login" || preview.AutoDeploy || preview.WebhookSecret != nil {
		t.Fatalf("unexpected preview %+v", preview)
	}
	client.AssertDatabaseHas("env_vars", db.Values{"service_id": preview.ID, "key": "API_KEY"})
	client.AssertDatabaseHas("domains", db.Values{"service_id": preview.ID, "host": preview.Slug() + ".apps.example.com"})
	queued.AssertPushedTimes[actions.RunDeployment](1)

	// A new push to the PR redeploys the same preview.
	client.AssertDatabaseCount("services", 2)
	if _, err := model.Query[models.Deployment]().WhereEq("service_id", preview.ID).Update(client.Context(), db.Values{"status": "success"}); err != nil {
		t.Fatal(err)
	}
	send(prEvent("synchronize", 7, "feature/login", "acme/shop"))
	client.AssertDatabaseCount("services", 2)
	queued.AssertPushedTimes[actions.RunDeployment](2)

	send(prEvent("closed", 7, "feature/login", "acme/shop"))
	client.AssertDatabaseMissing("services", db.Values{"id": preview.ID})
}

func TestForkPullRequestsAndDisabledServicesGetNoPreview(t *testing.T) {
	client := tests.New(t)
	queued := queuetest.New(client)
	enabled := client.Create(factories.Service.State(factories.FromGit), func(s *models.Service) { s.PreviewsEnabled = true })
	disabled := client.Create(factories.Service.State(factories.FromGit))

	for _, c := range []struct {
		service models.Service
		body    string
	}{
		{enabled, prEvent("opened", 1, "main", "mallory/shop")},
		{enabled, prEvent("opened", 2, "--upload-pack=touch /tmp/x", "acme/shop")},
		{disabled, prEvent("opened", 3, "feature", "acme/shop")},
	} {
		res := client.WithHeader("X-GitHub-Event", "pull_request").WithHeader("X-Hub-Signature-256", "sha256="+sign(c.body, "webhook-secret")).
			PostBody("/api/webhooks/"+c.service.ID.String(), "application/json", []byte(c.body))
		if res.Status != http.StatusOK {
			t.Errorf("expected no preview for %s", c.body)
		}
	}
	client.AssertDatabaseCount("services", 2)
	queued.AssertNothingPushed()
}
