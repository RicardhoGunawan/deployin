package feature_test

import (
	"net/url"
	"strconv"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/processtest"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestServicesCanBeCreatedFromAnImage(t *testing.T) {
	client := tests.New(t)
	member := client.Create(factories.Membership)
	environment := client.Create(factories.Environment.For("project", factories.Project.For("team", member.Team)))

	client.ActingAs(member.User).Post("/environments/"+environment.ID.String()+"/services", url.Values{
		"name":          {"web"},
		"source_type":   {"image"},
		"image":         {"nginx:1.27-alpine"},
		"internal_port": {"80"},
	}).AssertRedirectContains("/services/")

	client.AssertDatabaseHas("services", db.Values{"environment_id": environment.ID, "image": "nginx:1.27-alpine", "status": "created"})
}

func TestServiceImagesCannotLookLikeDockerFlags(t *testing.T) {
	client := tests.New(t)
	member := client.Create(factories.Membership)
	environment := client.Create(factories.Environment.For("project", factories.Project.For("team", member.Team)))

	client.ActingAs(member.User).Post("/environments/"+environment.ID.String()+"/services", url.Values{
		"name":        {"web"},
		"source_type": {"image"},
		"image":       {"--privileged"},
	}).AssertInvalid("image")
}

func TestTheServicePageHidesSecretValues(t *testing.T) {
	client := tests.New(t)
	member := client.Create(factories.Membership)
	service := client.Create(factories.Service.For("environment", factories.Environment.For("project", factories.Project.For("team", member.Team))))
	plain := client.Create(factories.EnvVar.For("service", service), func(v *models.EnvVar) { v.Key = "PLAIN" })
	secret := client.Create(factories.EnvVar.For("service", service), func(v *models.EnvVar) { v.Key = "TOKEN"; v.IsSecret = true })

	client.ActingAs(member.User).Get("/services/"+service.ID.String()).
		AssertInertia("Services/Show").
		AssertProp("envValues."+itoa(plain.ID), plain.Value.Value).
		AssertPropMissing("envValues." + itoa(secret.ID))
}

func TestEnvVarsAreStoredEncryptedAndMarkTheServiceForRedeploy(t *testing.T) {
	client := tests.New(t)
	member := client.Create(factories.Membership)
	service := client.Create(factories.Service.For("environment", factories.Environment.For("project", factories.Project.For("team", member.Team))))

	client.ActingAs(member.User).Post("/services/"+service.ID.String()+"/env-vars", url.Values{
		"dotenv":    {"# comment\nDB_HOST=db\nexport API_KEY=\"s3cret\"\n"},
		"is_secret": {"1"},
	}).AssertRedirect("/services/" + service.ID.String())

	raw, err := db.Table("env_vars").WhereEq("key", "API_KEY").Value[string](client.Context(), "value")
	if err != nil {
		t.Fatal(err)
	}
	if raw == "s3cret" {
		t.Error("expected the env var to be encrypted at rest")
	}

	stored, err := model.Query[models.EnvVar]().WhereEq("key", "API_KEY").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if stored.Value.Value != "s3cret" || !stored.IsSecret {
		t.Errorf("unexpected env var %q secret=%v", stored.Value.Value, stored.IsSecret)
	}
	client.AssertDatabaseHas("services", db.Values{"id": service.ID, "needs_redeploy": true})

	client.ActingAs(member.User).Post("/services/"+service.ID.String()+"/env-vars", url.Values{"dotenv": {"not a pair"}}).AssertInvalid("dotenv")
}

func TestDomainsAreValidated(t *testing.T) {
	client := tests.New(t)
	member := client.Create(factories.Membership)
	service := client.Create(factories.Service.For("environment", factories.Environment.For("project", factories.Project.For("team", member.Team))))

	client.ActingAs(member.User).Post("/services/"+service.ID.String()+"/domains", url.Values{"host": {"app.example.com`) || Host(`evil.com"}}).AssertInvalid("host")

	client.ActingAs(member.User).Post("/services/"+service.ID.String()+"/domains", url.Values{"host": {"App.Example.com"}, "https_enabled": {"1"}}).AssertRedirect("/services/" + service.ID.String())
	client.AssertDatabaseHas("domains", db.Values{"service_id": service.ID, "host": "app.example.com", "path_prefix": "/", "https_enabled": true})
}

func TestStoppingAServiceStopsItsContainer(t *testing.T) {
	client := tests.New(t)
	processes := processtest.New(client)
	member := client.Create(factories.Membership)
	service := client.Create(factories.Service.For("environment", factories.Environment.For("project", factories.Project.For("team", member.Team))).State(factories.Deployed))

	client.ActingAs(member.User).Delete("/services/" + service.ID.String() + "/running").AssertRedirect("/services/" + service.ID.String())

	processes.AssertRan("docker stop " + *service.ContainerName)
	client.AssertDatabaseHas("services", db.Values{"id": service.ID, "status": "stopped"})
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "service.stopped", "subject_id": service.ID.String()})
}

func TestServicesOfAnotherTeamCannotBeControlled(t *testing.T) {
	client := tests.New(t)
	processes := processtest.New(client)
	member := client.Create(factories.Membership)
	other := client.Create(factories.Service.State(factories.Deployed))

	client.ActingAs(member.User).Get("/services/" + other.ID.String()).AssertNotFound()
	client.ActingAs(member.User).Delete("/services/" + other.ID.String() + "/running").AssertNotFound()
	client.ActingAs(member.User).Delete("/services/" + other.ID.String()).AssertNotFound()
	client.ActingAs(member.User).Post("/services/"+other.ID.String()+"/env-vars", url.Values{"key": {"A"}, "value": {"b"}}).AssertNotFound()

	processes.AssertNothingRan()
}

func TestDeletingAServiceRemovesItsContainers(t *testing.T) {
	client := tests.New(t)
	processes := processtest.New(client).
		Respond("docker ps *", processtest.Result{Output: "web-1\nweb-2\n"})
	member := client.Create(factories.Membership)
	service := client.Create(factories.Service.For("environment", factories.Environment.For("project", factories.Project.For("team", member.Team))))

	client.ActingAs(member.User).Delete("/services/" + service.ID.String()).AssertRedirect("/projects/" + service.Environment.ProjectID.String())

	processes.AssertRan("docker rm -f web-1 web-2")
	client.AssertModelMissing(&service)
}

func itoa(id int64) string {
	return strconv.FormatInt(id, 10)
}
