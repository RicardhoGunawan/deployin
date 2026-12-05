//go:build integration

package feature_test

import (
	"testing"

	"go.laravel.com/model"
	"go.laravel.com/process"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/services"
	"app/tests"
)

func TestServicesReachTheirEnvironmentByNameAndNothingElse(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	engine := services.From(ctx).Docker
	engine.Network = "paas-test"
	services.From(ctx).Docker = engine

	production := client.Create(factories.Environment)
	other := client.Create(factories.Environment)
	var deployed []models.Service
	defer func() {
		for _, svc := range deployed {
			_ = actions.DeleteService(ctx, &svc, false)
		}
		for _, network := range []string{production.ID.String(), other.ID.String()} {
			_, _ = process.Run(ctx, "docker", "network", "rm", "paas-env-"+network)
		}
		_, _ = process.Run(ctx, "docker", "network", "rm", engine.Network)
	}()
	deploy := func(environmentID any, name, image, start string) models.Service {
		svc := client.Create(factories.Service, func(s *models.Service) {
			s.EnvironmentID = production.ID
			if environmentID != nil {
				s.EnvironmentID = other.ID
			}
			s.Name, s.Image, s.InternalPort = name, image, nil
			if start != "" {
				s.StartCommand = &start
			}
		})
		deployment := models.Deployment{ServiceID: svc.ID, TriggerType: "manual", Image: image, Status: models.DeploymentQueued}
		if err := model.Create(ctx, &deployment); err != nil {
			t.Fatal(err)
		}
		client.Attempt(actions.RunDeployment{DeploymentID: deployment.ID}).AssertSucceeded()
		if err := model.Refresh(ctx, &svc); err != nil {
			t.Fatal(err)
		}
		deployed = append(deployed, svc)
		return svc
	}

	deploy(nil, "web", "nginx:alpine", "")
	neighbour := deploy(nil, "probe", "alpine:3.21", "sleep 300")
	outsider := deploy(true, "probe", "alpine:3.21", "sleep 300")

	if _, err := process.Run(ctx, "docker", "exec", *neighbour.ContainerName, "wget", "-qO-", "-T", "5", "http://web"); err != nil {
		t.Fatalf("a service of the same environment should reach web by name: %v", err)
	}
	if res, _ := process.Run(ctx, "docker", "exec", *outsider.ContainerName, "wget", "-qO-", "-T", "3", "http://web"); res.Successful() {
		t.Fatal("a service of another environment must not reach web")
	}
}

func TestReplicasAllStartAndARedeployReplacesThemAll(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	engine := services.From(ctx).Docker
	engine.Network = "paas-test"
	services.From(ctx).Docker = engine

	service := client.Create(factories.Service, func(s *models.Service) { s.Image, s.Replicas = "nginx:alpine", 3 })
	client.Create(factories.Domain.For("service", service))
	defer func() {
		_ = actions.DeleteService(ctx, &service, false)
		_, _ = process.Run(ctx, "docker", "network", "rm", engine.Network)
	}()

	var first []string
	for round := range 2 {
		deployment := models.Deployment{ServiceID: service.ID, TriggerType: "manual", Image: service.Image, Status: models.DeploymentQueued}
		if err := model.Create(ctx, &deployment); err != nil {
			t.Fatal(err)
		}
		client.Attempt(actions.RunDeployment{DeploymentID: deployment.ID}).AssertSucceeded()

		containers, err := engine.Containers(ctx, actions.ServiceLabel(&service))
		if err != nil || len(containers) != 3 {
			t.Fatalf("round %d: expected 3 replicas, got %v (%v)", round, containers, err)
		}
		for _, name := range first {
			for _, now := range containers {
				if name == now {
					t.Fatalf("expected the redeploy to replace %s", name)
				}
			}
		}
		first = containers
	}

	if err := model.Refresh(ctx, &service); err != nil {
		t.Fatal(err)
	}
	if err := actions.StopService(ctx, &service); err != nil {
		t.Fatal(err)
	}
	res, _ := process.Run(ctx, "docker", "ps", "-q", "--filter", "label="+actions.ServiceLabel(&service))
	if res.Output != "" {
		t.Fatalf("expected every replica stopped, got %q", res.Output)
	}
}
