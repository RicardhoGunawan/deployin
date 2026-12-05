package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addGitProviderOAuth(ctx context.Context) error {
	return schema.Alter(ctx, "git_providers", func(table *schema.Blueprint) {
		table.Text("refresh_token").Nullable()
		table.Timestamp("token_expires_at").Nullable()
	})
}
