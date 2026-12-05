package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addBackupRestores(ctx context.Context) error {
	return schema.Alter(ctx, "backups", func(table *schema.Blueprint) {
		table.String("restore_status").Nullable()
		table.Text("restore_error").Nullable()
		table.Timestamp("restored_at").Nullable()
	})
}
