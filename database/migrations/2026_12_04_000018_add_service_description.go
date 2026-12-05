package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addServiceDescription(ctx context.Context) error {
	return schema.Alter(ctx, "services", func(table *schema.Blueprint) {
		table.Text("description").Nullable()
	})
}
