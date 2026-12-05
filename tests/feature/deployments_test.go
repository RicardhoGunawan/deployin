package feature_test

import (
	"context"
	"slices"
	"strings"
	"testing"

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

func TestDeployingQueuesADeployment(t *testing.T) {
	client := tests.New(t)
	queued := queuetest.New(client)
	member := client.Create(factories.Membership)
	service := client.Create(factories.Service.For("environment", factories.Environment.For("project", factories.Project.For("team", member.Team))))

	client.ActingAs(member.User).Post("/services/"+service.ID.String()+"/deployments", nil).AssertRedirectContains("/deployments/")

	client.AssertDatabaseHas("deployments", db.Values{"service_id": service.ID, "status": "queued", "trigger_type": "manual", "image": "nginx:alpine"})
	queued.AssertPushed(func(job queuetest.Job[actions.RunDeployment]) bool { return true })

	client.ActingAs(member.User).Post("/services/"+service.ID.String()+"/deployments", nil).AssertInvalid("deployment")
}

func TestViewersCannotDeploy(t *testing.T) {
	client := tests.New(t)
	queued := queuetest.New(client)
	viewer := client.Create(factories.Membership.State(factories.Role(models.RoleViewer)))
	service := client.Create(factories.Service.For("environment", factories.Environment.For("project", factories.Project.For("team", viewer.Team))))

	client.ActingAs(viewer.User).Post("/services/"+service.ID.String()+"/deployments", nil).AssertForbidden()
	queued.AssertNothingPushed()
}

func TestRunningADeploymentStartsTheNewContainerAndRemovesTheOld(t *testing.T) {
	client := tests.New(t)
	processes := processtest.New(client).
		Respond("docker inspect *", processtest.Result{Output: "running \n"}).
		Respond("docker ps *", processtest.Result{Output: "old-container\n"})
	service := client.Create(factories.Service)
	client.Create(factories.Domain.For("service", service), func(d *models.Domain) { d.Host = "shop.example.com" })
	client.Create(factories.EnvVar.For("service", service), func(v *models.EnvVar) { v.Key = "SECRET"; v.Value.Value = "hunter2" })
	deployment := models.Deployment{ServiceID: service.ID, TriggerType: "manual", Image: "nginx:alpine", Status: models.DeploymentQueued}
	if err := model.Create(client.Context(), &deployment); err != nil {
		t.Fatal(err)
	}

	client.Attempt(actions.RunDeployment{DeploymentID: deployment.ID}).AssertSucceeded()

	container := deployment.Container(&service)
	processes.AssertRan("docker pull nginx:alpine")
	processes.AssertRanWhere(func(cmd *process.Command) bool {
		return cmd.Program == "docker" && cmd.Args[0] == "run" &&
			slices.Contains(cmd.Args, container) &&
			slices.Contains(cmd.Args, "traefik.http.routers.d"+strings.ReplaceAll(mustDomainID(t, client, service), "-", "")+".rule=Host(`shop.example.com`)") &&
			!slices.ContainsFunc(cmd.Args, func(arg string) bool { return strings.Contains(arg, "hunter2") })
	})
	processes.AssertRan("docker rm -f old-container")
	client.AssertDatabaseHas("deployments", db.Values{"id": deployment.ID, "status": "success"})
	client.AssertDatabaseHas("services", db.Values{"id": service.ID, "status": "running", "container_name": container})
}

func TestAFailedDeploymentKeepsTheOldContainer(t *testing.T) {
	client := tests.New(t)
	processes := processtest.New(client).
		Respond("docker inspect *", processtest.Result{Output: "exited \n"})
	service := client.Create(factories.Service.State(factories.Deployed))
	deployment := models.Deployment{ServiceID: service.ID, TriggerType: "manual", Image: "nginx:alpine", Status: models.DeploymentQueued}
	if err := model.Create(client.Context(), &deployment); err != nil {
		t.Fatal(err)
	}

	client.Attempt(actions.RunDeployment{DeploymentID: deployment.ID}).AssertSucceeded()

	container := deployment.Container(&service)
	processes.AssertRan("docker rm -f " + container)
	processes.AssertNotRan("docker rm -f " + *service.ContainerName)
	client.AssertDatabaseHas("deployments", db.Values{"id": deployment.ID, "status": "failed"})
	client.AssertDatabaseHas("services", db.Values{"id": service.ID, "status": "running", "container_name": *service.ContainerName})
}

func mustDomainID(t *testing.T, client interface{ Context() context.Context }, service models.Service) string {
	t.Helper()

	domain, err := model.Query[models.Domain]().WhereEq("service_id", service.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	return domain.ID.String()
}
