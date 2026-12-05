package feature_test

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/process"
	"go.laravel.com/processtest"

	"app/actions"
	"app/database/factories"
	"app/gitprovider"
	"app/models"
	"app/tests"
)

// fakeGitHub answers like GitHub's API for the token "good-token" and swaps in a client that trusts its certificate.
func fakeGitHub(t *testing.T) *httptest.Server {
	server, _ := recordingGitHub(t)
	return server
}

// recordingGitHub is fakeGitHub that also lists the method and path of every call it answered.
func recordingGitHub(t *testing.T) (*httptest.Server, *[]string) {
	t.Helper()
	calls := &[]string{}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*calls = append(*calls, r.Method+" "+r.URL.Path)
		if r.Header.Get("Authorization") != "Bearer good-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/user":
			_, _ = w.Write([]byte(`{"login":"octo"}`))
		case "/user/repos":
			host := r.Host
			_, _ = w.Write([]byte(`[{"full_name":"octo/shop","clone_url":"https://` + host + `/octo/shop.git","default_branch":"main","private":true},{"full_name":"octo/blog","clone_url":"https://` + host + `/octo/blog.git","default_branch":"main","private":false}]`))
		case "/repos/octo/shop/branches":
			_, _ = w.Write([]byte(`[{"name":"main"},{"name":"staging"}]`))
		case "/repos/octo/shop/hooks":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":77}`))
		case "/repos/octo/shop/hooks/77":
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	previous := gitprovider.HTTP
	gitprovider.HTTP = server.Client()
	t.Cleanup(func() { gitprovider.HTTP = previous; server.Close() })

	return server, calls
}

func TestConnectingAGitProviderChecksTheTokenAndEncryptsIt(t *testing.T) {
	client := tests.New(t)
	api := fakeGitHub(t)
	owner := client.Create(factories.Membership)
	developer := client.Create(factories.Membership.State(factories.Role(models.RoleDeveloper)))
	form := url.Values{"type": {"github"}, "name": {"Work"}, "token": {"bad-token"}, "api_url": {api.URL}}

	client.ActingAs(developer.User).Post("/git-providers", form).AssertForbidden()
	client.ActingAs(owner.User).Post("/git-providers", form).AssertInvalid("token")

	form.Set("token", "good-token")
	client.ActingAs(owner.User).Post("/git-providers", form).AssertRedirect("/git-providers")
	client.AssertDatabaseHas("git_providers", db.Values{"team_id": owner.TeamID, "type": "github", "username": "octo"})
	client.AssertDatabaseMissing("git_providers", db.Values{"token": "good-token"})
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "git_provider.created"})
	client.ActingAs(owner.User).Get("/git-providers").AssertOK().AssertProp("providers.0.username", "octo").AssertDontSee("good-token")
}

func TestThePanelRefusesProvidersOnItsOwnNetwork(t *testing.T) {
	client := tests.New(t)
	owner := client.Create(factories.Membership)

	client.ActingAs(owner.User).Post("/git-providers", url.Values{"type": {"gitlab"}, "name": {"Local"}, "token": {"x"}, "api_url": {"https://127.0.0.1:9"}}).
		AssertInvalid("api_url")
	client.ActingAs(owner.User).Post("/git-providers", url.Values{"type": {"gitlab"}, "name": {"Plain"}, "token": {"x"}, "api_url": {"http://gitlab.example.com"}}).
		AssertInvalid("api_url")
}

func TestReposAndBranchesComeFromTheTeamsProvider(t *testing.T) {
	client := tests.New(t)
	api := fakeGitHub(t)
	member := client.Create(factories.Membership.State(factories.Role(models.RoleDeveloper)))
	outsider := client.Create(factories.Membership)
	provider := models.GitProvider{TeamID: member.TeamID, Type: models.GitHub, Name: "Work", APIURL: api.URL, Username: "octo", Token: crypt.NewEncrypted("good-token")}
	if err := model.Create(client.Context(), &provider); err != nil {
		t.Fatal(err)
	}
	base := "/git-providers/" + provider.ID.String()

	client.ActingAs(member.User).GetJSON(base+"/repos?q=sho").AssertOK().AssertJSONCount("data", 1).AssertJSONPath("data.0.full_name", "octo/shop")
	client.ActingAs(member.User).GetJSON(base+"/branches?repo=octo/shop").AssertOK().AssertJSONPath("data.1", "staging")
	client.ActingAs(outsider.User).GetJSON(base + "/repos").AssertNotFound()
	client.ActingAs(member.User).GetJSON(base + "/branches?repo=../etc").AssertStatus(http.StatusBadRequest)
}

