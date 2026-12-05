package actions

import (
	"context"
	"errors"
	"fmt"

	"go.laravel.com/model"

	"app/docker"
	"app/models"
	"app/services"
)

var ErrServerNotReady = errors.New("the service's server isn't ready; validate it on the Servers page")

// EngineFor returns the Docker engine the service runs on: the local daemon, or its server's daemon through an SSH tunnel.
func EngineFor(ctx context.Context, svc *models.Service) (docker.Engine, error) {
	if svc.ServerID == nil {
		return services.From(ctx).Docker, nil
	}

	server, err := model.Find[models.Server](ctx, *svc.ServerID)
	if err != nil {
		return docker.Engine{}, err
	}
	if server.Status != models.ServerReady {
		return docker.Engine{}, ErrServerNotReady
	}

	return ServerEngine(ctx, &server)
}

func ServerEngine(ctx context.Context, server *models.Server) (docker.Engine, error) {
	socket, err := services.From(ctx).Tunnels.Socket(ctx, server.ID.String(), server.Target())
	if err != nil {
		return docker.Engine{}, fmt.Errorf("connecting to %s: %w", server.Name, err)
	}

	engine := services.From(ctx).Docker
	engine.Host = "unix://" + socket

	return engine, nil
}
