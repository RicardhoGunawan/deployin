package feature_test

import (
	"net/url"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestAnApplicationStartsWithANameAndGetsItsSourceLater(t *testing.T) {
	client := tests.New(t)
	member := client.Create(factories.Membership)
	environment := client.Create(factories.Environment.For("project", factories.Project.For("team", member.Team)))
	as := client.ActingAs(member.User)

	as.Post("/environments/"+environment.ID.String()+"/services", url.Values{"name": {"web"}, "description": {"Storefront"}}).AssertRedirectContains("/services/")
	service, err := model.Query[models.Service]().WhereEq("environment_id", environment.ID).First(client.Context())
	if err != nil || service.HasSource() || *service.Description != "Storefront" {
		t.Fatalf("expected a service without a source: %+v %v", service, err)
	}
	base := "/services/" + service.ID.String()

	as.Post(base+"/deployments", nil).AssertInvalid("deployment")
	client.AssertDatabaseMissing("deployments", db.Values{"service_id": service.ID})

	as.Put(base+"/source", url.Values{"source_type": {"image"}}).AssertInvalid("image")
	as.Put(base+"/source", url.Values{"source_type": {"git"}, "git_repo_url": {"file:///etc"}, "git_branch": {"main"}}).AssertInvalid("git_repo_url")
	as.Put(base+"/source", url.Values{"source_type": {"git"}, "git_repo_url": {"https://github.com/acme/shop.git"}, "git_branch": {"main"}, "git_token": {"ghp_x"}}).AssertRedirect(base)
	client.AssertDatabaseHas("services", db.Values{"id": service.ID, "source_type": "git", "build_path": ".", "needs_redeploy": true})
	saved, _ := model.Find[models.Service](client.Context(), service.ID)
	if saved.GitToken == nil || saved.GitToken.Value != "ghp_x" {
		t.Fatal("the token must be stored encrypted and readable")
	}

	as.Put(base+"/source", url.Values{"source_type": {"image"}, "image": {"nginx:alpine"}}).AssertRedirect(base)
	client.AssertDatabaseHas("services", db.Values{"id": service.ID, "source_type": "image", "image": "nginx:alpine", "git_repo_url": nil})
	as.Post(base+"/deployments", nil).AssertRedirectContains("/deployments/")
}

func TestDatabasesCanChangeImageButNeverBuildFromGit(t *testing.T) {
	client := tests.New(t)
	member := client.Create(factories.Membership)
	database := client.Create(factories.Service.For("environment", factories.Environment.For("project", factories.Project.For("team", member.Team))).State(factories.Postgres))
	path := "/services/" + database.ID.String() + "/source"

	client.ActingAs(member.User).Put(path, url.Values{"source_type": {"git"}, "git_repo_url": {"https://github.com/a/b.git"}, "git_branch": {"main"}}).AssertInvalid("source_type")
	client.ActingAs(member.User).Put(path, url.Values{"source_type": {"image"}, "image": {"postgres:18-alpine"}}).AssertRedirect("/services/" + database.ID.String())
	client.AssertDatabaseHas("services", db.Values{"id": database.ID, "image": "postgres:18-alpine"})
}
