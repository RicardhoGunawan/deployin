package teams

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
)

type NewTeam struct {
	Name string `json:"name"`
}

func (f *NewTeam) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Name, rule.Required, rule.Max(100)))
}

// Show lists the current team's members and pending invitations.
func Show(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}

	members, err := model.Query[models.Membership]().With("user").WhereEq("team_id", m.TeamID).OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	invitations := []models.Invitation{}
	if m.CanManage() {
		invitations, err = model.Query[models.Invitation]().WhereEq("team_id", m.TeamID).OrderBy("email").Get(r)
		if err != nil {
			return web.Fail(err)
		}
	}

	return inertia.Render("Team/Show", inertia.Props{
		"members":     members,
		"invitations": invitations,
		"membership":  m,
		"roles":       models.Roles,
	})
}

// Store creates a team owned by the user and switches to it.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[NewTeam]()
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)

	err = db.Transaction(r, func(ctx context.Context) error {
		team := models.Team{Name: form.Name, OwnerID: user.ID}
		if err := model.Create(ctx, &team); err != nil {
			return err
		}
		if err := model.Create(ctx, &models.Membership{TeamID: team.ID, UserID: user.ID, Role: models.RoleOwner}); err != nil {
			return err
		}

		return model.Update(ctx, user, db.Values{"current_team_id": team.ID})
	})
	if err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("dashboard")
}
