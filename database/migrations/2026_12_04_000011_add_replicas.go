package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addReplicas(ctx context.Context) error {
	return schema.Alter(ctx, "services", func(table *schema.Blueprint) {
		table.Integer("replicas").Default(1)
	})
}
