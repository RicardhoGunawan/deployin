//go:build integration

package feature_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/process"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/services"
	"app/tests"
)

// Run with: go test -tags integration ./tests/feature -run Docker
func TestDockerDeploysAndRemovesARealContainer(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	engine := services.From(ctx).Docker
	engine.Network = "paas-test"
	services.From(ctx).Docker = engine

	service := client.Create(factories.Service, func(s *models.Service) { s.Image = "nginx:alpine" })
	client.Create(factories.Domain.For("service", service), func(d *models.Domain) { d.Host = "it.example.com" })
	defer func() {
		if err := actions.DeleteService(ctx, &service, true); err != nil {
			t.Errorf("cleanup: %v", err)
		}
		_, _ = process.Run(ctx, "docker", "network", "rm", engine.Network)
	}()

	for range 2 {
		deployment := models.Deployment{ServiceID: service.ID, TriggerType: "manual", Image: service.Image, Status: models.DeploymentQueued}
		if err := model.Create(ctx, &deployment); err != nil {
			t.Fatal(err)
		}
		client.Attempt(actions.RunDeployment{DeploymentID: deployment.ID}).AssertSucceeded()
		client.AssertDatabaseHas("deployments", db.Values{"id": deployment.ID, "status": "success"})
	}

	containers, err := engine.Containers(ctx, actions.ServiceLabel(&service))
	if err != nil {
		t.Fatal(err)
	}
	if len(containers) != 1 {
		t.Fatalf("expected the redeploy to leave one container, got %v", containers)
	}

	if err := model.Refresh(ctx, &service); err != nil {
		t.Fatal(err)
	}
	if _, err := engine.Stats(ctx, *service.ContainerName); err != nil {
		t.Fatalf("stats: %v", err)
	}
	usage, err := engine.ServiceUsage(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if u, ok := usage[service.ID.String()]; !ok || u.MemBytes == 0 || u.MemLimit == 0 {
		t.Fatalf("expected usage for the service, got %+v", usage)
	}
	if err := actions.StopService(ctx, &service); err != nil {
		t.Fatal(err)
	}
	if status, _, _ := engine.State(ctx, *service.ContainerName); status != "exited" {
		t.Errorf("expected exited after stop, got %q", status)
	}
}

func TestDockerBuildsFromGitAndCancelsARunningBuild(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	engine := services.From(ctx).Docker
	engine.Network = "paas-test"
	services.From(ctx).Docker = engine

	repo := t.TempDir()
	writeRepo(t, repo, "FROM nginx:alpine\nARG GREETING\nRUN echo \"$GREETING\" > /usr/share/nginx/html/greeting.txt\n")

	service := client.Create(factories.Service.State(factories.FromGit), func(s *models.Service) {
		s.GitRepoURL = new(repo)
		s.GitBranch = new("main")
		s.HealthcheckPath = new("/greeting.txt")
	})
	client.Create(factories.EnvVar.For("service", service), func(v *models.EnvVar) {
		v.Key, v.Value, v.IsBuildTime = "GREETING", crypt.NewEncrypted("hello"), true
	})
	defer func() {
		_ = actions.DeleteService(ctx, &service, true)
		images, _ := engine.Images(ctx, actions.ServiceLabel(&service))
		_ = engine.RemoveImages(ctx, images...)
		_, _ = process.Run(ctx, "docker", "network", "rm", engine.Network)
	}()

	built := queuedDeployment(t, ctx, service.ID, "")
	client.Attempt(actions.RunDeployment{DeploymentID: built.ID}).AssertSucceeded()
	client.AssertDatabaseHas("deployments", db.Values{"id": built.ID, "status": "success", "commit_message": "initial"})

	writeRepo(t, repo, "FROM alpine\nRUN sleep 60\n")
	slow := queuedDeployment(t, ctx, service.ID, "")
	go func() {
		time.Sleep(4 * time.Second)
		_, _ = actions.CancelDeployment(ctx, &slow)
	}()

	started := time.Now()
	client.Attempt(actions.RunDeployment{DeploymentID: slow.ID}).AssertSucceeded()
	if took := time.Since(started); took > 30*time.Second {
		t.Errorf("cancel took %s", took)
	}
	client.AssertDatabaseHas("deployments", db.Values{"id": slow.ID, "status": "canceled"})

	if err := model.Refresh(ctx, &service); err != nil {
		t.Fatal(err)
	}
	if *service.ContainerName != built.Container(&service) {
		t.Errorf("the canceled build must keep the running container, got %s", *service.ContainerName)
	}
}

func writeRepo(t *testing.T, dir, dockerfile string) {
	t.Helper()

	if err := os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte(dockerfile), 0o644); err != nil {
		t.Fatal(err)
	}
	message := "initial"
	if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
		message = "slow"
	} else if out, err := exec.Command("git", "-C", dir, "init", "-b", "main").CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
	for _, args := range [][]string{{"add", "."}, {"-c", "user.name=t", "-c", "user.email=t@t", "commit", "-m", message}} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatal(string(out))
		}
	}
}
