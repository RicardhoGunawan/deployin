package gitprovider

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTheGuardRefusesInternalAddresses(t *testing.T) {
	for _, address := range []string{"127.0.0.1:443", "[::1]:443", "169.254.169.254:80", "0.0.0.0:443", "10.0.0.5:443"} {
		if err := checkAddress(address, false); !errors.Is(err, ErrBlockedHost) {
			t.Errorf("%s should be blocked, got %v", address, err)
		}
	}
	if err := checkAddress("10.0.0.5:443", true); err != nil {
		t.Errorf("private networks are allowed when configured: %v", err)
	}
	if err := checkAddress("169.254.169.254:80", true); err == nil {
		t.Error("the metadata address stays blocked")
	}
	if err := checkAddress("140.82.112.3:443", false); err != nil {
		t.Errorf("public addresses pass: %v", err)
	}
}

func TestTheDefaultClientCannotReachLocalhost(t *testing.T) {
	server := httptest.NewTLSServer(http.NotFoundHandler())
	defer server.Close()

	_, err := Client{Type: GitHub, APIURL: server.URL, Token: "t"}.User(context.Background())
	if !errors.Is(err, ErrBlockedHost) {
		t.Fatalf("expected the guard to refuse %s, got %v", server.URL, err)
	}
}

func TestGitLabBranchesEscapeTheNestedPath(t *testing.T) {
	var path string
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.EscapedPath()
		if r.Header.Get("Authorization") != "Bearer secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`[{"name":"main"},{"name":"dev"}]`))
	}))
	defer server.Close()
	previous := HTTP
	HTTP = server.Client()
	defer func() { HTTP = previous }()

	branches, err := Client{Type: GitLab, APIURL: server.URL, Token: "secret"}.Branches(context.Background(), "group/sub/app")
	if err != nil || len(branches) != 2 || branches[0] != "main" {
		t.Fatalf("got %v, %v", branches, err)
	}
	if path != "/api/v4/projects/group%2Fsub%2Fapp/repository/branches" {
		t.Fatalf("unexpected path %s", path)
	}
	if _, err := (Client{Type: GitLab, APIURL: server.URL, Token: "wrong"}).Branches(context.Background(), "a/b"); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("expected unauthorized, got %v", err)
	}
	if _, err := (Client{Type: GitLab, APIURL: server.URL, Token: "secret"}).Branches(context.Background(), "../../admin"); err == nil {
		t.Fatal("path traversal must be refused")
	}
}

func TestCloneHostFollowsTheAPI(t *testing.T) {
	cases := map[Client]string{
		{Type: GitHub, APIURL: "https://api.github.com"}:          "github.com",
		{Type: GitHub, APIURL: "https://ghe.acme.io/api/v3"}:      "ghe.acme.io",
		{Type: GitLab, APIURL: "https://gitlab.com"}:              "gitlab.com",
		{Type: GitLab, APIURL: "https://git.acme.io:8443/gitlab"}: "git.acme.io:8443",
	}
	for client, want := range cases {
		if got := client.CloneHost(); got != want {
			t.Errorf("%s: got %s, want %s", client.APIURL, got, want)
		}
	}
}

func TestCreatingAGitHubHookSendsTheSecretAndReadsTheID(t *testing.T) {
	var got map[string]any
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/repos/octo/shop/hooks" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":12345}`))
	}))
	defer server.Close()
	previous := HTTP
	HTTP = server.Client()
	defer func() { HTTP = previous }()

	id, err := Client{Type: GitHub, APIURL: server.URL, Token: "t"}.CreateHook(context.Background(), "octo/shop", "https://panel.example.com/api/webhooks/x", "s3cret")
	if err != nil || id != "12345" {
		t.Fatalf("got %q, %v", id, err)
	}
	config := got["config"].(map[string]any)
	if config["secret"] != "s3cret" || config["url"] != "https://panel.example.com/api/webhooks/x" {
		t.Fatalf("unexpected hook body %v", got)
	}
	if RepoFromURL("https://github.com/octo/shop.git") != "octo/shop" || RepoFromURL("https://gitlab.com/g/sub/app.git") != "g/sub/app" {
		t.Fatal("RepoFromURL")
	}
}

func TestGitHubOAuthAsksForRepoAndHookScopes(t *testing.T) {
	app := OAuthApp{Type: GitHub, BaseURL: "https://github.com", ClientID: "Iv1"}
	authorize := app.AuthorizeURL("https://panel.example.com/git-oauth/github/callback", "s")
	if !strings.HasPrefix(authorize, "https://github.com/login/oauth/authorize?") || !strings.Contains(authorize, "admin%3Arepo_hook") {
		t.Fatalf("unexpected authorize URL %s", authorize)
	}
	if app.APIURL() != "https://api.github.com" || (OAuthApp{Type: GitHub, BaseURL: "https://ghe.acme.io"}).APIURL() != "https://ghe.acme.io/api/v3" {
		t.Fatal("APIURL")
	}
}

func TestAppJWTIsSignedWithTheAppsKey(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	app := App{ID: 42, PrivateKey: string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}))}
	token, err := app.jwt()
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(token, ".")
	signature, _ := base64.RawURLEncoding.DecodeString(parts[2])
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(&key.PublicKey, crypto.SHA256, digest[:], signature); err != nil {
		t.Fatal("signature doesn't verify:", err)
	}
	claims, _ := base64.RawURLEncoding.DecodeString(parts[1])
	if !strings.Contains(string(claims), `"iss":"42"`) {
		t.Fatalf("claims %s", claims)
	}
	if _, err := (App{ID: 1, PrivateKey: "garbage"}).jwt(); err == nil {
		t.Fatal("an unreadable key must fail")
	}
}
