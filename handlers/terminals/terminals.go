package terminals

import (
	"context"
	"errors"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
	"app/services"
	"app/terminal"
)

type NewTerminal struct {
	ComposeService *string `json:"compose_service"`
}

// Store opens a shell in the service's container. Only owners and admins may, as a shell reaches the service's
// secrets and data; every session is audited.
func Store(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Authorize(r, models.ManageTeam(m)); err != nil {
		return web.Fail(err)
	}
	service, err := models.TeamServices(m.TeamID).FromRoute(r, "service")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[NewTerminal]()
	if err != nil {
		return web.Fail(err)
	}

	container, err := actions.TerminalContainer(r, &service, form.ComposeService)
	if err != nil {
		return web.Invalid("terminal", err.Error())
	}
	engine, err := actions.EngineFor(r, &service)
	if err != nil {
		return web.Invalid("terminal", err.Error())
	}
	shell, err := engine.Attach(r, container)
	if err != nil {
		return web.Invalid("terminal", "Couldn't start a shell: "+err.Error())
	}

	// The session outlives this request, so resizes can't use its context.
	background := context.WithoutCancel(r.Context())
	resize := func(cols, rows int) error {
		ctx, cancel := context.WithTimeout(background, 10*time.Second)
		defer cancel()
		return shell.Resize(ctx, cols, rows)
	}
	user := models.CurrentUser(r)
	id, err := services.From(r).Terminals.Open(&terminal.Session{UserID: user.ID, ServiceID: service.ID, Conn: shell, Resize: resize})
	if errors.Is(err, terminal.ErrTooMany) {
		shell.Close()
		return web.Invalid("terminal", err.Error())
	}
	if err != nil {
		shell.Close()
		return web.Fail(err)
	}

	err = actions.Audit(r, m.TeamID, "terminal.opened", actions.Subject{Type: "service", ID: service.ID.String()}, map[string]any{"container": container})
	if err != nil {
		services.From(r).Terminals.Close(id)
		return web.Fail(err)
	}

	return web.JSON(map[string]string{"id": id})
}
