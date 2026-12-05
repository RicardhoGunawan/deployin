package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addTeamsAndAccountSecurity(ctx context.Context) error {
	err := schema.Alter(ctx, "users", func(table *schema.Blueprint) {
		table.ForeignID("current_team_id").Nullable().References("teams").NullOnDelete()
		table.Text("two_factor_secret").Nullable()
		table.Text("two_factor_recovery_codes").Nullable()
		table.Timestamp("two_factor_confirmed_at").Nullable()
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "team_invitations", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("team_id").Constrained().CascadeOnDelete()
		table.String("email")
		table.String("role")
		table.String("token_hash").Unique()
		table.ForeignID("invited_by").References("users").CascadeOnDelete()
		table.Timestamp("expires_at")
		table.Timestamps()

		table.Unique("team_id", "email")
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "api_tokens", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.ForeignID("team_id").Constrained().CascadeOnDelete()
		table.String("name")
		table.String("token_hash").Unique()
		table.Timestamp("last_used_at").Nullable()
		table.Timestamp("expires_at").Nullable()
		table.Timestamps()
	})
}
