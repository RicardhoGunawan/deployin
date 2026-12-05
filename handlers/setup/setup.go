package setup

import (
	"context"
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type Admin struct {
	Name       string `json:"name"`
	Email      string `json:"email" transform:"lowercase"`
	Password   string `json:"password"`
	TeamName   string `json:"team_name"`
	BaseDomain string `json:"base_domain" transform:"lowercase"`
	ACMEEmail  string `json:"acme_email" transform:"lowercase"`
}

func (f *Admin) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255)),
		rule.Field(&f.Password, rule.Required, rule.Min(12), hash.Password, rule.Confirmed),
		rule.Field(&f.TeamName, rule.Required, rule.Max(255)),
		rule.Field(&f.BaseDomain, rule.Max(253), rule.Regex(models.HostPattern)),
		rule.Field(&f.ACMEEmail, rule.Email, rule.Max(255)),
	)
}

func Create(r *web.Request) *web.Response {
	if done, err := isComplete(r); err != nil || done {
		return closed(err)
	}

	return inertia.Render("Setup")
}

func Store(r *web.Request) *web.Response {
	if done, err := isComplete(r); err != nil || done {
		return closed(err)
	}

	form, err := r.Validate[Admin]()
	if err != nil {
		return web.Fail(err)
	}

	hashed, err := hash.Make(r, form.Password)
	if err != nil {
		return web.Fail(err)
	}

	var user models.User
	err = db.Transaction(r, func(ctx context.Context) error {
		user = models.User{Name: form.Name, Email: form.Email, Password: hashed}
		if err := model.Create(ctx, &user); err != nil {
			return err
		}

		team := models.Team{Name: form.TeamName, OwnerID: user.ID}
		if err := model.Create(ctx, &team); err != nil {
			return err
		}

		if err := model.Create(ctx, &models.Membership{TeamID: team.ID, UserID: user.ID, Role: models.RoleOwner}); err != nil {
			return err
		}

		if err := models.SetSetting(ctx, models.SettingBaseDomain, form.BaseDomain); err != nil {
			return err
		}

		return models.SetSetting(ctx, models.SettingACMEEmail, form.ACMEEmail)
	})
	if err != nil {
		return web.Fail(err)
	}

	if err := auth.Login(r, &user, false); err != nil {
		return web.Fail(err)
	}
	if _, err := queue.Dispatch(r, actions.InstallProxy{}); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("dashboard")
}

// isComplete closes setup once any user exists, so the first admin can't be replaced later...
func isComplete(r *web.Request) (bool, error) {
	return model.Query[models.User]().Exists(r)
}

func closed(err error) *web.Response {
	if err != nil {
		return web.Fail(err)
	}

	return web.Abort(http.StatusNotFound)
}
