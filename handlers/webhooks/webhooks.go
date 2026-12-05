package webhooks

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type push struct {
	Ref string `json:"ref"`
}

type pullRequestEvent struct {
	Action      string `json:"action"`
	Number      int64  `json:"number"`
	PullRequest struct {
		Head prSide `json:"head"`
		Base prSide `json:"base"`
	} `json:"pull_request"`
}

type prSide struct {
	Ref  string `json:"ref"`
	Repo struct {
		FullName string `json:"full_name"`
	} `json:"repo"`
}

// Store deploys the service when a signed push to its branch arrives. An unknown service and a bad signature
// both answer 404, so the endpoint doesn't reveal which services exist...
func Store(r *web.Request) *web.Response {
	body, err := io.ReadAll(io.LimitReader(r.Body, 5<<20))
	if err != nil {
		return web.Fail(err)
	}

	service, err := model.FromRoute[models.Service](r, "service")
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	if service.WebhookSecret == nil || !actions.VerifyWebhook(r.Header, body, service.WebhookSecret.Value) {
		return web.Abort(http.StatusNotFound)
	}

	outcome, err := Handle(r, &service, r.Header.Get("X-GitHub-Event")+r.Header.Get("X-Gitea-Event"), body)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(outcome).WithStatus(outcome.code)
}

// Outcome is what a webhook did for one service.
type Outcome struct {
	Status     string `json:"status"`
	Reason     string `json:"reason,omitempty"`
	Deployment string `json:"deployment,omitempty"`
	Preview    string `json:"preview,omitempty"`
	code       int
}

func ignored(reason string) Outcome {
	return Outcome{Status: "ignored", Reason: reason, code: http.StatusOK}
}

// Handle deploys the service for a push to its branch, or its preview for a pull request event.
func Handle(r *web.Request, service *models.Service, event string, body []byte) (Outcome, error) {
	if event == "pull_request" {
		return pullRequest(r, service, body)
	}

	var push push
	if err := json.Unmarshal(body, &push); err != nil || push.Ref == "" {
		return ignored("not a push event"), nil
	}
	if !service.AutoDeploy || !service.BuildsFromGit() || service.GitBranch == nil || push.Ref != "refs/heads/"+*service.GitBranch {
		return ignored("auto-deploy is off or the branch doesn't match"), nil
	}

	deployment, err := actions.Deploy(r, service, nil, "webhook")
	if errors.Is(err, actions.ErrDeploymentInProgress) {
		outcome := ignored(err.Error())
		outcome.code = http.StatusConflict
		return outcome, nil
	}
	if err != nil {
		return Outcome{}, err
	}

	return Outcome{Status: "queued", Deployment: deployment.ID.String(), code: http.StatusAccepted}, nil
}

// pullRequest deploys a preview for an opened or updated pull request and removes it when the PR closes. Only
// branches of the same repository are built: a fork's code would otherwise run with the service's secrets.
func pullRequest(r *web.Request, service *models.Service, body []byte) (Outcome, error) {
	var event pullRequestEvent
	if err := json.Unmarshal(body, &event); err != nil || event.Number <= 0 {
		return ignored("not a pull request event"), nil
	}
	if !service.PreviewsEnabled || !service.BuildsFromGit() || service.PreviewOf != nil {
		return ignored("previews are off for this service"), nil
	}
	if service.GitBranch == nil || event.PullRequest.Base.Ref != *service.GitBranch {
		return ignored("the pull request doesn't target the service's branch"), nil
	}

	switch event.Action {
	case "closed":
		if err := actions.RemovePreview(r, service, event.Number); err != nil {
			return Outcome{}, err
		}
		return Outcome{Status: "removed", code: http.StatusOK}, nil
	case "opened", "reopened", "synchronize", "synchronized":
	default:
		return ignored("nothing to do for " + event.Action), nil
	}

	head := event.PullRequest.Head
	if head.Repo.FullName == "" || head.Repo.FullName != event.PullRequest.Base.Repo.FullName {
		return ignored("pull requests from forks aren't previewed"), nil
	}

	preview, err := actions.DeployPreview(r, service, event.Number, head.Ref)
	if errors.Is(err, actions.ErrTooManyPreviews) || errors.Is(err, actions.ErrInvalidBranch) {
		return ignored(err.Error()), nil
	}
	if err != nil {
		return Outcome{}, err
	}

	return Outcome{Status: "queued", Preview: preview.ID.String(), code: http.StatusAccepted}, nil
}
