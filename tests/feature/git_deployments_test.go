package feature_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"uuid"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/process"
	"go.laravel.com/processtest"
	"go.laravel.com/queuetest"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestServicesCanBeCreatedFromAGitRepository(t *testing.T) {
	client := tests.New(t)
	member := client.Create(factories.Membership)
	environment := client.Create(factories.Environment.For("project", factories.Project.For("team", member.Team)))

	client.ActingAs(member.User).Post("/environments/"+environment.ID.String()+"/services", url.Values{
		"name":         {"shop"},
		"source_type":  {"git"},
		"git_repo_url": {"https://github.com/acme/shop.git"},
		"git_branch":   {"main"},
		"git_token":    {"ghp_secret"},
	}).AssertRedirectContains("/services/")

	service, err := model.Query[models.Service]().WhereEq("name", "shop").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if service.SourceType != "git" || service.GitToken == nil || service.GitToken.Value != "ghp_secret" || service.WebhookSecret == nil {
		t.Errorf("unexpected service %+v", service)
	}
}

func TestGitSourcesAreValidated(t *testing.T) {
	client := tests.New(t)
	member := client.Create(factories.Membership)
	environment := client.Create(factories.Environment.For("project", factories.Project.For("team", member.Team)))

	client.ActingAs(member.User).Post("/environments/"+environment.ID.String()+"/services", url.Values{
		"name":         {"shop"},
		"source_type":  {"git"},
		"git_repo_url": {"file:///etc"},
		"git_branch":   {"--upload-pack=evil"},
	}).AssertInvalid("git_repo_url", "git_branch")
}

func TestBuildPathsMustStayInsideTheRepository(t *testing.T) {
	client := tests.New(t)
	member := client.Create(factories.Membership)
	service := client.Create(factories.Service.For("environment", factories.Environment.For("project", factories.Project.For("team", member.Team))).State(factories.FromGit))

	client.ActingAs(member.User).Put("/services/"+service.ID.String()+"/source", url.Values{
		"source_type":  {"git"},
		"git_repo_url": {"https://github.com/acme/shop.git"},
		"git_branch":   {"main"},
		"build_path":   {"../../etc"},
	}).AssertInvalid("build_path")
	client.ActingAs(member.User).Put("/services/"+service.ID.String(), url.Values{
		"dockerfile_path": {"/Dockerfile"},
		"restart_policy":  {"always"},
	}).AssertInvalid("dockerfile_path")
}

func TestBuildingFromGitClonesBuildsAndRecordsTheCommit(t *testing.T) {
	client := tests.New(t)
	processes := processtest.New(client).
		Respond("git -C *", processtest.Result{Output: "abc123\nFix checkout\n"}).
		Respond("docker inspect *", processtest.Result{Output: "running \n"})
	service := client.Create(factories.Service.State(factories.FromGit), func(s *models.Service) {
		s.GitToken = new(crypt.NewEncrypted("ghp_secret"))
	})
	client.Create(factories.EnvVar.For("service", service), func(v *models.EnvVar) {
		v.Key, v.Value, v.IsBuildTime = "NPM_TOKEN", crypt.NewEncrypted("npm-secret"), true
	})
	deployment := queuedDeployment(t, client.Context(), service.ID, "")

	client.Attempt(actions.RunDeployment{DeploymentID: deployment.ID}).AssertSucceeded()

	tag := deployment.ImageTag(&service)
	processes.AssertRanWhere(func(cmd *process.Command) bool {
		return cmd.Program == "git" && cmd.Args[0] == "clone" &&
			slices.Contains(cmd.Args, "https://github.com/acme/shop.git") &&
			strings.Contains(cmd.Env["GIT_CONFIG_VALUE_0"], "Authorization: Basic ") &&
			!slices.ContainsFunc(cmd.Args, func(arg string) bool { return strings.Contains(arg, "ghp_secret") })
	})
	processes.AssertRanWhere(func(cmd *process.Command) bool {
		return cmd.Program == "docker" && cmd.Args[0] == "build" &&
			slices.Contains(cmd.Args, tag) &&
			slices.Contains(cmd.Args, "NPM_TOKEN") &&
			cmd.Env["NPM_TOKEN"] == "npm-secret" &&
			!slices.ContainsFunc(cmd.Args, func(arg string) bool { return strings.Contains(arg, "npm-secret") })
	})
	processes.AssertNotRan("docker pull " + tag)
	client.AssertDatabaseHas("deployments", db.Values{"id": deployment.ID, "status": "success", "image": tag, "commit_sha": "abc123", "commit_message": "Fix checkout"})
}

