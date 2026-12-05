package feature_test

import (
	"testing"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestOnlyAdminsOfTheTeamCanOpenATerminal(t *testing.T) {
	client := tests.New(t)
	developer := client.Create(factories.Membership.State(factories.Role(models.RoleDeveloper)))
	service := client.Create(factories.Service.State(factories.Deployed).For("environment", factories.Environment.For("project", factories.Project.For("team", developer.Team))))
	admin := client.Create(factories.Membership.State(factories.Role(models.RoleAdmin)))
	path := "/services/" + service.ID.String() + "/terminals"

	client.ActingAs(developer.User).PostJSON(path, map[string]any{}).AssertForbidden()
	client.ActingAs(admin.User).PostJSON(path, map[string]any{}).AssertNotFound()
	client.ActingAs(admin.User).GetJSON("/terminals/not-a-session").AssertNotFound()
	client.ActingAs(admin.User).PutJSON("/terminals/not-a-session", map[string]any{"data": "id\n"}).AssertNotFound()
}
