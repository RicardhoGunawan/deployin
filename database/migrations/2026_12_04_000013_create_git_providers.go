package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createGitProviders(ctx context.Context) error {
	err := schema.Create(ctx, "git_providers", func(table *schema.Blueprint) {
		table.UUID("id").Primary()
		table.ForeignID("team_id").Constrained().CascadeOnDelete()
		table.String("type")
		table.String("name")
		table.String("api_url")
		table.String("username")
		table.Text("token")
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	return schema.Alter(ctx, "services", func(table *schema.Blueprint) {
		table.ForeignUUID("git_provider_id").Nullable().References("git_providers").RestrictOnDelete()
	})
}
