package feature_test

import (
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/tests"
)

func newAPIToken(t *testing.T, member models.Membership, c *laraveltest.Client) string {
	t.Helper()
	plain := "dpl_" + member.User.Email
	token := models.APIToken{UserID: member.UserID, TeamID: member.TeamID, Name: "test", TokenHash: models.HashToken(plain)}
	if err := model.Create(c.Context(), &token); err != nil {
		t.Fatal(err)
	}

	return plain
}

func TestTheAPIListsAndDeploysOnlyTheTokensTeamServices(t *testing.T) {
	client := tests.New(t)
	queued := queuetest.New(client)
	member := client.Create(factories.Membership)
	service := client.Create(factories.Service.For("environment", factories.Environment.For("project", factories.Project.For("team", member.Team))))
	foreign := client.Create(factories.Service)
	token := newAPIToken(t, member, client)
	api := client.NewBrowser().WithToken(token)

	api.GetJSON("/api/v1/projects").AssertOK().AssertJSONCount("data", 1)
	api.GetJSON("/api/v1/services").AssertOK().AssertJSONCount("data", 1).AssertJSONPath("data.0.id", service.ID.String())
	api.GetJSON("/api/v1/services/"+service.ID.String()).AssertOK().AssertJSONPath("data.name", service.Name)
	api.GetJSON("/api/v1/services/" + foreign.ID.String()).AssertNotFound()
	api.PostJSON("/api/v1/services/"+foreign.ID.String()+"/deployments", nil).AssertNotFound()

	res := api.PostJSON("/api/v1/services/"+service.ID.String()+"/deployments", nil).AssertStatus(202)
	queued.AssertPushedTimes[actions.RunDeployment](1)
	api.PostJSON("/api/v1/services/"+service.ID.String()+"/deployments", nil).AssertStatus(409)
	id := res.JSON[map[string]map[string]any]()["data"]["id"].(string)
	api.GetJSON("/api/v1/deployments/"+id).AssertOK().AssertJSONPath("data.status", "queued")

	client.NewBrowser().GetJSON("/api/v1/services").AssertUnauthorized()
	client.NewBrowser().GetJSON("/api/v1/openapi.json").AssertOK().AssertJSONPath("openapi", "3.1.0")
}

func TestViewerTokensCantDeployAndTokensStopWorkingWhenTheMemberLeaves(t *testing.T) {
	client := tests.New(t)
	queuetest.New(client)
	viewer := client.Create(factories.Membership.State(factories.Role(models.RoleViewer)))
	service := client.Create(factories.Service.For("environment", factories.Environment.For("project", factories.Project.For("team", viewer.Team))))
	token := newAPIToken(t, viewer, client)
	api := client.NewBrowser().WithToken(token)

	api.PostJSON("/api/v1/services/"+service.ID.String()+"/deployments", nil).AssertForbidden()

	// The user also belongs to another team; removing them from the token's team must not move the token there.
	other := client.Create(factories.Membership, func(m *models.Membership) { m.UserID = viewer.UserID })
	client.Create(factories.Service.For("environment", factories.Environment.For("project", factories.Project.For("team", other.Team))))
	if err := model.Delete(client.Context(), &viewer); err != nil {
		t.Fatal(err)
	}
	api.GetJSON("/api/v1/services").AssertUnauthorized()
}
