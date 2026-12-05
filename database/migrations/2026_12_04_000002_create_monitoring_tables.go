package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createMonitoringTables(ctx context.Context) error {
	err := schema.Create(ctx, "metric_samples", func(table *schema.Blueprint) {
		table.ID()
		table.String("target_type")
		table.String("target_id")
		table.String("resolution")
		table.Timestamp("ts")
		table.Double("cpu_pct").Nullable()
		table.BigInteger("mem_bytes").Nullable()
		table.BigInteger("mem_limit").Nullable()
		table.BigInteger("net_rx").Nullable()
		table.BigInteger("net_tx").Nullable()
		table.BigInteger("blk_read").Nullable()
		table.BigInteger("blk_write").Nullable()
		table.BigInteger("disk_used").Nullable()
		table.BigInteger("disk_total").Nullable()

		table.Unique("target_type", "target_id", "resolution", "ts")
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "notification_channels", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("team_id").Constrained().CascadeOnDelete()
		table.String("type")
		table.String("name")
		table.Text("config")
		table.Boolean("enabled").Default(true)
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "alert_rules", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("team_id").Constrained().CascadeOnDelete()
		table.String("name")
		table.String("metric")
		table.ForeignUUID("service_id").Nullable().Constrained().CascadeOnDelete()
		table.Double("threshold").Nullable()
		table.Integer("duration_minutes").Default(5)
		table.Integer("cooldown_minutes").Default(30)
		table.Boolean("enabled").Default(true)
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "alerts", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("rule_id").References("alert_rules").CascadeOnDelete()
		table.String("target_id")
		table.String("status")
		table.Text("message")
		table.Timestamp("fired_at")
		table.Timestamp("notified_at").Nullable()
		table.Timestamp("resolved_at").Nullable()
		table.Timestamps()

		table.Index("rule_id", "target_id", "status")
	})
}
