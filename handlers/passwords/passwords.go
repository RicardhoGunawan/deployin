package passwords

import (
	"go.laravel.com/auth"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

type PasswordChange struct {
	CurrentPassword string `json:"current_password"`
	Password        string `json:"password"`
}

func (f *PasswordChange) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.CurrentPassword, rule.Required, auth.CurrentPassword),
		rule.Field(&f.Password, rule.Required, rule.Min(12), hash.Password, rule.Confirmed),
	)
}

// Update changes the password, which also signs the user out everywhere else.
func Update(r *web.Request) *web.Response {
	form, err := r.Validate[PasswordChange]()
	if err != nil {
		return web.Fail(err)
	}

	if err := auth.UpdatePassword(r, form.Password); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Password changed. Your other devices are signed out.")

	return web.RedirectRoute("account.show")
}

type Confirmation struct {
	Password string `json:"password"`
}

func (f *Confirmation) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Password, rule.Required, auth.CurrentPassword))
}

// Destroy signs out every other device after confirming the password.
func Destroy(r *web.Request) *web.Response {
	form, err := r.Validate[Confirmation]()
	if err != nil {
		return web.Fail(err)
	}

	if err := auth.UpdatePassword(r, form.Password); err != nil {
		return web.Fail(err)
	}

	inertia.Flash(r, "toast", "Your other devices are signed out.")

	return web.RedirectRoute("sessions.index")
}
