package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addGitHookID(ctx context.Context) error {
	return schema.Alter(ctx, "services", func(table *schema.Blueprint) {
		table.String("git_hook_id").Nullable()
	})
}
