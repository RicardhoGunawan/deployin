// Package gitprovider lists the repositories and branches a GitHub or GitLab access token can see.
package gitprovider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"strings"
	"syscall"
	"time"
)

// RepoNamePattern matches owner/name, and group/subgroup/name on GitLab.
const RepoNamePattern = `^[A-Za-z0-9._-]+(/[A-Za-z0-9._-]+)+$`

const (
	GitHub = "github"
	GitLab = "gitlab"
)

type Repo struct {
	FullName      string `json:"full_name"`
	CloneURL      string `json:"clone_url"`
	DefaultBranch string `json:"default_branch"`
	Private       bool   `json:"private"`
}

type Client struct {
	Type   string
	APIURL string
	Token  string
	// Installation marks a GitHub App installation token, which sees the repositories granted to the app, not a user's.
	Installation bool
}

var (
	ErrUnauthorized = errors.New("the provider rejected the token")
	ErrBlockedHost  = errors.New("that address is on a private network")
	repoName        = regexp.MustCompile(RepoNamePattern)
)

// HTTP refuses private, loopback and link-local addresses, so a provider URL can't be pointed at the panel's own
// network. Set PAAS_GIT_ALLOW_PRIVATE=true for a self-hosted GitLab on a private network.
var HTTP = &http.Client{
	Timeout: 15 * time.Second,
	Transport: &http.Transport{
		DialContext: (&net.Dialer{
			Timeout: 5 * time.Second,
			Control: func(_, address string, _ syscall.RawConn) error {
				return checkAddress(address, os.Getenv("PAAS_GIT_ALLOW_PRIVATE") == "true")
			},
		}).DialContext,
		TLSHandshakeTimeout: 5 * time.Second,
	},
}

func checkAddress(address string, allowPrivate bool) error {
	addrPort, err := netip.ParseAddrPort(address)
	if err != nil {
		return err
	}
	ip := addrPort.Addr().Unmap()
	if ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast() {
		return ErrBlockedHost
	}
	if ip.IsPrivate() && !allowPrivate {
		return ErrBlockedHost
	}

	return nil
}

// DefaultAPIURL is where each provider's public API lives.
func DefaultAPIURL(kind string) string {
	if kind == GitLab {
		return "https://gitlab.com"
	}

	return "https://api.github.com"
}

// CloneHost is the host the provider serves git over; its token is only ever sent there.
func (c Client) CloneHost() string {
	u, err := url.Parse(c.APIURL)
	if err != nil {
		return ""
	}
	if c.Type == GitHub && u.Hostname() == "api.github.com" {
		return "github.com"
	}

	return u.Host
}

// User checks the token and returns the account it belongs to.
func (c Client) User(ctx context.Context) (string, error) {
	var user struct {
		Login    string `json:"login"`
		Username string `json:"username"`
	}
	path := "/user"
	if c.Type == GitLab {
		path = "/api/v4/user"
	}
	if err := c.get(ctx, path, &user); err != nil {
		return "", err
	}

	return user.Login + user.Username, nil
}

// Repos lists up to 100 repositories the token can access, most recently active first, optionally filtered.
func (c Client) Repos(ctx context.Context, search string) ([]Repo, error) {
	if c.Type == GitLab {
		var projects []struct {
			Path          string `json:"path_with_namespace"`
			CloneURL      string `json:"http_url_to_repo"`
			DefaultBranch string `json:"default_branch"`
			Visibility    string `json:"visibility"`
		}
		query := url.Values{"membership": {"true"}, "per_page": {"100"}, "order_by": {"last_activity_at"}, "search": {search}}
		if err := c.get(ctx, "/api/v4/projects?"+query.Encode(), &projects); err != nil {
			return nil, err
		}
		repos := make([]Repo, 0, len(projects))
		for _, p := range projects {
			repos = append(repos, Repo{FullName: p.Path, CloneURL: p.CloneURL, DefaultBranch: p.DefaultBranch, Private: p.Visibility != "public"})
		}
		return repos, nil
	}

	var repos []Repo
	if c.Installation {
		var granted struct {
			Repositories []Repo `json:"repositories"`
		}
		if err := c.get(ctx, "/installation/repositories?per_page=100", &granted); err != nil {
			return nil, err
		}
		repos = granted.Repositories
	} else if err := c.get(ctx, "/user/repos?per_page=100&sort=updated", &repos); err != nil {
		return nil, err
	}
	// shortcut: GitHub's /user/repos can't search, so this filters the 100 most recently updated; use the search API past that.
	if search != "" {
		filtered := repos[:0]
		for _, r := range repos {
			if strings.Contains(strings.ToLower(r.FullName), strings.ToLower(search)) {
				filtered = append(filtered, r)
			}
		}
		repos = filtered
	}

	return repos, nil
}