func TestRollingBackRedeploysTheEarlierImageWithoutBuilding(t *testing.T) {
	client := tests.New(t)
	member := client.Create(factories.Membership)
	queued := queuetest.New(client)
	service := client.Create(factories.Service.For("environment", factories.Environment.For("project", factories.Project.For("team", member.Team))).State(factories.FromGit))
	target := queuedDeployment(t, client.Context(), service.ID, "paas/shop:old")
	if err := model.Update(client.Context(), &target, db.Values{"status": models.DeploymentSuccess, "commit_sha": "abc123"}); err != nil {
		t.Fatal(err)
	}

	client.ActingAs(member.User).Post("/deployments/"+target.ID.String()+"/rollback", nil).AssertRedirectContains("/deployments/")

	client.AssertDatabaseHas("deployments", db.Values{"trigger_type": "rollback", "image": "paas/shop:old", "rollback_of": target.ID, "status": "queued", "commit_sha": "abc123"})
	queued.AssertPushed(func(job queuetest.Job[actions.RunDeployment]) bool { return job.Job.DeploymentID != target.ID })

	processes := processtest.New(client).Respond("docker inspect *", processtest.Result{Output: "running \n"})
	rollback, err := model.Query[models.Deployment]().WhereEq("trigger_type", "rollback").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	client.Attempt(actions.RunDeployment{DeploymentID: rollback.ID}).AssertSucceeded()

	processes.AssertRanWhere(func(cmd *process.Command) bool {
		return cmd.Program == "docker" && cmd.Args[0] == "run" && slices.Contains(cmd.Args, "paas/shop:old")
	})
	processes.AssertRanWhere(func(cmd *process.Command) bool {
		return cmd.Program != "git" && (len(cmd.Args) == 0 || cmd.Args[0] != "build")
	})
	processes.AssertNotRan("docker pull paas/shop:old")
	client.AssertDatabaseHas("deployments", db.Values{"id": rollback.ID, "status": "success"})
}

func TestFailedDeploymentsCannotBeRolledBackTo(t *testing.T) {
	client := tests.New(t)
	member := client.Create(factories.Membership)
	service := client.Create(factories.Service.For("environment", factories.Environment.For("project", factories.Project.For("team", member.Team))))
	target := queuedDeployment(t, client.Context(), service.ID, "nginx:alpine")
	if err := model.Update(client.Context(), &target, db.Values{"status": models.DeploymentFailed}); err != nil {
		t.Fatal(err)
	}

	client.ActingAs(member.User).Post("/deployments/"+target.ID.String()+"/rollback", nil).AssertInvalid("deployment")
}

func TestCancelingAQueuedDeploymentStopsItFromRunning(t *testing.T) {
	client := tests.New(t)
	member := client.Create(factories.Membership)
	service := client.Create(factories.Service.For("environment", factories.Environment.For("project", factories.Project.For("team", member.Team))))
	deployment := queuedDeployment(t, client.Context(), service.ID, "nginx:alpine")
	processes := processtest.New(client)

	client.ActingAs(member.User).Post("/deployments/"+deployment.ID.String()+"/cancellation", nil).AssertRedirect("/deployments/" + deployment.ID.String())
	client.AssertDatabaseHas("deployments", db.Values{"id": deployment.ID, "status": "canceled"})

	client.Attempt(actions.RunDeployment{DeploymentID: deployment.ID}).AssertSucceeded()
	processes.AssertNothingRan()

	client.ActingAs(member.User).Post("/deployments/"+deployment.ID.String()+"/cancellation", nil).AssertInvalid("deployment")
}

func TestASignedPushToTheBranchDeploys(t *testing.T) {
	client := tests.New(t)
	queued := queuetest.New(client)
	service := client.Create(factories.Service.State(factories.FromGit))
	body := `{"ref":"refs/heads/main"}`

	client.WithHeader("X-Hub-Signature-256", "sha256="+sign(body, "webhook-secret")).
		PostBody("/api/webhooks/"+service.ID.String(), "application/json", []byte(body)).
		AssertStatus(http.StatusAccepted)

	client.AssertDatabaseHas("deployments", db.Values{"service_id": service.ID, "trigger_type": "webhook", "status": "queued"})
	queued.AssertPushed(func(job queuetest.Job[actions.RunDeployment]) bool { return true })
}

func TestWebhooksWithABadSignatureAreRejected(t *testing.T) {
	client := tests.New(t)
	queued := queuetest.New(client)
	service := client.Create(factories.Service.State(factories.FromGit))
	body := `{"ref":"refs/heads/main"}`

	client.WithHeader("X-Hub-Signature-256", "sha256="+sign(body, "wrong-secret")).
		PostBody("/api/webhooks/"+service.ID.String(), "application/json", []byte(body)).
		AssertNotFound()
	client.WithHeader("X-Gitlab-Token", "wrong-secret").
		PostBody("/api/webhooks/"+service.ID.String(), "application/json", []byte(body)).
		AssertNotFound()

	queued.AssertNothingPushed()
}

func TestWebhooksForOtherBranchesAreIgnored(t *testing.T) {
	client := tests.New(t)
	queued := queuetest.New(client)
	service := client.Create(factories.Service.State(factories.FromGit))
	body := `{"ref":"refs/heads/feature"}`

	client.WithHeader("X-Gitlab-Token", "webhook-secret").
		PostBody("/api/webhooks/"+service.ID.String(), "application/json", []byte(body)).
		AssertOK()

	queued.AssertNothingPushed()
}

func sign(body, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(body))

	return hex.EncodeToString(mac.Sum(nil))
}

func queuedDeployment(t *testing.T, ctx context.Context, serviceID uuid.UUID, image string) models.Deployment {
	t.Helper()

	deployment := models.Deployment{ServiceID: serviceID, TriggerType: "manual", Image: image, Status: models.DeploymentQueued}
	if err := model.Create(ctx, &deployment); err != nil {
		t.Fatal(err)
	}

	return deployment
}
