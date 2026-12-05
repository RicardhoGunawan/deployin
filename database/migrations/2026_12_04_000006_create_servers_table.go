package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createServersTable(ctx context.Context) error {
	err := schema.Create(ctx, "servers", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignID("team_id").Constrained().CascadeOnDelete()
		table.String("name")
		table.String("host")
		table.Integer("port").Default(22)
		table.String("username").Default("root")
		table.Text("private_key")
		table.Text("public_key")
		table.Text("host_key").Nullable()
		table.String("status").Default("pending")
		table.String("docker_version").Nullable()
		table.Text("error").Nullable()
		table.Timestamp("last_seen_at").Nullable()
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	return schema.Alter(ctx, "services", func(table *schema.Blueprint) {
		table.ForeignUUID("server_id").Nullable().References("servers").RestrictOnDelete()
	})
}
