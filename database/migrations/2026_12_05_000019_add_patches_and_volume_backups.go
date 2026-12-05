package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addPatchesAndVolumeBackups(ctx context.Context) error {
	err := schema.Create(ctx, "service_patches", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignUUID("service_id").Constrained().CascadeOnDelete()
		table.String("type")
		table.String("file_path")
		table.Text("content")
		table.Boolean("enabled").Default(true)
		table.Timestamps()
		table.Unique("service_id", "file_path")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "volume_backups", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignUUID("service_id").Constrained().CascadeOnDelete()
		table.ForeignID("volume_id").References("service_volumes").CascadeOnDelete()
		table.ForeignID("destination_id").References("backup_destinations").CascadeOnDelete()
		table.String("name")
		table.String("cron")
		table.Integer("keep").Default(7)
		table.Boolean("turn_off").Default(false)
		table.Boolean("enabled").Default(true)
		table.Timestamp("last_run_at").Nullable()
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	return schema.Alter(ctx, "backups", func(table *schema.Blueprint) {
		table.ForeignID("volume_backup_id").Nullable().References("volume_backups").CascadeOnDelete()
	})
}
