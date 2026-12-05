// Package servicesources sets where an application's code comes from: a Docker image, or a git repository through
// a connected provider or a plain URL.
package servicesources

import (
	"uuid"

	"go.laravel.com/auth"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

// Source leaves a saved git token alone when GitToken is empty, since the page never receives it.
type Source struct {
	SourceType    string     `json:"source_type"`
	Image         string     `json:"image"`
	GitRepoURL    string     `json:"git_repo_url"`
	GitBranch     string     `json:"git_branch"`
	BuildPath     string     `json:"build_path"`
	GitToken      *string    `json:"git_token"`
	GitProviderID *uuid.UUID `json:"git_provider_id"`
}

func (f *Source) Rules() validation.Rules {
	git := f.SourceType == models.SourceGit
	return validation.For(f,
		rule.Field(&f.SourceType, rule.Required, rule.In(models.SourceImage, models.SourceGit)),
		rule.Field(&f.Image, rule.When(!git, rule.Required), rule.Max(255), rule.Regex(models.ImagePattern)),
		rule.Field(&f.GitRepoURL, rule.When(git, rule.Required), rule.Max(500), rule.URLSchemes("https")),
		rule.Field(&f.GitBranch, rule.When(git, rule.Required), rule.Max(255), rule.Regex(models.BranchPattern)),
		rule.Field(&f.BuildPath, rule.Max(255), rule.Regex(models.RelativePathPattern)),
		rule.Field(&f.GitToken, rule.Max(1000)),
	)
}

func Update(r *web.Request) *web.Response {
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
	if service.IsCompose() || service.PreviewOf != nil {
		return web.Invalid("source_type", "Compose services and previews keep their source.")
	}
	form, err := r.Validate[Source]()
	if err != nil {
		return web.Fail(err)
	}
	// A database may move to another image version, but never to a build from git.
	if _, isDatabase := service.Engine(); isDatabase && form.SourceType != models.SourceImage {
		return web.Invalid("source_type", "A database runs an image.")
	}

	values := db.Values{"source_type": form.SourceType, "needs_redeploy": true}
	if form.SourceType == models.SourceImage {
		values["image"], values["git_repo_url"], values["git_branch"], values["git_provider_id"], values["git_token"] = form.Image, nil, nil, nil, nil
	} else {
		if form.BuildPath == "" {
			form.BuildPath = "."
		}
		values["image"], values["git_repo_url"], values["git_branch"], values["build_path"] = "", form.GitRepoURL, form.GitBranch, form.BuildPath
		values["git_provider_id"] = form.GitProviderID
		if form.GitProviderID != nil {
			if err := actions.CheckGitProvider(r, m.TeamID, *form.GitProviderID, form.GitRepoURL); err != nil {
				return web.Invalid("git_repo_url", err.Error())
			}
			values["git_token"] = nil
			// Picking a connected account is asking for pushes to deploy, as on creation.
			if service.GitProviderID == nil {
				values["auto_deploy"] = true
			}
		} else if form.GitToken != nil {
			values["git_token"] = crypt.NewEncrypted(*form.GitToken)
		}
	}

	// The old repository's hook goes before the new one is added, so a repository change can't leave one behind.
	repoChanged := service.GitRepoURL == nil || *service.GitRepoURL != form.GitRepoURL || !sameProvider(service.GitProviderID, form.GitProviderID)
	if repoChanged {
		actions.UnregisterWebhook(r, &service)
		values["git_hook_id"] = nil
	}
	if err := model.Update(r, &service, values); err != nil {
		return web.Fail(err)
	}
	if err := actions.Audit(r, m.TeamID, "service.source_updated", actions.Subject{Type: "service", ID: service.ID.String()}, map[string]any{"source_type": form.SourceType, "image": form.Image, "repo": form.GitRepoURL}); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Source saved. Deploy to apply it.")
	if repoChanged && form.GitProviderID != nil {
		if err := actions.RegisterWebhook(r, &service); err != nil {
			inertia.Flash(r, "toast", "Source saved, but the webhook couldn't be added ("+err.Error()+").")
		}
	}

	return web.RedirectRoute("services.show", "service", service.ID)
}

func sameProvider(a, b *uuid.UUID) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && *a == *b)
}
