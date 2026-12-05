package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addWWWRedirect(ctx context.Context) error {
	return schema.Alter(ctx, "domains", func(table *schema.Blueprint) {
		table.Boolean("www_redirect").Default(false)
	})
}
