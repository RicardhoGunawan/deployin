package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createScheduledTasks(ctx context.Context) error {
	err := schema.Create(ctx, "scheduled_tasks", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignUUID("service_id").Constrained().CascadeOnDelete()
		table.String("name")
		table.String("cron")
		table.Text("command")
		table.String("compose_service").Nullable()
		table.Boolean("enabled").Default(true)
		table.Timestamp("last_run_at").Nullable()
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "scheduled_task_runs", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("scheduled_task_id").Constrained().CascadeOnDelete()
		table.String("trigger_type")
		table.String("status")
		table.Text("output").Nullable()
		table.Timestamp("started_at").Nullable()
		table.Timestamp("finished_at").Nullable()
		table.Timestamps()

		table.Index("scheduled_task_id", "created_at")
	})
}
