package feature_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/database/factories"
	"app/gitprovider"
	"app/models"
	"app/tests"
)

// fakeGitLab answers GitLab's OAuth and API endpoints: the code "good-code" and the refresh token "refresh-1" each
// trade for a token once, and the API accepts the tokens it issued.
func fakeGitLab(t *testing.T) (*httptest.Server, *[]string) {
	t.Helper()
	calls := &[]string{}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		*calls = append(*calls, r.Method+" "+r.URL.Path+" "+r.PostForm.Get("grant_type"))
		switch {
		case r.URL.Path == "/oauth/token" && r.PostForm.Get("client_secret") != "gl-secret":
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"invalid_client"}`))
		case r.URL.Path == "/oauth/token" && r.PostForm.Get("code") == "good-code":
			_, _ = w.Write([]byte(`{"access_token":"access-1","refresh_token":"refresh-1","expires_in":7200}`))
		case r.URL.Path == "/oauth/token" && r.PostForm.Get("refresh_token") == "refresh-1":
			_, _ = w.Write([]byte(`{"access_token":"access-2","refresh_token":"refresh-2","expires_in":7200}`))
		case r.URL.Path == "/oauth/token":
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
		case r.Header.Get("Authorization") != "Bearer access-1" && r.Header.Get("Authorization") != "Bearer access-2":
			w.WriteHeader(http.StatusUnauthorized)
		case r.URL.Path == "/api/v4/user":
			_, _ = w.Write([]byte(`{"username":"tanuki"}`))
		case r.URL.Path == "/api/v4/projects":
			_, _ = w.Write([]byte(`[{"path_with_namespace":"tanuki/app","http_url_to_repo":"https://` + r.Host + `/tanuki/app.git","default_branch":"main","visibility":"private"}]`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	previous := gitprovider.HTTP
	gitprovider.HTTP = server.Client()
	t.Cleanup(func() { gitprovider.HTTP = previous; server.Close() })

	return server, calls
}

func TestOnlyThePlatformOwnerConfiguresOAuthApps(t *testing.T) {
	client := tests.New(t)
	owner := client.Create(factories.Membership)
	other := client.Create(factories.Membership)
	form := url.Values{"github_client_id": {"Iv1.abc"}, "github_client_secret": {"gh-secret"}, "gitlab_url": {"https://gitlab.example.com"}}

	client.ActingAs(other.User).Put("/git-oauth-apps", form).AssertForbidden()
	client.ActingAs(owner.User).Put("/git-oauth-apps", form).AssertRedirect("/git-providers")
	client.AssertDatabaseHas("settings", db.Values{"key": models.SettingGitHubClientID, "value": "Iv1.abc"})
	client.AssertDatabaseMissing("settings", db.Values{"value": "gh-secret"})
	client.ActingAs(owner.User).Get("/git-providers").AssertProp("oauth.github", true).AssertProp("oauth.gitlab", false).AssertDontSee("gh-secret")
	client.ActingAs(other.User).Get("/git-providers").AssertProp("apps", nil)
}

func TestConnectingGitLabThroughOAuthChecksTheStateAndRefreshesTheToken(t *testing.T) {
	client := tests.New(t)
	gitlab, calls := fakeGitLab(t)
	owner := client.Create(factories.Membership)
	ctx := client.Context()
	for key, value := range map[string]string{models.SettingGitLabURL: gitlab.URL, models.SettingGitLabClientID: "gl-app"} {
		if err := models.SetSetting(ctx, key, value); err != nil {
			t.Fatal(err)
		}
	}
	if err := models.SetSecretSetting(ctx, models.SettingGitLabClientSecret, "gl-secret"); err != nil {
		t.Fatal(err)
	}
	as := client.ActingAs(owner.User).WithoutRedirects()

	location, err := url.Parse(as.Get("/git-oauth/gitlab").Header.Get("Location"))
	if err != nil || location.Host != gitlab.Listener.Addr().String() || location.Path != "/oauth/authorize" || location.Query().Get("client_id") != "gl-app" {
		t.Fatalf("expected a redirect to GitLab's authorize page, got %v", location)
	}
	state := location.Query().Get("state")

	as.Get("/git-oauth/gitlab/callback?code=good-code&state=forged")
	client.AssertDatabaseMissing("git_providers", db.Values{"team_id": owner.TeamID})

	// The forged attempt spent the state, as any callback does, so a fresh sign-in starts over.
	location, _ = url.Parse(as.Get("/git-oauth/gitlab").Header.Get("Location"))
	state = location.Query().Get("state")
	as.Get("/git-oauth/gitlab/callback?code=good-code&state=" + state)

	provider, err := model.Query[models.GitProvider]().WhereEq("team_id", owner.TeamID).First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if provider.Username != "tanuki" || provider.Token.Value != "access-1" || provider.RefreshToken == nil || provider.APIURL != gitlab.URL {
		t.Fatalf("unexpected provider %+v", provider)
	}

	// An expiring token is refreshed before use.
	if err := model.Update(ctx, &provider, db.Values{"token_expires_at": time.Now().Add(time.Minute)}); err != nil {
		t.Fatal(err)
	}
	client.ActingAs(owner.User).GetJSON("/git-providers/"+provider.ID.String()+"/repos").AssertOK().AssertJSONPath("data.0.full_name", "tanuki/app")
	refreshed, _ := model.Find[models.GitProvider](ctx, provider.ID)
	if refreshed.Token.Value != "access-2" || refreshed.RefreshToken.Value != "refresh-2" {
		t.Fatalf("expected the token to be refreshed, calls %v", *calls)
	}
}