// Branches lists up to 100 branch names of a repository given as owner/name (or group/subgroup/name on GitLab).
func (c Client) Branches(ctx context.Context, repo string) ([]string, error) {
	if !repoName.MatchString(repo) || strings.Contains(repo, "..") {
		return nil, errors.New("invalid repository name")
	}
	path := "/repos/" + repo + "/branches?per_page=100"
	if c.Type == GitLab {
		path = "/api/v4/projects/" + url.PathEscape(repo) + "/repository/branches?per_page=100"
	}
	var branches []struct {
		Name string `json:"name"`
	}
	if err := c.get(ctx, path, &branches); err != nil {
		return nil, err
	}
	names := make([]string, 0, len(branches))
	for _, b := range branches {
		names = append(names, b.Name)
	}

	return names, nil
}

// CreateHook registers the panel's webhook on the repository, so pushes deploy without manual setup, and returns
// the hook's ID for DeleteHook.
func (c Client) CreateHook(ctx context.Context, repo, target, secret string) (string, error) {
	if !repoName.MatchString(repo) || strings.Contains(repo, "..") {
		return "", errors.New("invalid repository name")
	}
	var hook struct {
		ID json.Number `json:"id"`
	}
	if c.Type == GitLab {
		body := map[string]any{"url": target, "token": secret, "push_events": true, "enable_ssl_verification": true}
		err := c.do(ctx, http.MethodPost, "/api/v4/projects/"+url.PathEscape(repo)+"/hooks", body, &hook)
		return hook.ID.String(), err
	}
	body := map[string]any{
		"name": "web", "active": true, "events": []string{"push", "pull_request"},
		"config": map[string]string{"url": target, "content_type": "json", "secret": secret, "insecure_ssl": "0"},
	}
	err := c.do(ctx, http.MethodPost, "/repos/"+repo+"/hooks", body, &hook)

	return hook.ID.String(), err
}

func (c Client) DeleteHook(ctx context.Context, repo, id string) error {
	if !repoName.MatchString(repo) || strings.Contains(repo, "..") || strings.ContainsAny(id, "/?#") {
		return errors.New("invalid hook")
	}
	path := "/repos/" + repo + "/hooks/" + id
	if c.Type == GitLab {
		path = "/api/v4/projects/" + url.PathEscape(repo) + "/hooks/" + id
	}

	return c.do(ctx, http.MethodDelete, path, nil, nil)
}

// RepoFromURL turns https://host/owner/name.git into owner/name.
func RepoFromURL(cloneURL string) string {
	u, err := url.Parse(cloneURL)
	if err != nil {
		return ""
	}

	return strings.TrimSuffix(strings.Trim(u.Path, "/"), ".git")
}

func (c Client) get(ctx context.Context, path string, into any) error {
	return c.do(ctx, http.MethodGet, path, nil, into)
}

func (c Client) do(ctx context.Context, method, path string, body any, into any) error {
	base, err := url.Parse(c.APIURL)
	if err != nil || base.Scheme != "https" || base.Host == "" {
		return errors.New("the provider URL must be https")
	}
	var payload io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return err
		}
		payload = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(c.APIURL, "/")+path, payload)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	// The manifest conversion has no token, and GitHub answers 401 to an empty bearer.
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	req.Header.Set("Accept", "application/json")
	if c.Type == GitHub {
		req.Header.Set("Accept", "application/vnd.github+json")
	}

	res, err := HTTP.Do(req)
	if err != nil {
		if errors.Is(err, ErrBlockedHost) {
			return ErrBlockedHost
		}
		return fmt.Errorf("reaching %s: %w", base.Host, err)
	}
	defer res.Body.Close()

	if res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden {
		return ErrUnauthorized
	}
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return fmt.Errorf("%s answered %s", base.Host, res.Status)
	}
	if into == nil {
		return nil
	}

	return json.NewDecoder(io.LimitReader(res.Body, 10<<20)).Decode(into)
}
