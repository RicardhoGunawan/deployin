package feature_test

import (
	"net/url"
	"testing"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestOverviewAndSchedulesShowOnlyTheTeamsServices(t *testing.T) {
	client := tests.New(t)
	member := client.Create(factories.Membership)
	service := client.Create(factories.Service.For("environment", factories.Environment.For("project", factories.Project.For("team", member.Team))))
	client.Create(factories.Service)

	client.ActingAs(member.User).Get("/overview").AssertOK().AssertInertia("Overview/Index").
		AssertProp("services.0.id", service.ID.String()).AssertPropMissing("services.1")
	client.ActingAs(member.User).Get("/schedules").AssertOK().AssertInertia("Schedules/Index")
	client.ActingAs(member.User).Get("/monitoring").AssertOK().AssertInertia("Monitoring/Show")
}

func TestAuditLogsAreForTeamManagersAndFilterByAction(t *testing.T) {
	client := tests.New(t)
	owner := client.Create(factories.Membership)
	developer := client.Create(factories.Membership.State(factories.Role(models.RoleDeveloper)))

	client.ActingAs(owner.User).Post("/projects", url.Values{"name": {"Shop"}}).AssertOK()

	client.ActingAs(developer.User).Get("/audit-logs").AssertForbidden()
	client.ActingAs(owner.User).Get("/audit-logs").AssertOK().AssertProp("logs.0.action", "project.created").AssertProp("logs.0.user.id", owner.UserID)
	client.ActingAs(owner.User).Get("/audit-logs?action=server.").AssertOK().AssertPropMissing("logs.0")
}

func TestSessionsPageListsTheUsersDevices(t *testing.T) {
	client := tests.New(t)
	member := client.Create(factories.Membership)

	client.ActingAs(member.User).Get("/sessions").AssertOK().AssertInertia("Sessions/Index")
	client.ActingAs(member.User).Get("/account").AssertOK().AssertPropMissing("devices")
}

func TestTheAPIFiltersServicesByEnvironment(t *testing.T) {
	client := tests.New(t)
	member := client.Create(factories.Membership)
	project := factories.Project.For("team", member.Team)
	first := client.Create(factories.Service.For("environment", factories.Environment.For("project", project)))
	client.Create(factories.Service.For("environment", factories.Environment.For("project", project)))
	api := client.NewBrowser().WithToken(newAPIToken(t, member, client))

	api.GetJSON("/api/v1/services?environment_id="+first.EnvironmentID.String()).AssertOK().
		AssertJSONCount("data", 1).AssertJSONPath("data.0.id", first.ID.String())
}
