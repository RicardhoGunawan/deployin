package feature_test

import (
	"go.laravel.com/queuetest"
	"net/url"
	"testing"

	"go.laravel.com/db"

	"app/actions"
	"app/database/factories"
	"app/tests"
)

func TestGuestsAreSentToSetupUntilTheFirstAdminExists(t *testing.T) {
	client := tests.New(t)

	client.Get("/login").AssertRedirect("/setup")
	client.Get("/setup").AssertOK().AssertInertia("Setup")
}

func TestSetupCreatesTheAdminTeamAndSettings(t *testing.T) {
	client := tests.New(t)
	queued := queuetest.New(client)

	client.Post("/setup", url.Values{
		"name":                  {"Ada"},
		"email":                 {"Ada@Example.com"},
		"password":              {"correct-horse-battery"},
		"password_confirmation": {"correct-horse-battery"},
		"team_name":             {"Ops"},
		"base_domain":           {"apps.example.com"},
		"acme_email":            {"ssl@example.com"},
	}).AssertRedirect("/").AssertAuthenticated()

	client.AssertDatabaseHas("users", db.Values{"email": "ada@example.com"})
	client.AssertDatabaseHas("teams", db.Values{"name": "Ops"})
	client.AssertDatabaseHas("team_user", db.Values{"role": "owner"})
	client.AssertDatabaseHas("settings", db.Values{"key": "acme_email", "value": "ssl@example.com"})
	queued.AssertPushed(func(job queuetest.Job[actions.InstallProxy]) bool { return true })
}

func TestSetupClosesOnceAUserExists(t *testing.T) {
	client := tests.New(t)
	client.Create(factories.User)

	client.Get("/setup").AssertNotFound()
	client.Post("/setup", url.Values{"name": {"Mallory"}}).AssertNotFound()
}

func TestSetupValidatesInput(t *testing.T) {
	client := tests.New(t)

	client.Post("/setup", url.Values{
		"name":        {"Ada"},
		"email":       {"not-an-email"},
		"password":    {"short"},
		"base_domain": {"bad domain`"},
	}).AssertInvalid("email", "password", "team_name", "base_domain")
}

func TestUsersCanLogInAndOut(t *testing.T) {
	client := tests.New(t)
	membership := client.Create(factories.Membership)

	client.Post("/login", url.Values{"email": {membership.User.Email}, "password": {"password"}}).
		AssertRedirect("/").
		AssertAuthenticatedAs(membership.User)

	client.ActingAs(membership.User).Post("/logout", nil).AssertRedirect("/login").AssertGuest()
}

func TestLoginIsThrottledAfterFiveFailures(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	attempt := url.Values{"email": {user.Email}, "password": {"wrong"}}

	for range 5 {
		client.Post("/login", attempt).AssertInvalid("email")
	}

	client.Post("/login", attempt).AssertInvalidMessage("email", "Too many login attempts")
}

func TestGuestsCannotSeeTheDashboard(t *testing.T) {
	client := tests.New(t)

	client.Get("/").AssertRedirect("/login")
}