func TestAServiceBuildsWithItsProvidersTokenOnlyOnThatHost(t *testing.T) {
	client := tests.New(t)
	api, calls := recordingGitHub(t)
	member := client.Create(factories.Membership)
	environment := client.Create(factories.Environment.For("project", factories.Project.For("team", member.Team)))
	provider := models.GitProvider{TeamID: member.TeamID, Type: models.GitHub, Name: "Work", APIURL: api.URL, Username: "octo", Token: crypt.NewEncrypted("good-token")}
	if err := model.Create(client.Context(), &provider); err != nil {
		t.Fatal(err)
	}
	host := strings.TrimPrefix(api.URL, "https://")
	form := url.Values{"name": {"shop"}, "source_type": {"git"}, "git_branch": {"main"}, "git_provider_id": {provider.ID.String()}}
	path := "/environments/" + environment.ID.String() + "/services"

	form.Set("git_repo_url", "https://evil.example.com/octo/shop.git")
	client.ActingAs(member.User).Post(path, form).AssertInvalid("git_repo_url")

	form.Set("git_repo_url", "https://"+host+"/octo/shop.git")
	client.ActingAs(member.User).Post(path, form).AssertRedirectContains("/services/")
	service, err := model.Query[models.Service]().WhereEq("git_provider_id", provider.ID).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !service.AutoDeploy || service.GitHookID == nil || *service.GitHookID != "77" || !slices.Contains(*calls, "POST /repos/octo/shop/hooks") {
		t.Fatalf("expected the webhook to be registered, calls %v, hook %v", *calls, service.GitHookID)
	}

	client.ActingAs(member.User).Delete("/git-providers/" + provider.ID.String()).AssertInvalid("provider")

	processes := processtest.New(client).
		Respond("git -C *", processtest.Result{Output: "abc123\nInit\n"}).
		Respond("docker inspect *", processtest.Result{Output: "running \n"})
	deployment := queuedDeployment(t, client.Context(), service.ID, "")
	client.Attempt(actions.RunDeployment{DeploymentID: deployment.ID}).AssertSucceeded()

	basic := base64.StdEncoding.EncodeToString([]byte("x-access-token:good-token"))
	processes.AssertRanWhere(func(cmd *process.Command) bool {
		return cmd.Program == "git" && cmd.Args[0] == "clone" &&
			cmd.Env["GIT_CONFIG_VALUE_0"] == "Authorization: Basic "+basic &&
			!slices.ContainsFunc(cmd.Args, func(arg string) bool { return strings.Contains(arg, "good-token") })
	})
}

func TestServiceSettingsKeepOrSwitchTheProvider(t *testing.T) {
	client := tests.New(t)
	api := fakeGitHub(t)
	member := client.Create(factories.Membership)
	service := client.Create(factories.Service.For("environment", factories.Environment.For("project", factories.Project.For("team", member.Team))).State(factories.FromGit))
	provider := models.GitProvider{TeamID: member.TeamID, Type: models.GitHub, Name: "Work", APIURL: api.URL, Username: "octo", Token: crypt.NewEncrypted("good-token")}
	if err := model.Create(client.Context(), &provider); err != nil {
		t.Fatal(err)
	}
	form := url.Values{
		"source_type": {"git"}, "git_repo_url": {"https://github.com/acme/shop.git"}, "git_branch": {"main"},
		"build_path": {"."}, "git_provider_id": {provider.ID.String()},
	}

	client.ActingAs(member.User).Put("/services/"+service.ID.String()+"/source", form).AssertInvalid("git_repo_url")

	form.Set("git_repo_url", api.URL+"/octo/shop.git")
	client.ActingAs(member.User).Put("/services/"+service.ID.String()+"/source", form).AssertRedirect("/services/" + service.ID.String())
	client.AssertDatabaseHas("services", db.Values{"id": service.ID, "git_provider_id": provider.ID})
	client.ActingAs(member.User).Get("/services/"+service.ID.String()).AssertProp("gitProviders.0.id", provider.ID.String())
}

func TestDeletingAServiceRemovesItsWebhook(t *testing.T) {
	client := tests.New(t)
	api, calls := recordingGitHub(t)
	processtest.New(client)
	member := client.Create(factories.Membership)
	provider := models.GitProvider{TeamID: member.TeamID, Type: models.GitHub, Name: "Work", APIURL: api.URL, Username: "octo", Token: crypt.NewEncrypted("good-token")}
	if err := model.Create(client.Context(), &provider); err != nil {
		t.Fatal(err)
	}
	service := client.Create(factories.Service.For("environment", factories.Environment.For("project", factories.Project.For("team", member.Team))).State(factories.FromGit), func(s *models.Service) {
		repo, hook := api.URL+"/octo/shop.git", "77"
		s.GitProviderID, s.GitRepoURL, s.GitHookID = &provider.ID, &repo, &hook
	})

	client.ActingAs(member.User).Delete("/services/" + service.ID.String()).AssertRedirectContains("/projects/")

	if !slices.Contains(*calls, "DELETE /repos/octo/shop/hooks/77") {
		t.Fatalf("expected the hook to be removed, calls %v", *calls)
	}
}
