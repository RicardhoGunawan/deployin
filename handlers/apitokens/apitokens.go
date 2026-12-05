package apitokens

import (
	"crypto/rand"
	"strconv"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

// Prefix marks platform tokens, so a leaked one is easy to recognise in logs and secret scanners.
const Prefix = "dpl_"

type NewToken struct {
	Name          string `json:"name"`
	ExpiresInDays *int64 `json:"expires_in_days"`
}

func (f *NewToken) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(100)),
		rule.Field(&f.ExpiresInDays, rule.Between(1, 365)),
	)
}

// Store creates a token for the current team and shows it once; only its hash is stored.
func Store(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[NewToken]()
	if err != nil {
		return web.Fail(err)
	}

	plain := Prefix + rand.Text() + rand.Text()
	token := models.APIToken{UserID: m.UserID, TeamID: m.TeamID, Name: form.Name, TokenHash: models.HashToken(plain)}
	if form.ExpiresInDays != nil {
		token.ExpiresAt = new(date.Now(r).Add(time.Duration(*form.ExpiresInDays) * 24 * time.Hour))
	}
	if err := model.Create(r, &token); err != nil {
		return web.Fail(err)
	}

	if err := actions.Audit(r, m.TeamID, "api_token.created", subject(&token), map[string]any{"name": form.Name}); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "apiToken", plain)

	return web.RedirectRoute("account.show")
}

func Destroy(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	token, err := model.Query[models.APIToken]().WhereEq("user_id", user.ID).FromRoute(r, "api_token")
	if err != nil {
		return web.Fail(err)
	}

	if err := model.Delete(r, &token); err != nil {
		return web.Fail(err)
	}

	if err := actions.Audit(r, token.TeamID, "api_token.revoked", subject(&token), nil); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("account.show")
}

// User is the API's request guard: it finds the token's user, scoped to the token's team.
func User(r *web.Request) (*models.User, error) {
	plain := r.BearerToken()
	if plain == "" {
		return nil, nil
	}

	token, err := model.Query[models.APIToken]().
		With("user").
		WhereEq("token_hash", models.HashToken(plain)).
		WhereGroup(func(q *model.Builder[models.APIToken]) *model.Builder[models.APIToken] {
			return q.WhereNull("expires_at").OrWhereGt("expires_at", date.Now(r))
		}).
		First(r)
	user, err := auth.Found(token.User, err)
	if user == nil || err != nil {
		return nil, err
	}

	// A token only works for its own team; CurrentMembership would otherwise fall back to the user's other teams.
	member, err := model.Query[models.Membership]().WhereEq("user_id", user.ID).WhereEq("team_id", token.TeamID).Exists(r)
	if err != nil || !member {
		return nil, err
	}

	if _, err := model.Query[models.APIToken]().WhereEq("id", token.ID).Update(r, db.Values{"last_used_at": date.Now(r)}); err != nil {
		return nil, err
	}
	user.CurrentTeamID = &token.TeamID

	return user, nil
}

func subject(t *models.APIToken) actions.Subject {
	return actions.Subject{Type: "api_token", ID: strconv.FormatInt(t.ID, 10)}
}
