package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createServiceAdvanced(ctx context.Context) error {
	tables := map[string]func(*schema.Blueprint){
		"service_redirects": func(table *schema.Blueprint) {
			table.Text("regex")
			table.Text("replacement")
			table.Boolean("permanent").Default(false)
		},
		"service_basic_auths": func(table *schema.Blueprint) {
			table.String("username")
			table.String("password_hash")
			table.Unique("service_id", "username")
		},
		"service_volumes": func(table *schema.Blueprint) {
			table.String("name")
			table.String("mount_path")
			table.Unique("service_id", "name")
			table.Unique("service_id", "mount_path")
		},
	}
	for name, columns := range tables {
		err := schema.Create(ctx, name, func(table *schema.Blueprint) {
			table.ID()
			table.ForeignUUID("service_id").Constrained().CascadeOnDelete()
			columns(table)
			table.Timestamps()
		})
		if err != nil {
			return err
		}
	}

	return nil
}
