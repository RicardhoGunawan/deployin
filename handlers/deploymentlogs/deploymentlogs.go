package deploymentlogs

import (
	"time"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

// Show streams the build log as server-sent events, sending only the text appended since the last event...
func Show(r *web.Request) *web.Response {
	m, err := models.CurrentMembership(r)
	if err != nil {
		return web.Fail(err)
	}

	deployment, err := models.TeamDeployments(m.TeamID).FromRoute(r, "deployment")
	if err != nil {
		return web.Fail(err)
	}

	return web.StreamEvents(func(send func(web.Event) error) error {
		sent := 0
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()

		for {
			if len(deployment.Log) > sent {
				if err := send(web.Event{Data: deployment.Log[sent:]}); err != nil {
					return err
				}
				sent = len(deployment.Log)
			}
			if err := send(web.Event{Name: "status", Data: string(deployment.Status)}); err != nil {
				return err
			}
			if deployment.IsFinished() {
				return nil
			}

			select {
			case <-r.Done():
				return nil
			case <-ticker.C:
			}

			if deployment, err = model.Fresh(r, &deployment); err != nil {
				return err
			}
		}
	})
}
