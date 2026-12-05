package feature_test

import (
	"net/url"
	"testing"

	"go.laravel.com/db"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestMembersCanCreateAProjectWithAProductionEnvironment(t *testing.T) {
	client := tests.New(t)
	member := client.Create(factories.Membership)

	client.ActingAs(member.User).Post("/projects", url.Values{"name": {"Shop"}}).AssertRedirectContains("/projects/")

	client.AssertDatabaseHas("projects", db.Values{"team_id": member.TeamID, "name": "Shop"})
	client.AssertDatabaseHas("environments", db.Values{"name": "production"})
	client.AssertDatabaseHas("audit_logs", db.Values{"team_id": member.TeamID, "user_id": member.UserID, "action": "project.created"})
}

func TestProjectsAreValidated(t *testing.T) {
	client := tests.New(t)
	member := client.Create(factories.Membership)

	client.ActingAs(member.User).Post("/projects", url.Values{}).AssertInvalid("name")
}

func TestViewersCannotCreateProjects(t *testing.T) {
	client := tests.New(t)
	viewer := client.Create(factories.Membership.State(factories.Role(models.RoleViewer)))

	client.ActingAs(viewer.User).Post("/projects", url.Values{"name": {"Shop"}}).AssertForbidden()
	client.AssertDatabaseMissing("projects", db.Values{"name": "Shop"})
}

func TestProjectsOfAnotherTeamAreNotFound(t *testing.T) {
	client := tests.New(t)
	member := client.Create(factories.Membership)
	other := client.Create(factories.Project)

	client.ActingAs(member.User).Get("/projects/" + other.ID.String()).AssertNotFound()
	client.ActingAs(member.User).Delete("/projects/" + other.ID.String()).AssertNotFound()
	client.AssertModelExists(&other)
}

func TestTheProjectListOnlyShowsTheTeamsProjects(t *testing.T) {
	client := tests.New(t)
	member := client.Create(factories.Membership)
	client.Create(factories.Project.For("team", member.Team), func(p *models.Project) { p.Name = "Mine" })
	client.Create(factories.Project, func(p *models.Project) { p.Name = "Theirs" })

	client.ActingAs(member.User).Get("/projects").
		AssertInertia("Projects/Index").
		AssertProp("projects.0.name", "Mine").
		AssertPropMissing("projects.1")
}

func TestProjectsWithServicesCannotBeDeleted(t *testing.T) {
	client := tests.New(t)
	member := client.Create(factories.Membership)
	project := client.Create(factories.Project.For("team", member.Team))
	environment := client.Create(factories.Environment.For("project", project))
	client.Create(factories.Service.For("environment", environment))

	client.ActingAs(member.User).Delete("/projects/" + project.ID.String()).AssertInvalid("project")
	client.AssertModelExists(&project)
}

func TestEnvironmentsCanBeAddedToAProject(t *testing.T) {
	client := tests.New(t)
	member := client.Create(factories.Membership)
	project := client.Create(factories.Project.For("team", member.Team))

	client.ActingAs(member.User).Post("/projects/"+project.ID.String()+"/environments", url.Values{"name": {"Staging"}}).AssertRedirect("/projects/" + project.ID.String())
	client.AssertDatabaseHas("environments", db.Values{"project_id": project.ID, "name": "staging"})

	client.ActingAs(member.User).Post("/projects/"+project.ID.String()+"/environments", url.Values{"name": {"bad name"}}).AssertInvalid("name")
}
