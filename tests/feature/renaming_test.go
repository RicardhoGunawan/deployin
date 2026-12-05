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

func TestProjectsAreRenamedByOperatorsOnly(t *testing.T) {
	client := tests.New(t)
	member := client.Create(factories.Membership)
	project := client.Create(factories.Project.For("team", member.Team))
	path := "/projects/" + project.ID.String()

	client.ActingAs(member.User).Put(path, url.Values{"name": {""}}).AssertInvalid("name")
	client.ActingAs(member.User).Put(path, url.Values{"name": {"Storefront"}, "description": {"Online shop"}}).AssertRedirect(path)
	client.AssertDatabaseHas("projects", db.Values{"id": project.ID, "name": "Storefront", "description": "Online shop"})
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "project.updated"})

	viewer := client.Create(factories.Membership.State(factories.Role(models.RoleViewer)), func(m *models.Membership) { m.TeamID = member.TeamID })
	client.ActingAs(viewer.User).Put(path, url.Values{"name": {"x"}}).AssertForbidden()
	outsider := client.Create(factories.Membership)
	client.ActingAs(outsider.User).Put(path, url.Values{"name": {"x"}}).AssertNotFound()
}

func TestRenamingAServiceKeepsItsHostname(t *testing.T) {
	client := tests.New(t)
	member := client.Create(factories.Membership)
	service := client.Create(factories.Service.For("environment", factories.Environment.For("project", factories.Project.For("team", member.Team))), func(s *models.Service) { s.Name = "api" })
	host, slug := service.Hostname(), service.Slug()
	path := "/services/" + service.ID.String() + "/details"

	client.ActingAs(member.User).Put(path, url.Values{"name": {"Public API"}, "description": {"REST"}}).AssertRedirect("/services/" + service.ID.String())
	client.ActingAs(member.User).Put(path, url.Values{"name": {"Public API v2"}}).AssertRedirect("/services/" + service.ID.String())

	renamed, err := model.Find[models.Service](client.Context(), service.ID)
	if err != nil {
		t.Fatal(err)
	}
	if renamed.Name != "Public API v2" || renamed.AppName != "api" {
		t.Fatalf("expected the new name with the original app name, got %q / %q", renamed.Name, renamed.AppName)
	}
	if renamed.Hostname() != host || renamed.Slug() != slug {
		t.Fatalf("hostname changed from %s/%s to %s/%s", host, slug, renamed.Hostname(), renamed.Slug())
	}

	viewer := client.Create(factories.Membership.State(factories.Role(models.RoleViewer)), func(m *models.Membership) { m.TeamID = member.TeamID })
	client.ActingAs(viewer.User).Put(path, url.Values{"name": {"x"}}).AssertForbidden()
}
