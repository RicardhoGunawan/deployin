package servicelogs

import (
	"go.laravel.com/process"
	"go.laravel.com/web"

	"app/actions"
	"app/models"
)

// Show follows the container's runtime logs from Docker; they're never stored in the database...
func Show(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}

	service, err := models.TeamServices(m.TeamID).FromRoute(r, "service")
	if err != nil {
		return web.Fail(err)
	}
	if service.ContainerName == nil && (!service.IsCompose() || service.Status == models.ServiceCreated) {
		return web.Invalid("service", "The service hasn't been deployed yet.")
	}

	engine, err := actions.EngineFor(r, &service)
	if err != nil {
		return web.Fail(err)
	}
	var logs *process.Running
	if service.IsCompose() {
		logs, err = engine.ComposeLogs(r, service.Slug(), 200)
	} else {
		logs, err = engine.Logs(r, *service.ContainerName, 200)
	}
	if err != nil {
		return web.Fail(err)
	}

	return web.StreamEvents(func(send func(web.Event) error) error {
		for chunk := range logs.Chunks(r) {
			if err := send(web.Event{Data: chunk}); err != nil {
				return err
			}
		}

		return nil
	})
}
