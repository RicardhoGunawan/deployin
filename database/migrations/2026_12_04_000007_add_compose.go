package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addCompose(ctx context.Context) error {
	err := schema.Alter(ctx, "services", func(table *schema.Blueprint) {
		table.Text("compose_file").Nullable()
	})
	if err != nil {
		return err
	}

	err = schema.Alter(ctx, "deployments", func(table *schema.Blueprint) {
		table.Text("compose_file").Nullable()
	})
	if err != nil {
		return err
	}

	return schema.Alter(ctx, "domains", func(table *schema.Blueprint) {
		table.String("compose_service").Nullable()
	})
}
