package twofactorchallenge

import (
	"crypto/subtle"
	"errors"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/rate"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
	"app/totp"
)

// The login handler stores these after the password checks out, so the challenge knows who is signing in.
const (
	PendingUser     = "login.pending_user"
	PendingRemember = "login.pending_remember"
)

type Challenge struct {
	Code         string `json:"code"`
	RecoveryCode string `json:"recovery_code"`
}

func (f *Challenge) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Code, rule.When(f.RecoveryCode == "", rule.Required), rule.Max(10)),
		rule.Field(&f.RecoveryCode, rule.Max(20)),
	)
}

func Create(r *web.Request) *web.Response {
	if _, ok := r.Session().Value[int64](PendingUser); !ok {
		return web.RedirectRoute("login")
	}

	return inertia.Render("Auth/TwoFactorChallenge")
}

func Store(r *web.Request) *web.Response {
	id, ok := r.Session().Value[int64](PendingUser)
	if !ok {
		return web.RedirectRoute("login")
	}

	form, err := r.Validate[Challenge]()
	if err != nil {
		return web.Fail(err)
	}

	limit := rate.PerMinute(5)
	key := "two-factor:" + strconv.FormatInt(id, 10)
	if _, err := rate.Check(r, key, limit); err != nil {
		if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return web.Fail(tooMany.On("code", "Too many attempts. Please try again later."))
		}

		return web.Fail(err)
	}

	user, err := model.Find[models.User](r, id)
	if err != nil {
		return web.Fail(err)
	}

	valid := false
	if form.RecoveryCode != "" {
		valid, err = useRecoveryCode(r, &user, form.RecoveryCode)
		if err != nil {
			return web.Fail(err)
		}
	} else if user.HasTwoFactor() {
		valid = totp.Verify(user.TwoFactorSecret.Value, form.Code, date.Now(r))
	}
	if !valid {
		_ = rate.Hit(r, key, limit)
		field := "code"
		if form.RecoveryCode != "" {
			field = "recovery_code"
		}

		return web.Invalid(field, "That code isn't valid.")
	}
	_ = rate.Clear(r, key)

	remember, _ := r.Session().Pull[bool](PendingRemember)
	r.Session().Forget(PendingUser)
	if err := auth.Login(r, &user, remember); err != nil {
		return web.Fail(err)
	}

	return auth.RedirectIntendedRoute("dashboard")
}

// useRecoveryCode spends a recovery code, so each one works once.
func useRecoveryCode(r *web.Request, user *models.User, input string) (bool, error) {
	if !user.HasTwoFactor() || user.TwoFactorRecoveryCodes == nil {
		return false, nil
	}

	input = strings.ToLower(strings.TrimSpace(input))
	codes := user.TwoFactorRecoveryCodes.Value
	i := slices.IndexFunc(codes, func(c string) bool { return subtle.ConstantTimeCompare([]byte(c), []byte(input)) == 1 })
	if i < 0 {
		return false, nil
	}

	return true, model.Update(r, user, db.Values{"two_factor_recovery_codes": crypt.NewEncrypted(slices.Delete(codes, i, i+1))})
}
