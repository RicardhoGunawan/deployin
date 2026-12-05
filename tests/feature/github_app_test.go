package feature_test

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queuetest"
	"go.laravel.com/webtest"

	"app/actions"
	"app/database/factories"
	"app/gitprovider"
	"app/models"
	"app/tests"
)

// fakeGitHubApps plays GitHub for the manifest flow: code "abc" creates app 42, which has installation 7, whose
// token sees one repository.
func fakeGitHubApps(t *testing.T) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	keyPEM := string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}))

	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bearer := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		write := func(v any) { _ = json.NewEncoder(w).Encode(v) }
		switch {
		// Like GitHub, the conversion refuses any Authorization header, even an empty bearer.
		case r.URL.Path == "/app-manifests/abc/conversions" && r.Header.Get("Authorization") != "":
			w.WriteHeader(http.StatusUnauthorized)
		case r.Method == http.MethodPost && r.URL.Path == "/app-manifests/abc/conversions":
			write(map[string]any{"id": 42, "slug": "acme-paas", "pem": keyPEM, "webhook_secret": "hook-secret", "owner": map[string]string{"login": "octo"}})
		case r.URL.Path == "/app/installations/7" && strings.HasPrefix(bearer, "ey"):
			write(map[string]any{"account": map[string]string{"login": "octo-org"}})
		case r.URL.Path == "/app/installations/7/access_tokens" && strings.HasPrefix(bearer, "ey"):
			write(map[string]any{"token": "inst-token", "expires_at": time.Now().Add(time.Hour)})
		case r.URL.Path == "/installation/repositories" && bearer == "inst-token":
			write(map[string]any{"repositories": []map[string]any{{"full_name": "octo-org/app", "clone_url": "https://github.com/octo-org/app.git", "default_branch": "main", "private": true}}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	previous, api, web := gitprovider.HTTP, gitprovider.GitHubAPI, gitprovider.GitHubURL
	gitprovider.HTTP, gitprovider.GitHubAPI, gitprovider.GitHubURL = server.Client(), server.URL, server.URL
	t.Cleanup(func() {
		gitprovider.HTTP, gitprovider.GitHubAPI, gitprovider.GitHubURL = previous, api, web
		server.Close()
	})
}

func TestConnectingGitHubCreatesAndInstallsAnAppWithoutATokenAndItsPushesDeploy(t *testing.T) {
	client := tests.New(t)
	fakeGitHubApps(t)
	queued := queuetest.New(client)
	owner := client.Create(factories.Membership)
	outsider := client.Create(factories.Membership)
	ctx := client.Context()
	as := client.ActingAs(owner.User).WithoutRedirects()

	start := func() string {
		form := as.GetJSON("/github-apps/create?return=/projects").AssertOK().JSON[map[string]string]()
		action, err := url.Parse(form["action"])
		if err != nil || !strings.HasSuffix(action.Path, "/settings/apps/new") || !strings.Contains(form["manifest"], "/api/webhooks/github-app") {
			t.Fatalf("unexpected manifest form %v", form)
		}
		return action.Query().Get("state")
	}

	start()
	as.Get("/github-apps/callback?code=abc&state=forged")
	client.AssertDatabaseMissing("git_providers", db.Values{"app_id": 42})

	as.Get("/github-apps/callback?code=abc&state=" + start()).AssertRedirectContains("/apps/acme-paas/installations/new")
	provider, err := model.Query[models.GitProvider]().WhereEq("app_id", 42).First(ctx)
	if err != nil || provider.TeamID != owner.TeamID || provider.PrivateKey == nil {
		t.Fatalf("expected the team's app to be stored: %+v %v", provider, err)
	}

	as.Get("/github-apps/setup?installation_id=7&setup_action=install").AssertRedirect("/projects")
	client.AssertDatabaseHas("git_providers", db.Values{"id": provider.ID, "installation_id": 7, "username": "octo-org"})
	// Another team has no app that can see the installation, so it can't claim it.
	client.ActingAs(outsider.User).WithoutRedirects().Get("/github-apps/setup?installation_id=7").AssertRedirect("/git-providers")
	client.AssertDatabaseMissing("git_providers", db.Values{"team_id": outsider.TeamID})

	client.ActingAs(owner.User).GetJSON("/git-providers/"+provider.ID.String()+"/repos").AssertOK().AssertJSONPath("data.0.full_name", "octo-org/app")

	service := client.Create(factories.Service.State(factories.FromGit))
	if err := model.Update(ctx, &service, db.Values{"git_provider_id": provider.ID, "git_repo_url": "https://github.com/octo-org/app.git"}); err != nil {
		t.Fatal(err)
	}
	other := client.Create(factories.Service.State(factories.FromGit))
	body := `{"ref":"refs/heads/main","repository":{"full_name":"octo-org/app"}}`
	push := func(signature string) *webtest.Response {
		return client.WithHeader("X-GitHub-Event", "push").
			WithHeader("X-GitHub-Hook-Installation-Target-ID", "42").
			WithHeader("X-Hub-Signature-256", "sha256="+signature).
			PostBody("/api/webhooks/github-app", "application/json", []byte(body))
	}

	push(sign(body, "wrong")).AssertNotFound()
	queued.AssertNothingPushed()
	push(sign(body, "hook-secret")).AssertOK()
	client.AssertDatabaseHas("deployments", db.Values{"service_id": service.ID, "trigger_type": "webhook"})
	client.AssertDatabaseMissing("deployments", db.Values{"service_id": other.ID})
	queued.AssertPushed(func(job queuetest.Job[actions.RunDeployment]) bool { return true })
}
