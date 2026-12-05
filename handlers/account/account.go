package account

import (
	"crypto/sha256"
	"encoding/hex"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
	"app/totp"
)

type Device struct {
	Ref          string    `json:"ref"`
	IP           *string   `json:"ip_address" db:"ip_address"`
	UserAgent    *string   `json:"user_agent" db:"user_agent"`
	LastActivity time.Time `json:"last_activity" db:"last_activity"`
	Current      bool      `json:"current" db:"-"`
}

// Show is the account page: password, two-factor login, API tokens and signed-in devices.
func Show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	tokens, err := model.Query[models.APIToken]().With("team").WhereEq("user_id", user.ID).Latest("created_at").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	twoFactor := map[string]any{"enabled": user.HasTwoFactor()}
	if !user.HasTwoFactor() && user.TwoFactorSecret != nil {
		secret := user.TwoFactorSecret.Value
		twoFactor["setup"] = map[string]string{"secret": secret, "uri": totp.URI(config.From(r).App.Name, user.Email, secret)}
	}

	return inertia.Render("Account/Show", inertia.Props{
		"twoFactor": twoFactor,
		"tokens":    tokens,
	})
}

// Devices lists the user's sessions; each is named by a hash, since the session ID itself is a credential.
func Devices(r *web.Request, userID int64) ([]Device, error) {
	rows, err := db.Select[struct {
		Device
		ID string `db:"id"`
	}](r, "select id, ip_address, user_agent, last_activity from sessions where user_id = ? order by last_activity desc", userID)
	if err != nil {
		return nil, err
	}

	current := r.Session().ID()
	devices := make([]Device, 0, len(rows))
	for _, row := range rows {
		row.Device.Ref = Ref(row.ID)
		row.Device.Current = row.ID == current
		devices = append(devices, row.Device)
	}

	return devices, nil
}

func Ref(sessionID string) string {
	sum := sha256.Sum256([]byte(sessionID))

	return hex.EncodeToString(sum[:8])
}
