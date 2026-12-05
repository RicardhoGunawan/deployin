package feature_test

import (
	"net/url"
	"os"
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

func TestServiceNamesAreUniqueHostnamesWithinAnEnvironment(t *testing.T) {
	client := tests.New(t)
	queuetest.New(client)
	member := client.Create(factories.Membership)
	environment := client.Create(factories.Environment.For("project", factories.Project.For("team", member.Team)))
	path := "/environments/" + environment.ID.String()

	client.ActingAs(member.User).Post(path+"/services", url.Values{"name": {"API"}, "source_type": {"image"}, "image": {"nginx:alpine"}}).AssertRedirectContains("/services/")
	client.ActingAs(member.User).Post(path+"/services", url.Values{"name": {"api"}, "source_type": {"image"}, "image": {"nginx:alpine"}}).AssertInvalid("name")
	client.ActingAs(member.User).Post(path+"/databases", url.Values{"name": {"Api"}, "engine": {"redis"}}).AssertInvalid("name")
}

func TestSharedVariablesAndReferencesReachTheContainer(t *testing.T) {
	client := tests.New(t)
	queuetest.New(client)
	var envFile string
	processes := processtest.New(client).Respond("docker inspect *", processtest.Result{Output: "running \n"}).Respond("docker run -d *", processtest.AnswerFunc(func(cmd *process.Command) processtest.Answer {
		for i, arg := range cmd.Args {
			if arg == "--env-file" {
				data, _ := os.ReadFile(cmd.Args[i+1])
				envFile = string(data)
			}
		}
		return processtest.Result{}
	}))
	member := client.Create(factories.Membership)
	environment := client.Create(factories.Environment.For("project", factories.Project.For("team", member.Team)))
	database, err := actions.CreateDatabase(client.Context(), &environment, nil, "postgres", "postgres", nil, actions.DatabaseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	api := client.Create(factories.Service, func(s *models.Service) { s.EnvironmentID = environment.ID; s.Name = "api" })

	client.ActingAs(member.User).Post("/environments/"+environment.ID.String()+"/shared-env-vars", url.Values{"key": {"REGION"}, "value": {"sg"}}).
		AssertRedirect("/projects/" + environment.ProjectID.String())
	client.AssertDatabaseHas("services", db.Values{"id": api.ID, "needs_redeploy": true})
	client.ActingAs(member.User).Post("/services/"+api.ID.String()+"/env-vars", url.Values{"key": {"DATABASE_URL"}, "value": {"${{postgres.DATABASE_URL}}"}})

	deployment, err := actions.Deploy(client.Context(), &api, nil, "manual")
	if err != nil {
		t.Fatal(err)
	}
	client.Attempt(actions.RunDeployment{DeploymentID: deployment.ID}).AssertSucceeded()

	if !strings.Contains(envFile, "REGION=sg") || !strings.Contains(envFile, "DATABASE_URL=postgres://app:") || !strings.Contains(envFile, "@postgres:5432/app") {
		t.Fatalf("expected shared and referenced values, got %q", envFile)
	}
	processes.AssertRanWhere(func(cmd *process.Command) bool {
		line := cmd.String()
		return strings.HasPrefix(line, "docker run -d") && strings.Contains(line, "name="+api.NetworkName()+",alias=api,")
	})
	if database.Hostname() != "postgres" {
		t.Fatalf("expected the database reachable as postgres, got %s", database.Hostname())
	}

	// An unknown reference fails the deployment rather than starting the app with a broken value.
	client.ActingAs(member.User).Post("/services/"+api.ID.String()+"/env-vars", url.Values{"key": {"BROKEN"}, "value": {"${{nope.URL}}"}})
	failed, err := actions.Deploy(client.Context(), &api, nil, "manual")
	if err != nil {
		t.Fatal(err)
	}
	client.Attempt(actions.RunDeployment{DeploymentID: failed.ID})
	client.AssertDatabaseHas("deployments", db.Values{"id": failed.ID, "status": "failed"})
}

func TestCloningAnEnvironmentCopiesServicesWithFreshDatabasesAndDeployAllQueuesThem(t *testing.T) {
	client := tests.New(t)
	queued := queuetest.New(client)
	member := client.Create(factories.Membership)
	environment := client.Create(factories.Environment.For("project", factories.Project.For("team", member.Team)))
	database, err := actions.CreateDatabase(client.Context(), &environment, nil, "postgres", "postgres", nil, actions.DatabaseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	api := client.Create(factories.Service.State(factories.Deployed), func(s *models.Service) { s.EnvironmentID = environment.ID; s.Name = "api" })
	client.Create(factories.EnvVar.For("service", api), func(v *models.EnvVar) { v.Key = "DATABASE_URL"; v.Value.Value = "${{postgres.DATABASE_URL}}" })
	client.Create(factories.Domain.For("service", api))
	if err := model.Create(client.Context(), &models.SharedEnvVar{EnvironmentID: environment.ID, Key: "REGION"}); err != nil {
		t.Fatal(err)
	}
	if err := model.Create(client.Context(), &models.ScheduledTask{ServiceID: api.ID, Name: "clean", Cron: "* * * * *", Command: "true"}); err != nil {
		t.Fatal(err)
	}

	client.ActingAs(member.User).Post("/environments/"+environment.ID.String()+"/clones", url.Values{"name": {"production"}}).AssertInvalid("name")
	client.ActingAs(member.User).Post("/environments/"+environment.ID.String()+"/clones", url.Values{"name": {"staging"}}).
		AssertRedirect("/projects/" + environment.ProjectID.String())

	staging, err := model.Query[models.Environment]().WhereEq("name", "staging").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	copies, err := model.Query[models.Service]().With("env_vars", "domains").WhereEq("environment_id", staging.ID).Get(client.Context())
	if err != nil || len(copies) != 2 {
		t.Fatalf("expected two services in the copy, got %d (%v)", len(copies), err)
	}
	for _, copy := range copies {
		if copy.Status != models.ServiceCreated || len(copy.Domains) != 0 {
			t.Errorf("expected %s undeployed and without domains", copy.Name)
		}
		if copy.DatabaseEngine != nil && (copy.VolumeName == nil || *copy.VolumeName == *database.VolumeName) {
			t.Errorf("expected the copied database to get its own volume")
		}
	}
	client.AssertDatabaseHas("shared_env_vars", db.Values{"environment_id": staging.ID, "key": "REGION"})
	client.AssertDatabaseCount("scheduled_tasks", 2)
	queued.AssertPushedTimes[actions.RunDeployment](1) // only the original database's creation

	client.ActingAs(member.User).Post("/environments/"+staging.ID.String()+"/deployments", nil).AssertRedirect("/projects/" + staging.ProjectID.String())
	queued.AssertPushedTimes[actions.RunDeployment](3)
}

func TestEnvironmentVariablesAreReplacedFromOneTextBlockKeepingSecrets(t *testing.T) {
	client := tests.New(t)
	member := client.Create(factories.Membership)
	viewer := client.Create(factories.Membership.State(factories.Role(models.RoleViewer)).For("team", member.Team))
	environment := client.Create(factories.Environment.For("project", factories.Project.For("team", member.Team)))
	path := "/environments/" + environment.ID.String()
	client.ActingAs(member.User).Post(path+"/shared-env-vars", url.Values{"key": {"OLD"}, "value": {"x"}, "is_secret": {"0"}})
	client.ActingAs(member.User).Post(path+"/shared-env-vars", url.Values{"key": {"TOKEN"}, "value": {"s3cret"}, "is_secret": {"1"}})

	client.ActingAs(viewer.User).Put(path+"/shared-env", url.Values{"env": {"A=1"}}).AssertForbidden()
	client.ActingAs(member.User).Put(path+"/shared-env", url.Values{"env": {"not a line"}}).AssertInvalid("env")
	client.ActingAs(member.User).Put(path+"/shared-env", url.Values{"env": {"# comment\nREGION=sg\nAPI_URL=\"https://api\"\n"}}).
		AssertRedirect("/projects/" + environment.ProjectID.String())

	vars, err := model.Query[models.SharedEnvVar]().WhereEq("environment_id", environment.ID).OrderBy("key").Get(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, v := range vars {
		got[v.Key] = v.Value.Value
	}
	if len(got) != 3 || got["REGION"] != "sg" || got["API_URL"] != "https://api" || got["TOKEN"] != "s3cret" {
		t.Fatalf("expected OLD gone, the pasted ones set and the secret kept, got %v", got)
	}
}

func TestServiceEnvironmentTabReplacesPlainVariablesAndBuildArgs(t *testing.T) {
	client := tests.New(t)
	member := client.Create(factories.Membership)
	viewer := client.Create(factories.Membership.State(factories.Role(models.RoleViewer)).For("team", member.Team))
	environment := client.Create(factories.Environment.For("project", factories.Project.For("team", member.Team)))
	api := client.Create(factories.Service, func(s *models.Service) { s.EnvironmentID = environment.ID; s.Name = "api" })
	path := "/services/" + api.ID.String()
	client.ActingAs(member.User).Post(path+"/env-vars", url.Values{"key": {"OLD"}, "value": {"x"}})
	client.ActingAs(member.User).Post(path+"/env-vars", url.Values{"key": {"TOKEN"}, "value": {"s3cret"}, "is_secret": {"1"}})

	client.ActingAs(viewer.User).Put(path+"/env", url.Values{"env": {"A=1"}}).AssertForbidden()
	client.ActingAs(member.User).Put(path+"/env", url.Values{"env": {"A=1"}, "build_args": {"A=2"}}).AssertInvalid("build_args")
	client.ActingAs(member.User).Put(path+"/env", url.Values{"env": {"PORT=3000\nNODE_ENV=production"}, "build_args": {"NPM_TOKEN=abc"}}).
		AssertRedirect(path)

	vars, err := model.Query[models.EnvVar]().WhereEq("service_id", api.ID).Get(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, v := range vars {
		got[v.Key] = v.Value.Value
		if v.Key == "NPM_TOKEN" != v.IsBuildTime {
			t.Fatalf("expected only NPM_TOKEN at build time, got %s build=%v", v.Key, v.IsBuildTime)
		}
	}
	if len(got) != 4 || got["PORT"] != "3000" || got["NODE_ENV"] != "production" || got["NPM_TOKEN"] != "abc" || got["TOKEN"] != "s3cret" {
		t.Fatalf("expected OLD gone, new ones set and the secret kept, got %v", got)
	}
}
