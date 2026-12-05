//go:build integration

package feature_test

import (
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/process"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/services"
	"app/tests"
)

func TestDockerRunsAComposeStackAndRemovesItWithItsVolumes(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	engine := services.From(ctx).Docker
	engine.Network = "paas-test"
	services.From(ctx).Docker = engine

	compose := `services:
  web:
    image: nginx:alpine
    environment:
      GREETING: ${GREETING}
    volumes:
      - html:/usr/share/nginx/html
  cache:
    image: redis:7-alpine
volumes:
  html:
`
	service := client.Create(factories.Service, func(s *models.Service) {
		s.SourceType, s.Image, s.ComposeFile = models.SourceCompose, "", &compose
	})
	client.Create(factories.Domain.For("service", service), func(d *models.Domain) {
		d.Host, d.Port, d.ComposeService = "stack.example.com", new(int64(80)), new("web")
	})
	client.Create(factories.EnvVar.For("service", service), func(v *models.EnvVar) { v.Key = "GREETING"; v.Value.Value = "hello" })
	defer func() {
		_ = actions.DeleteService(ctx, &service, true)
		_, _ = process.Run(ctx, "docker", "network", "rm", engine.Network)
	}()

	deployment, err := actions.Deploy(ctx, &service, nil, "manual")
	if err != nil {
		t.Fatal(err)
	}
	client.Attempt(actions.RunDeployment{DeploymentID: deployment.ID}).AssertSucceeded()
	client.AssertDatabaseHas("deployments", db.Values{"id": deployment.ID, "status": "success"})

	containers, err := engine.Containers(ctx, actions.ServiceLabel(&service))
	if err != nil || len(containers) != 2 {
		t.Fatalf("expected two labeled containers, got %v (%v)", containers, err)
	}
	web := service.Slug() + "-web-1"
	res, err := process.Run(ctx, "docker", "inspect", "-f", "{{json .Config.Env}} {{json .Config.Labels}} {{json .NetworkSettings.Networks}}", web)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"GREETING=hello", "Host(`stack.example.com`)", `"paas-test"`} {
		if !strings.Contains(res.Output, want) {
			t.Errorf("expected %s on the web container, got %s", want, res.Output)
		}
	}
	if err := engine.CheckHTTP(ctx, service.NetworkName(), web, 80, "/"); err != nil {
		t.Fatalf("the proxy network can't reach the web service: %v", err)
	}

	if err := model.Refresh(ctx, &service); err != nil {
		t.Fatal(err)
	}
	if err := actions.StopService(ctx, &service); err != nil {
		t.Fatal(err)
	}
	if err := actions.DeleteService(ctx, &service, true); err != nil {
		t.Fatal(err)
	}
	if res, _ := process.Run(ctx, "docker", "volume", "ls", "-q", "--filter", "name="+service.Slug()); strings.TrimSpace(res.Output) != "" {
		t.Fatalf("expected the stack's volumes removed, got %s", res.Output)
	}
}
