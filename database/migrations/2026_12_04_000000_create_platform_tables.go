package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createPlatformTables(ctx context.Context) error {
	tables := []struct {
		name   string
		define func(*schema.Blueprint)
	}{
		{"teams", func(table *schema.Blueprint) {
			table.ID()
			table.String("name")
			table.ForeignID("owner_id").References("users")
			table.Timestamps()
		}},
		{"team_user", func(table *schema.Blueprint) {
			table.ID()
			table.ForeignID("team_id").Constrained().CascadeOnDelete()
			table.ForeignID("user_id").Constrained().CascadeOnDelete()
			table.String("role")
			table.Timestamps()

			table.Unique("team_id", "user_id")
		}},
		{"settings", func(table *schema.Blueprint) {
			table.String("key").Primary()
			table.Text("value")
			table.Timestamps()
		}},
		{"projects", func(table *schema.Blueprint) {
			table.UUID("id").Primary()
			table.ForeignID("team_id").Constrained().CascadeOnDelete()
			table.String("name")
			table.Text("description").Nullable()
			table.Timestamps()
		}},
		{"environments", func(table *schema.Blueprint) {
			table.UUID("id").Primary()
			table.ForeignUUID("project_id").Constrained().CascadeOnDelete()
			table.String("name")
			table.Timestamps()

			table.Unique("project_id", "name")
		}},
		{"services", func(table *schema.Blueprint) {
			table.UUID("id").Primary()
			table.ForeignUUID("environment_id").Constrained().CascadeOnDelete()
			table.String("name")
			table.String("source_type").Default("image")
			table.String("image")
			table.Integer("internal_port").Nullable()
			table.String("start_command").Nullable()
			table.Double("cpu_limit").Nullable()
			table.BigInteger("memory_limit_mb").Nullable()
			table.String("restart_policy").Default("unless-stopped")
			table.String("status").Default("created")
			table.String("container_name").Nullable()
			table.Boolean("needs_redeploy").Default(false)
			table.Timestamps()
		}},
		{"deployments", func(table *schema.Blueprint) {
			table.UUID("id").Primary()
			table.ForeignUUID("service_id").Constrained().CascadeOnDelete()
			table.ForeignID("triggered_by").Nullable().References("users").NullOnDelete()
			table.String("trigger_type")
			table.String("image")
			table.String("container_name").Nullable()
			table.String("status")
			table.Text("log").Default("")
			table.Text("error").Nullable()
			table.Timestamp("started_at").Nullable()
			table.Timestamp("finished_at").Nullable()
			table.Timestamps()

			table.Index("service_id", "created_at")
		}},
		{"domains", func(table *schema.Blueprint) {
			table.UUID("id").Primary()
			table.ForeignUUID("service_id").Constrained().CascadeOnDelete()
			table.String("host").Unique()
			table.Integer("port").Nullable()
			table.String("path_prefix").Default("/")
			table.Boolean("https_enabled").Default(true)
			table.Timestamps()
		}},
		{"env_vars", func(table *schema.Blueprint) {
			table.ID()
			table.ForeignUUID("service_id").Constrained().CascadeOnDelete()
			table.String("key")
			table.Text("value")
			table.Boolean("is_secret").Default(false)
			table.Timestamps()

			table.Unique("service_id", "key")
		}},
		{"audit_logs", func(table *schema.Blueprint) {
			table.ID()
			table.ForeignID("team_id").Nullable().Constrained().NullOnDelete()
			table.ForeignID("user_id").Nullable().Constrained().NullOnDelete()
			table.String("action")
			table.String("subject_type").Nullable()
			table.String("subject_id").Nullable()
			table.JSONB("metadata").Nullable()
			table.String("ip").Nullable()
			table.Text("user_agent").Nullable()
			table.Timestamps()

			table.Index("team_id", "created_at")
		}},
	}

	for _, t := range tables {
		if err := schema.Create(ctx, t.name, t.define); err != nil {
			return err
		}
	}

	return nil
}
