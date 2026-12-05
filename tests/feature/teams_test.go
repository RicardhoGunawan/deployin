package feature_test

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/database/factories"
	"app/handlers/twofactorchallenge"
	"app/models"
	"app/tests"
	"app/totp"
)

func TestAnInviteeSignsUpThroughTheLinkAndJoinsWithTheRole(t *testing.T) {
	client := tests.New(t)
	owner := client.Create(factories.Membership)

	link := client.ActingAs(owner.User).Post("/invitations", url.Values{"email": {"Dev@Example.com"}, "role": {"developer"}}).
		AssertRedirect("/team").
		Flash[string]("invitationLink")
	path := link[strings.Index(link, "/invitations/"):]
	client.AssertDatabaseHas("team_invitations", db.Values{"team_id": owner.TeamID, "email": "dev@example.com", "role": "developer"})
	client.AssertDatabaseMissing("team_invitations", db.Values{"token_hash": strings.TrimPrefix(path, "/invitations/")})

	client = client.NewBrowser()
	client.Get(path).AssertOK().AssertInertia("Invitations/Show").AssertProp("hasAccount", false)
	client.Post(path, url.Values{"name": {"Dev"}, "password": {"short"}, "password_confirmation": {"short"}}).AssertInvalid("password")
	client.Post(path, url.Values{"name": {"Dev"}, "password": {"a-long-enough-pass"}, "password_confirmation": {"a-long-enough-pass"}}).
		AssertRedirect("/").
		AssertAuthenticated()

	user, err := model.Query[models.User]().WhereEq("email", "dev@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseHas("team_user", db.Values{"team_id": owner.TeamID, "user_id": user.ID, "role": "developer"})
	client.AssertDatabaseCount("team_invitations", 0)
	client.Get(path).AssertNotFound()
}

func TestInvitationsExpireAndOnlyWorkForTheInvitedEmail(t *testing.T) {
	client := tests.New(t)
	owner := client.Create(factories.Membership)
	stranger := client.Create(factories.User)
	invitation := models.Invitation{TeamID: owner.TeamID, Email: "someone@example.com", Role: models.RoleViewer, TokenHash: models.HashToken("tok"), InvitedBy: owner.UserID, ExpiresAt: date.Now(client.Context()).Add(time.Hour)}
	if err := model.Create(client.Context(), &invitation); err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&stranger).Post("/invitations/tok", nil).AssertInvalid("email")
	client = client.NewBrowser()
	client.Travel(2 * time.Hour).Get("/invitations/tok").AssertNotFound()
}

func TestOnlyOwnersHandOutOwnershipAndATeamKeepsAnOwner(t *testing.T) {
	client := tests.New(t)
	owner := client.Create(factories.Membership)
	admin := client.Create(factories.Membership.State(factories.Role(models.RoleAdmin)), func(m *models.Membership) { m.TeamID = owner.TeamID })
	dev := client.Create(factories.Membership.State(factories.Role(models.RoleDeveloper)), func(m *models.Membership) { m.TeamID = owner.TeamID })

	client.ActingAs(admin.User).Patch("/members/"+itoa(dev.ID), url.Values{"role": {"owner"}}).AssertInvalid("role")
	client.ActingAs(admin.User).Post("/invitations", url.Values{"email": {"x@example.com"}, "role": {"owner"}}).AssertInvalid("role")
	client.ActingAs(dev.User).Patch("/members/"+itoa(dev.ID), url.Values{"role": {"admin"}}).AssertForbidden()
	client.ActingAs(admin.User).Patch("/members/"+itoa(dev.ID), url.Values{"role": {"viewer"}}).AssertRedirect("/team")
	client.AssertDatabaseHas("team_user", db.Values{"id": dev.ID, "role": "viewer"})

	client.ActingAs(owner.User).Patch("/members/"+itoa(owner.ID), url.Values{"role": {"admin"}}).AssertInvalid("role")
	client.ActingAs(owner.User).Delete("/members/" + itoa(owner.ID)).AssertInvalid("member")
	client.ActingAs(dev.User).Delete("/members/" + itoa(dev.ID)).AssertInvalid("member")
	if err := model.Create(client.Context(), &models.Membership{TeamID: newTeam(t, client), UserID: dev.UserID, Role: models.RoleOwner}); err != nil {
		t.Fatal(err)
	}
	client.ActingAs(dev.User).Delete("/members/" + itoa(dev.ID)).AssertRedirect("/")
	client.AssertDatabaseMissing("team_user", db.Values{"id": dev.ID})
}

