package twofactor

import (
	"crypto/rand"
	"strings"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/handlers/passwords"
	"app/models"
	"app/totp"
)

// Store starts setup with a new secret; two-factor login only turns on once a code confirms it.
func Store(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user.HasTwoFactor() {
		return web.Invalid("code", "Two-factor login is already on.")
	}

	if err := model.Update(r, user, db.Values{"two_factor_secret": crypt.NewEncrypted(totp.NewSecret()), "two_factor_confirmed_at": nil}); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("account.show")
}

type Confirmation struct {
	Code string `json:"code"`
}

func (f *Confirmation) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Code, rule.Required, rule.Max(10)))
}

// Update confirms setup with a code from the app and shows the recovery codes once.
func Update(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user.TwoFactorSecret == nil || user.HasTwoFactor() {
		return web.Invalid("code", "Start two-factor setup first.")
	}

	form, err := r.Validate[Confirmation]()
	if err != nil {
		return web.Fail(err)
	}
	if !totp.Verify(user.TwoFactorSecret.Value, form.Code, date.Now(r)) {
		return web.Invalid("code", "That code isn't valid. Check your phone's clock and try again.")
	}

	codes := RecoveryCodes()
	if err := model.Update(r, user, db.Values{"two_factor_confirmed_at": date.Now(r), "two_factor_recovery_codes": crypt.NewEncrypted(codes)}); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "recoveryCodes", codes)

	return web.RedirectRoute("account.show")
}

// Destroy turns two-factor login off after confirming the password.
func Destroy(r *web.Request) *web.Response {
	if _, err := r.Validate[passwords.Confirmation](); err != nil {
		return web.Fail(err)
	}

	user := models.CurrentUser(r)
	if err := model.Update(r, user, db.Values{"two_factor_secret": nil, "two_factor_recovery_codes": nil, "two_factor_confirmed_at": nil}); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Two-factor login is off.")

	return web.RedirectRoute("account.show")
}

func RecoveryCodes() []string {
	codes := make([]string, 8)
	for i := range codes {
		text := strings.ToLower(rand.Text())
		codes[i] = text[:5] + "-" + text[5:10]
	}

	return codes
}
