package serviceredirects

import (
	"regexp"

	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type NewRedirect struct {
	Regex       string `json:"regex"`
	Replacement string `json:"replacement"`
	Permanent   bool   `json:"permanent"`
}

// Labels are single lines, so a newline in either field could smuggle in another label.
func (f *NewRedirect) Rules() validation.Rules {
	oneLine := rule.NotRegex(`[\r\n]`)
	return validation.For(f,
		rule.Field(&f.Regex, rule.Required, rule.Max(500), oneLine),
		rule.Field(&f.Replacement, rule.Required, rule.Max(500), oneLine),
	)
}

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
	form, err := r.Validate[NewRedirect]()
	if err != nil {
		return web.Fail(err)
	}
	// Traefik compiles the pattern with Go's regexp, so the same check here catches what would break the router.
	if _, err := regexp.Compile(form.Regex); err != nil {
		return web.Invalid("regex", "This isn't a valid regular expression.")
	}

	redirect := models.ServiceRedirect{ServiceID: service.ID, Regex: form.Regex, Replacement: form.Replacement, Permanent: form.Permanent}
	if err := model.Create(r, &redirect); err != nil {
		return web.Fail(err)
	}

	return actions.ServiceChanged(r, m, &service, "redirect.created", map[string]any{"regex": form.Regex})
}

func Destroy(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.OperateResources(m)); err != nil {
		return web.Fail(err)
	}
	redirect, err := models.TeamServiceRedirects(m.TeamID).With("service").FromRoute(r, "redirect")
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &redirect); err != nil {
		return web.Fail(err)
	}

	return actions.ServiceChanged(r, m, redirect.Service, "redirect.deleted", map[string]any{"regex": redirect.Regex})
}
