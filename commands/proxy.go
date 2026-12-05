package commands

import (
	"context"

	"go.laravel.com/console"

	"app/actions"
	"app/services"
)

// InstallProxy runs Traefik, which routes every service domain and issues its certificate.
type InstallProxy struct{}

func (*InstallProxy) Name() string        { return "proxy:install" }
func (*InstallProxy) Description() string { return "Run the Traefik reverse proxy on ports 80 and 443" }

func (*InstallProxy) Run(ctx context.Context, c *console.Console) error {
	if err := actions.StartProxy(ctx); err != nil {
		return err
	}

	c.Line("Traefik is running on the " + services.From(ctx).Docker.Network + " network.")

	return nil
}
