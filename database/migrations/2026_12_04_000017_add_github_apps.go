package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addGitHubApps(ctx context.Context) error {
	return schema.Alter(ctx, "git_providers", func(table *schema.Blueprint) {
		table.BigInteger("app_id").Nullable().Unique()
		table.String("app_slug").Nullable()
		table.Text("private_key").Nullable()
		table.Text("webhook_secret").Nullable()
		table.BigInteger("installation_id").Nullable()
	})
}
