package currentteam

import (
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
)

type Switch struct {
	TeamID int64 `json:"team_id"`
}

func (f *Switch) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.TeamID, rule.Required))
}

// Update switches the user to another of their teams.
func Update(r *web.Request) *web.Response {
	form, err := r.Validate[Switch]()
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)

	member, err := model.Query[models.Membership]().WhereEq("user_id", user.ID).WhereEq("team_id", form.TeamID).Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	if !member {
		return web.Invalid("team_id", "You don't belong to that team.")
	}

	if err := model.Update(r, user, db.Values{"current_team_id": form.TeamID}); err != nil {
		return web.Fail(err)
	}
	inertia.ClearHistory(r)

	return web.RedirectRoute("dashboard")
}
