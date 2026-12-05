// Package servicedrops deploys an application from an uploaded zip of its code ("Drop").
package servicedrops

import (
	"errors"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

// MaxKB is the largest zip accepted; the route's upload limit leaves room for the form around it.
const MaxKB = 100 * 1024

type NewDrop struct {
	Code      *web.Upload `json:"code"`
	BuildPath string      `json:"build_path"`
}

func (f *NewDrop) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Code, rule.Required, rule.Mimes("zip"), rule.Max(MaxKB)),
		rule.Field(&f.BuildPath, rule.Max(255), rule.Regex(models.RelativePathPattern)),
	)
}

// Store keeps the zip as the service's code and deploys it, as uploading is asking to ship it.
func Store(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.OperateResources(m)); err != nil {
		return web.Fail(err)
	}
	service, err := models.TeamServices(m.TeamID).FromRoute(r, "service")
	if err != nil {
		return web.Fail(err)
	}
	if _, isDatabase := service.Engine(); isDatabase || service.IsCompose() || service.PreviewOf != nil {
		return web.Invalid("code", "Only applications can be deployed from an upload.")
	}
	form, err := r.Validate[NewDrop]()
	if err != nil {
		return web.Fail(err)
	}
	if form.BuildPath == "" {
		form.BuildPath = "."
	}

	if err := actions.SaveDrop(r, &service, form.Code); err != nil {
		return web.Fail(err)
	}
	actions.UnregisterWebhook(r, &service)
	err = model.Update(r, &service, db.Values{
		"source_type": models.SourceDrop, "image": "", "build_path": form.BuildPath,
		"git_repo_url": nil, "git_branch": nil, "git_provider_id": nil, "git_token": nil, "git_hook_id": nil,
		"auto_deploy": false, "needs_redeploy": true,
	})
	if err != nil {
		return web.Fail(err)
	}
	if err := actions.Audit(r, m.TeamID, "service.code_uploaded", actions.Subject{Type: "service", ID: service.ID.String()}, map[string]any{"size": form.Code.Size}); err != nil {
		return web.Fail(err)
	}

	deployment, err := actions.Deploy(r, &service, models.CurrentUser(r), "upload")
	if errors.Is(err, actions.ErrDeploymentInProgress) {
		inertia.Flash(r, "toast", "Code uploaded. A deployment is already running; deploy again when it finishes.")
		return web.RedirectRoute("services.show", "service", service.ID)
	}
	if err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("deployments.show", "deployment", deployment.ID)
}