func TestSwitchingTeamsScopesEverythingToTheNewTeam(t *testing.T) {
	client := tests.New(t)
	first := client.Create(factories.Membership)
	other := client.Create(factories.Membership)
	project := client.Create(factories.Project.For("team", other.Team))
	outsider := client.Create(factories.Membership)

	client.ActingAs(first.User).Get("/projects/" + project.ID.String()).AssertNotFound()
	client.ActingAs(first.User).Put("/current-team", url.Values{"team_id": {itoa(other.TeamID)}}).AssertInvalid("team_id")

	if err := model.Create(client.Context(), &models.Membership{TeamID: other.TeamID, UserID: first.UserID, Role: models.RoleViewer}); err != nil {
		t.Fatal(err)
	}
	client.ActingAs(first.User).Put("/current-team", url.Values{"team_id": {itoa(other.TeamID)}}).AssertRedirect("/")
	if err := model.Refresh(client.Context(), first.User); err != nil {
		t.Fatal(err)
	}
	client.ActingAs(first.User).Get("/projects/"+project.ID.String()).AssertOK().AssertProp("auth.role", "viewer")
	client.ActingAs(outsider.User).Get("/projects/" + project.ID.String()).AssertNotFound()
}

func TestTwoFactorLoginNeedsACodeAndRecoveryCodesWorkOnce(t *testing.T) {
	client := tests.New(t)
	member := client.Create(factories.Membership)

	client.ActingAs(member.User).Post("/account/two-factor", nil).AssertRedirect("/account")
	if err := model.Refresh(client.Context(), member.User); err != nil {
		t.Fatal(err)
	}
	secret := member.User.TwoFactorSecret.Value
	client.ActingAs(member.User).Put("/account/two-factor", url.Values{"code": {"000000"}}).AssertInvalid("code")
	code, _ := totp.Code(secret, date.Now(client.Context()))
	codes := client.ActingAs(member.User).Put("/account/two-factor", url.Values{"code": {code}}).
		AssertRedirect("/account").
		Flash[[]string]("recoveryCodes")
	if len(codes) != 8 {
		t.Fatalf("expected 8 recovery codes, got %v", codes)
	}

	client = client.NewBrowser()
	client.Post("/login", url.Values{"email": {member.User.Email}, "password": {"password"}}).AssertRedirect("/two-factor-challenge").AssertGuest()
	client.Post("/two-factor-challenge", url.Values{"code": {"123456"}}).AssertInvalid("code").AssertGuest()
	client.Post("/two-factor-challenge", url.Values{"recovery_code": {codes[0]}}).AssertRedirect("/").AssertAuthenticated()

	client = client.NewBrowser()
	client.WithSession(map[string]any{twofactorchallenge.PendingUser: member.UserID}).
		Post("/two-factor-challenge", url.Values{"recovery_code": {codes[0]}}).AssertInvalid("recovery_code").AssertGuest()
}

func TestAPITokensAreHashedScopedToTheirTeamAndRevocable(t *testing.T) {
	client := tests.New(t)
	member := client.Create(factories.Membership)

	plain := client.ActingAs(member.User).Post("/api-tokens", url.Values{"name": {"CI"}, "expires_in_days": {"30"}}).
		AssertRedirect("/account").
		Flash[string]("apiToken")
	if !strings.HasPrefix(plain, "dpl_") {
		t.Fatalf("expected a dpl_ token, got %q", plain)
	}
	client.AssertDatabaseHas("api_tokens", db.Values{"user_id": member.UserID, "token_hash": models.HashToken(plain)})
	client.AssertDatabaseMissing("api_tokens", db.Values{"token_hash": plain})

	client = client.NewBrowser()
	client.WithToken(plain).GetJSON("/api/user").AssertOK().AssertJSONPath("team.id", float64(member.TeamID))
	client.WithToken("dpl_wrong").GetJSON("/api/user").AssertUnauthorized()
	client.Travel(31 * 24 * time.Hour).WithToken(plain).GetJSON("/api/user").AssertUnauthorized()
}

func TestChangingThePasswordNeedsTheCurrentOne(t *testing.T) {
	client := tests.New(t)
	member := client.Create(factories.Membership)

	client.ActingAs(member.User).Put("/account/password", url.Values{"current_password": {"nope"}, "password": {"another-long-pass"}, "password_confirmation": {"another-long-pass"}}).AssertInvalid("current_password")
	client.ActingAs(member.User).Put("/account/password", url.Values{"current_password": {"password"}, "password": {"another-long-pass"}, "password_confirmation": {"another-long-pass"}}).AssertRedirect("/account")
	client.ActingAs(member.User).Delete("/account/devices/deadbeef").AssertNotFound()
}

func newTeam(t *testing.T, client *laraveltest.Client) int64 {
	t.Helper()
	team := client.Create(factories.Team)

	return team.ID
}
