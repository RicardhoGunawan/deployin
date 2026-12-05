package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// app_name keeps the name hostnames and containers were derived from when a service is renamed; "" means it was never renamed.
func addServiceAppName(ctx context.Context) error {
	return schema.Alter(ctx, "services", func(table *schema.Blueprint) {
		table.String("app_name").Default("")
	})
}
