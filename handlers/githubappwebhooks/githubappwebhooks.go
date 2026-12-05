// Package githubappwebhooks receives the single webhook of a GitHub App, for every repository it was granted.
package githubappwebhooks

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/gitprovider"
	"app/handlers/webhooks"
	"app/models"
)

type event struct {
	Repository struct {
		FullName string `json:"full_name"`
	} `json:"repository"`
}

// Store runs the push or pull request for every service built from the repository through this app. Like the
// per-service webhook, an unknown app and a bad signature both answer 404.
func Store(r *web.Request) *web.Response {
	body, err := io.ReadAll(io.LimitReader(r.Body, 5<<20))
	if err != nil {
		return web.Fail(err)
	}
	appID, err := strconv.ParseInt(r.Header.Get("X-GitHub-Hook-Installation-Target-ID"), 10, 64)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	provider, err := model.Query[models.GitProvider]().WhereEq("app_id", appID).First(r)
	if err != nil || provider.WebhookSecret == nil || r.Header.Get("X-Hub-Signature-256") == "" ||
		!actions.VerifyWebhook(r.Header, body, provider.WebhookSecret.Value) {
		return web.Abort(http.StatusNotFound)
	}

	var payload event
	if err := json.Unmarshal(body, &payload); err != nil || payload.Repository.FullName == "" {
		return web.JSON(map[string]string{"status": "ignored", "reason": "no repository in the event"})
	}
	services, err := model.Query[models.Service]().WhereEq("git_provider_id", provider.ID).WhereNull("preview_of").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	outcomes := map[string]webhooks.Outcome{}
	for _, service := range services {
		if service.GitRepoURL == nil || gitprovider.RepoFromURL(*service.GitRepoURL) != payload.Repository.FullName {
			continue
		}
		outcome, err := webhooks.Handle(r, &service, r.Header.Get("X-GitHub-Event"), body)
		if err != nil {
			return web.Fail(err)
		}
		outcomes[service.ID.String()] = outcome
	}

	return web.JSON(map[string]any{"services": outcomes})
}
