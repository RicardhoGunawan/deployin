package members

import (
	"strconv"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

type RoleChange struct {
	Role string `json:"role"`
}

func (f *RoleChange) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Role, rule.Required, rule.In(models.Roles...)))
}

// Update changes a member's role. Only owners hand out or take away ownership, and a team always keeps an owner.
func Update(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageTeam(m)); err != nil {
		return web.Fail(err)
	}

	member, err := model.Query[models.Membership]().WhereEq("team_id", m.TeamID).FromRoute(r, "membership")
	if err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[RoleChange]()
	if err != nil {
		return web.Fail(err)
	}
	role := models.Role(form.Role)

	if (role == models.RoleOwner || member.Role == models.RoleOwner) && m.Role != models.RoleOwner {
		return web.Invalid("role", "Only owners can change ownership.")
	}
	if member.Role == models.RoleOwner && role != models.RoleOwner {
		if last, err := lastOwner(r, &member); err != nil || last {
			return web.Invalid("role", "A team needs at least one owner.")
		}
	}

	if err := model.Update(r, &member, db.Values{"role": role}); err != nil {
		return web.Fail(err)
	}

	if err := actions.Audit(r, m.TeamID, "member.role_changed", subject(&member), map[string]any{"role": role}); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("team.show")
}

// Destroy removes a member; anyone may leave a team, and managers may remove others.
func Destroy(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}

	member, err := model.Query[models.Membership]().WhereEq("team_id", m.TeamID).FromRoute(r, "membership")
	if err != nil {
		return web.Fail(err)
	}

	leaving := member.ID == m.ID
	if leaving {
		elsewhere, err := model.Query[models.Membership]().WhereEq("user_id", m.UserID).WhereNe("id", m.ID).Exists(r)
		if err != nil {
			return web.Fail(err)
		}
		if !elsewhere {
			return web.Invalid("member", "You can't leave your only team.")
		}
	} else {
		if err := auth.Authorize(r, models.ManageTeam(m)); err != nil {
			return web.Fail(err)
		}
		if member.Role == models.RoleOwner && m.Role != models.RoleOwner {
			return web.Invalid("member", "Only owners can remove an owner.")
		}
	}
	if member.Role == models.RoleOwner {
		if last, err := lastOwner(r, &member); err != nil || last {
			return web.Invalid("member", "A team needs at least one owner.")
		}
	}

	if err := model.Delete(r, &member); err != nil {
		return web.Fail(err)
	}

	if err := actions.Audit(r, m.TeamID, "member.removed", subject(&member), map[string]any{"user_id": member.UserID}); err != nil {
		return web.Fail(err)
	}

	if leaving {
		return web.RedirectRoute("dashboard")
	}

	return web.RedirectRoute("team.show")
}

func lastOwner(r *web.Request, member *models.Membership) (bool, error) {
	others, err := model.Query[models.Membership]().
		WhereEq("team_id", member.TeamID).
		WhereEq("role", models.RoleOwner).
		WhereNe("id", member.ID).
		Exists(r)

	return !others, err
}

func subject(m *models.Membership) actions.Subject {
	return actions.Subject{Type: "membership", ID: strconv.FormatInt(m.ID, 10)}
}
