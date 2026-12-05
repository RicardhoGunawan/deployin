package actions

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/models"
	"app/remote"
	"app/services"
)

const installDocker = `command -v docker >/dev/null 2>&1 || (curl -fsSL https://get.docker.com | sh)`

// ValidateServer connects, pins the host key the first time, and records whether Docker answers.
func ValidateServer(ctx context.Context, server *models.Server) error {
	values := db.Values{"error": nil}
	defer func() { _ = model.Update(context.WithoutCancel(ctx), server, values) }()

	client, hostKey, err := remote.Dial(ctx, server.Target())
	if err != nil {
		values["status"] = models.ServerUnreachable
		values["error"] = err.Error()

		return err
	}
	defer client.Close()

	if server.HostKey == nil {
		values["host_key"] = hostKey
	}
	values["last_seen_at"] = date.Now(ctx)

	version, err := remote.Run(client, `docker version --format '{{.Server.Version}}'`)
	if err != nil {
		values["status"] = models.ServerPending
		values["error"] = "Connected, but Docker isn't usable yet. Bootstrap the server to install it. (" + err.Error() + ")"

		return nil
	}

	values["status"] = models.ServerReady
	values["docker_version"] = strings.TrimSpace(version)

	return nil
}

type BootstrapServer struct {
	ServerID string `json:"server_id"`
}

func (BootstrapServer) JobName() string { return "servers.bootstrap" }

func (BootstrapServer) JobOptions() queue.Options { return queue.Options{Timeout: 20 * time.Minute} }

// Handle installs Docker if it's missing, then the proxy network and Traefik.
func (j BootstrapServer) Handle(ctx context.Context) error {
	server, err := model.Find[models.Server](ctx, j.ServerID)
	if err != nil {
		return err
	}

	if err := bootstrap(ctx, &server); err != nil {
		return model.Update(ctx, &server, db.Values{"status": models.ServerPending, "error": "Bootstrap failed: " + err.Error()})
	}

	return ValidateServer(ctx, &server)
}

func bootstrap(ctx context.Context, server *models.Server) error {
	client, _, err := remote.Dial(ctx, server.Target())
	if err != nil {
		return err
	}
	_, err = remote.Run(client, installDocker)
	client.Close()
	if err != nil {
		return fmt.Errorf("installing Docker: %w", err)
	}

	services.From(ctx).Tunnels.Close(server.ID.String())
	engine, err := ServerEngine(ctx, server)
	if err != nil {
		return err
	}

	email, err := models.Setting(ctx, models.SettingACMEEmail)
	if err != nil {
		return err
	}

	return engine.InstallProxy(ctx, email, "") // shortcut: remote proxies use HTTP-01 only; pass the DNS token here to give them wildcards
}

func StartBootstrap(ctx context.Context, server *models.Server) error {
	if server.HostKey == nil {
		return fmt.Errorf("validate the connection first")
	}
	if err := model.Update(ctx, server, db.Values{"status": models.ServerBootstrap, "error": nil}); err != nil {
		return err
	}

	_, err := queue.Dispatch(ctx, BootstrapServer{ServerID: server.ID.String()})

	return err
}
