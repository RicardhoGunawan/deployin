package services

import (
	"context"
	"os"
	"path/filepath"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"app/docker"
	"app/remote"
	"app/terminal"
)

type Services struct {
	Docker docker.Engine

	// BuildDir holds the repository checkouts of running builds.
	BuildDir string

	// DropDir keeps the latest uploaded zip of each Drop service, so a redeploy rebuilds it.
	DropDir string

	// Tunnels holds the SSH connections to remote servers' Docker daemons.
	Tunnels *remote.Tunnels

	// Terminals holds the open web terminal sessions.
	Terminals *terminal.Sessions

	// PanelImage and PanelDir are the panel's own image and the host folder of its checkout, written by install.sh.
	// Without both, the panel can't update itself.
	PanelImage string
	PanelDir   string
}

func New(env *config.Env, app *laravel.App) Services {
	return Services{
		Docker:    docker.Engine{Network: env.String("PAAS_PROXY_NETWORK", "paas-proxy")},
		BuildDir:  env.String("PAAS_BUILD_DIR", filepath.Join(os.TempDir(), "paas-builds")),
		DropDir:   env.String("PAAS_DROP_DIR", filepath.Join("storage", "app", "drops")),
		Tunnels:   remote.NewTunnels(),
		Terminals: terminal.NewSessions(),

		PanelImage: env.String("DEPLOYIN_IMAGE", ""),
		PanelDir:   env.String("DEPLOYIN_DIR", ""),
	}
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}
