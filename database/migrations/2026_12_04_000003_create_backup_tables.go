package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createBackupTables(ctx context.Context) error {
	err := schema.Alter(ctx, "services", func(table *schema.Blueprint) {
		table.String("database_engine").Nullable()
		table.String("volume_name").Nullable()
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "backup_destinations", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("team_id").Constrained().CascadeOnDelete()
		table.String("type")
		table.String("name")
		table.Text("config")
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "backup_policies", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignUUID("service_id").Unique().Constrained().CascadeOnDelete()
		table.ForeignID("destination_id").References("backup_destinations").CascadeOnDelete()
		table.String("frequency")
		table.Integer("keep").Default(7)
		table.Boolean("enabled").Default(true)
		table.Timestamp("last_run_at").Nullable()
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "backups", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("team_id").Constrained().CascadeOnDelete()
		table.ForeignUUID("service_id").Nullable().Constrained().CascadeOnDelete()
		table.ForeignID("destination_id").References("backup_destinations").CascadeOnDelete()
		table.String("trigger_type")
		table.String("status")
		table.String("path").Nullable()
		table.BigInteger("size_bytes").Nullable()
		table.Text("error").Nullable()
		table.Timestamp("started_at").Nullable()
		table.Timestamp("finished_at").Nullable()
		table.Timestamps()

		table.Index("service_id", "status")
	})
}
