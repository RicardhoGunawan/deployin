package devicesessions

import (
	"net/http"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/handlers/account"
	"app/models"
)

// Destroy signs out one of the user's other devices by deleting its session.
func Destroy(r *web.Request) *web.Response {
	user := models.CurrentUser(r)

	ids, err := db.Select[struct {
		ID string `db:"id"`
	}](r, "select id from sessions where user_id = ?", user.ID)
	if err != nil {
		return web.Fail(err)
	}

	for _, row := range ids {
		if account.Ref(row.ID) == r.PathValue("ref") && row.ID != r.Session().ID() {
			if _, err := db.Exec(r, "delete from sessions where id = ? and user_id = ?", row.ID, user.ID); err != nil {
				return web.Fail(err)
			}

			return web.RedirectRoute("sessions.index")
		}
	}

	return web.Abort(http.StatusNotFound)
}
