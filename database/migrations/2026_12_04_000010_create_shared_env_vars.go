package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func createSharedEnvVars(ctx context.Context) error {
	err := schema.Create(ctx, "shared_env_vars", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignUUID("environment_id").Constrained().CascadeOnDelete()
		table.String("key")
		table.Text("value")
		table.Boolean("is_secret").Default(false)
		table.Timestamps()

		table.Unique("environment_id", "key")
	})
	if err != nil {
		return err
	}

	// Running containers still sit on the old shared network until they're redeployed onto their environment's own.
	_, err = db.Exec(ctx, "UPDATE services SET needs_redeploy = true WHERE status = 'running'")

	return err
}
