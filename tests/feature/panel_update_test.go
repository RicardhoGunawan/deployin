package feature_test

import (
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/process"
	"go.laravel.com/processtest"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/tests"
)

var released = laraveltest.Env(map[string]string{
	"DEPLOYIN_IMAGE": "ghcr.io/acme/deployin:latest",
	"DEPLOYIN_DIR":   "/opt/deployin",
})

func TestThePanelOffersAndRunsItsUpdate(t *testing.T) {
	client := tests.New(t, released)
	owner := client.Create(factories.Membership)
	github := httpclienttest.New(client).
		Respond("api.github.com/repos/acme/deployin/releases/latest", httpclienttest.JSON(map[string]string{"tag_name": "v1.4.0"}))

	client.ActingAs(owner.User).Get("/settings").AssertProp("update", false)
	if err := actions.CheckPanelUpdate(client.Context()); err != nil {
		t.Fatal(err)
	}
	github.AssertSentCount(1)
	client.ActingAs(owner.User).Get("/settings").AssertProp("update", true).AssertProp("latestVersion", "v1.4.0")

	processes := processtest.New(client)
	client.ActingAs(owner.User).Post("/panel-update", nil).AssertRedirect("/settings")
	processes.AssertRanWhere(func(cmd *process.Command) bool {
		line := strings.Join(cmd.Args, " ")
		return strings.Contains(line, "--volume /opt/deployin:/opt/deployin --workdir /opt/deployin/deploy") &&
			strings.Contains(line, "ghcr.io/acme/deployin:latest -c docker compose pull && docker compose up -d --wait")
	})
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "platform.updated"})
}

func TestOnlyThePlatformOwnerUpdatesThePanel(t *testing.T) {
	client := tests.New(t, released)
	client.Create(factories.Membership)
	other := client.Create(factories.Membership)
	processes := processtest.New(client)

	client.ActingAs(other.User).Post("/panel-update", nil).AssertForbidden()
	processes.AssertNothingRan()
}

func TestAPanelBuiltFromSourceDoesntUpdateItself(t *testing.T) {
	client := tests.New(t)
	owner := client.Create(factories.Membership)
	if err := models.SetSetting(client.Context(), models.SettingLatestVersion, "v9.0.0"); err != nil {
		t.Fatal(err)
	}
	processes := processtest.New(client)

	client.ActingAs(owner.User).Get("/settings").AssertProp("update", false)
	client.ActingAs(owner.User).Post("/panel-update", nil).AssertInvalid("update")
	processes.AssertNothingRan()
}
