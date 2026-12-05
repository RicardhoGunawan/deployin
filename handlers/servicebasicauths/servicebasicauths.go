package servicebasicauths

import (
	"go.laravel.com/auth"
	"go.laravel.com/hash"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type NewBasicAuth struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// Traefik reads the users label as user:hash pairs split by commas, so the username can't contain either.
func (f *NewBasicAuth) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Username, rule.Required, rule.Max(64), rule.Regex(`^[A-Za-z0-9._@-]+$`)),
		rule.Field(&f.Password, rule.Required, rule.Min(8), rule.Max(72)),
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
	form, err := r.Validate[NewBasicAuth]()
	if err != nil {
		return web.Fail(err)
	}
	taken, err := model.Query[models.ServiceBasicAuth]().WhereEq("service_id", service.ID).WhereEq("username", form.Username).Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	if taken {
		return web.Invalid("username", "This service already has that user.")
	}
	hashed, err := hash.Make(r, form.Password)
	if err != nil {
		return web.Fail(err)
	}

	login := models.ServiceBasicAuth{ServiceID: service.ID, Username: form.Username, PasswordHash: hashed}
	if err := model.Create(r, &login); err != nil {
		return web.Fail(err)
	}

	return actions.ServiceChanged(r, m, &service, "basic_auth.created", map[string]any{"username": form.Username})
}

func Destroy(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.OperateResources(m)); err != nil {
		return web.Fail(err)
	}
	login, err := models.TeamServiceBasicAuths(m.TeamID).With("service").FromRoute(r, "basic_auth")
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &login); err != nil {
		return web.Fail(err)
	}

	return actions.ServiceChanged(r, m, login.Service, "basic_auth.deleted", map[string]any{"username": login.Username})
}
