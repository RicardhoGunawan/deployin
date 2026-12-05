package invitations

import (
	"context"
	"crypto/rand"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/urls"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

const lifetime = 7 * 24 * time.Hour

type NewInvitation struct {
	Email string `json:"email" transform:"lowercase"`
	Role  string `json:"role"`
}

func (f *NewInvitation) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255)),
		rule.Field(&f.Role, rule.Required, rule.In(models.Roles...)),
	)
}

// Store creates (or renews) an invitation and shows its link once; only its hash is stored.
func Store(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageTeam(m)); err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[NewInvitation]()
	if err != nil {
		return web.Fail(err)
	}
	if form.Role == string(models.RoleOwner) && m.Role != models.RoleOwner {
		return web.Invalid("role", "Only owners can invite owners.")
	}

	member, err := model.Query[models.Membership]().WhereEq("team_id", m.TeamID).WhereRelationEq("user", "email", form.Email).Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	if member {
		return web.Invalid("email", "That person is already a member.")
	}

	token := rand.Text()
	invitation := models.Invitation{
		TeamID: m.TeamID, Email: form.Email, Role: models.Role(form.Role), TokenHash: models.HashToken(token),
		InvitedBy: m.UserID, ExpiresAt: date.Now(r).Add(lifetime),
	}
	if _, err := model.Upsert(r, []models.Invitation{invitation}, []string{"team_id", "email"}, "role", "token_hash", "invited_by", "expires_at"); err != nil {
		return web.Fail(err)
	}

	link, err := urls.Route(r, "invitations.show", "token", token)
	if err != nil {
		return web.Fail(err)
	}

	if err := actions.Audit(r, m.TeamID, "invitation.created", actions.Subject{Type: "invitation", ID: form.Email}, map[string]any{"role": form.Role}); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "invitationLink", link)

	return web.RedirectRoute("team.show")
}

func Destroy(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageTeam(m)); err != nil {
		return web.Fail(err)
	}

	invitation, err := model.Query[models.Invitation]().WhereEq("team_id", m.TeamID).FromRoute(r, "invitation")
	if err != nil {
		return web.Fail(err)
	}

	if err := model.Delete(r, &invitation); err != nil {
		return web.Fail(err)
	}

	if err := actions.Audit(r, m.TeamID, "invitation.revoked", actions.Subject{Type: "invitation", ID: strconv.FormatInt(invitation.ID, 10)}, nil); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("team.show")
}

// Show is the page the invitation link opens, for guests and signed-in users alike.
func Show(r *web.Request) *web.Response {
	invitation, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	hasAccount, err := model.Query[models.User]().WhereEq("email", invitation.Email).Exists(r)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Invitations/Show", inertia.Props{
		"team":       invitation.Team.Name,
		"email":      invitation.Email,
		"role":       invitation.Role,
		"hasAccount": hasAccount,
	})
}

type Acceptance struct {
	Name     string `json:"name"`
	Password string `json:"password"`

	newAccount bool
}

func (f *Acceptance) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.When(f.newAccount, rule.Required), rule.Max(255)),
		rule.Field(&f.Password, rule.When(f.newAccount, rule.Required, rule.Min(12), hash.Password, rule.Confirmed)),
	)
}

// Accept joins the team: a signed-in user with the invited email joins directly, and a guest without an account signs up.
func Accept(r *web.Request) *web.Response {
	invitation, err := find(r)
	if err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	if user != nil && !strings.EqualFold(user.Email, invitation.Email) {
		return web.Invalid("email", "This invitation is for "+invitation.Email+". Log out and open the link again.")
	}

	if user == nil {
		exists, err := model.Query[models.User]().WhereEq("email", invitation.Email).Exists(r)
		if err != nil {
			return web.Fail(err)
		}
		if exists {
			return web.Invalid("email", "You already have an account. Log in, then open the link again.")
		}
	}

	form := Acceptance{newAccount: user == nil}
	if err := r.ValidateInto(&form); err != nil {
		return web.Fail(err)
	}

	err = db.Transaction(r, func(ctx context.Context) error {
		if user == nil {
			hashed, err := hash.Make(ctx, form.Password)
			if err != nil {
				return err
			}
			user = &models.User{Name: form.Name, Email: invitation.Email, Password: hashed, EmailVerifiedAt: new(date.Now(ctx))}
			if err := model.Create(ctx, user); err != nil {
				return err
			}
		}

		if err := model.Create(ctx, &models.Membership{TeamID: invitation.TeamID, UserID: user.ID, Role: invitation.Role}); err != nil {
			return err
		}
		if err := model.Update(ctx, user, db.Values{"current_team_id": invitation.TeamID}); err != nil {
			return err
		}

		return model.Delete(ctx, &invitation)
	})
	if err != nil {
		return web.Fail(err)
	}

	if !auth.Check(r) {
		if err := auth.Login(r, user, false); err != nil {
			return web.Fail(err)
		}
	}

	if err := actions.Audit(r, invitation.TeamID, "invitation.accepted", actions.Subject{Type: "user", ID: strconv.FormatInt(user.ID, 10)}, map[string]any{"role": invitation.Role}); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("dashboard")
}

func find(r *web.Request) (models.Invitation, error) {
	return model.Query[models.Invitation]().
		With("team").
		WhereEq("token_hash", models.HashToken(r.PathValue("token"))).
		WhereGt("expires_at", date.Now(r)).
		First(r)
}
