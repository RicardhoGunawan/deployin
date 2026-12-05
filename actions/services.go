package actions

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"uuid"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/docker"
	"app/models"
)

var ErrNotDeployed = errors.New("the service has no container yet, deploy it first")

func StartService(ctx context.Context, svc *models.Service) error {
	return power(ctx, svc, docker.Engine.Start, "start", models.ServiceRunning)
}

func StopService(ctx context.Context, svc *models.Service) error {
	return power(ctx, svc, docker.Engine.Stop, "stop", models.ServiceStopped)
}

func RestartService(ctx context.Context, svc *models.Service) error {
	return power(ctx, svc, docker.Engine.Restart, "restart", models.ServiceRunning)
}

// DeleteService removes the service's containers, and its data volume only when deleteVolume says the user confirmed it.
func DeleteService(ctx context.Context, svc *models.Service, deleteVolume bool) error {
	previews, err := model.Query[models.Service]().WhereEq("preview_of", svc.ID).Get(ctx)
	if err != nil {
		return err
	}
	for _, preview := range previews {
		if err := DeleteService(ctx, &preview, false); err != nil {
			return fmt.Errorf("removing preview %s: %w", preview.Name, err)
		}
	}

	engine, err := EngineFor(ctx, svc)
	if err != nil {
		return err
	}
	UnregisterWebhook(ctx, svc)

	if svc.IsCompose() {
		if err := engine.ComposeDown(ctx, svc.Slug(), deleteVolume); err != nil {
			return fmt.Errorf("removing the compose project: %w", err)
		}

		return forget(ctx, engine, svc)
	}

	containers, err := engine.Containers(ctx, ServiceLabel(svc))
	if err != nil {
		return fmt.Errorf("listing containers: %w", err)
	}
	if err := engine.Remove(ctx, containers...); err != nil {
		return fmt.Errorf("removing containers: %w", err)
	}
	if deleteVolume && svc.VolumeName != nil {
		if err := engine.RemoveVolume(ctx, *svc.VolumeName); err != nil {
			return fmt.Errorf("removing the data volume: %w", err)
		}
	}
	if deleteVolume {
		volumes, err := model.Query[models.ServiceVolume]().WhereEq("service_id", svc.ID).Get(ctx)
		if err != nil {
			return err
		}
		for _, v := range volumes {
			if err := engine.RemoveVolume(ctx, v.DockerName(svc)); err != nil {
				return fmt.Errorf("removing volume %s: %w", v.Name, err)
			}
		}
	}

	_ = os.Remove(DropPath(ctx, svc))

	return forget(ctx, engine, svc)
}

func ServiceLabel(svc *models.Service) string {
	return "paas.service=" + svc.ID.String()
}

func power(ctx context.Context, svc *models.Service, action func(docker.Engine, context.Context, string) error, verb string, status models.ServiceStatus) error {
	if svc.ContainerName == nil && (!svc.IsCompose() || svc.Status == models.ServiceCreated) {
		return ErrNotDeployed
	}
	engine, err := EngineFor(ctx, svc)
	if err != nil {
		return err
	}
	if svc.IsCompose() {
		err = engine.Compose(ctx, svc.Slug(), verb)
	} else {
		err = eachReplica(ctx, engine, svc, func(name string) error { return action(engine, ctx, name) })
	}
	if err != nil {
		return err
	}

	return model.Update(ctx, svc, db.Values{"status": status})
}

// TerminalContainer names the container a terminal opens a shell in.
func TerminalContainer(ctx context.Context, svc *models.Service, composeService *string) (string, error) {
	if svc.Status != models.ServiceRunning {
		return "", errors.New("the service isn't running")
	}
	if !svc.IsCompose() {
		if svc.ContainerName == nil {
			return "", ErrNotDeployed
		}
		return *svc.ContainerName, nil
	}
	if svc.ComposeFile == nil || composeService == nil {
		return "", errors.New("choose a compose service")
	}
	names, err := ValidateCompose(ctx, *svc.ComposeFile)
	if err != nil || !slices.Contains(names, *composeService) {
		return "", errors.New("choose one of the compose file's services")
	}

	return svc.Slug() + "-" + *composeService + "-1", nil
}

var ErrHostnameTaken = errors.New("another service in this environment already uses that name")

// EnsureHostnameFree keeps service names unique within an environment, since each one is a hostname there.
func EnsureHostnameFree(ctx context.Context, environmentID uuid.UUID, name string) error {
	candidate := models.Service{Name: name}
	siblings, err := model.Query[models.Service]().WhereEq("environment_id", environmentID).Get(ctx)
	if err != nil {
		return err
	}
	for _, s := range siblings {
		if s.Hostname() == candidate.Hostname() {
			return ErrHostnameTaken
		}
	}

	return nil
}

// forget deletes the service's record, and the environment's network once no service of the environment is left on
// that server.
func forget(ctx context.Context, engine docker.Engine, svc *models.Service) error {
	if err := model.Delete(ctx, svc); err != nil {
		return err
	}
	query := model.Query[models.Service]().WhereEq("environment_id", svc.EnvironmentID)
	if svc.ServerID == nil {
		query = query.WhereNull("server_id")
	} else {
		query = query.WhereEq("server_id", *svc.ServerID)
	}
	if left, err := query.Exists(ctx); err != nil || left {
		return err
	}

	return engine.RemoveNetwork(ctx, svc.NetworkName())
}

func eachReplica(ctx context.Context, engine docker.Engine, svc *models.Service, do func(name string) error) error {
	names, err := engine.Containers(ctx, ServiceLabel(svc))
	if err != nil {
		return err
	}
	if len(names) == 0 {
		names = []string{*svc.ContainerName}
	}
	for _, name := range names {
		if err := do(name); err != nil {
			return err
		}
	}

	return nil
}

// ServiceChanged marks the service for a redeploy, records the change and returns to the service page.
func ServiceChanged(r *web.Request, m *models.Membership, svc *models.Service, action string, metadata map[string]any) *web.Response {
	if err := model.Update(r, svc, db.Values{"needs_redeploy": true}); err != nil {
		return web.Fail(err)
	}
	if err := Audit(r, m.TeamID, action, Subject{Type: "service", ID: svc.ID.String()}, metadata); err != nil {
		return web.Fail(err)
	}

	return web.RedirectRoute("services.show", "service", svc.ID)
}
