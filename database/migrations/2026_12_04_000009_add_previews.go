package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addPreviews(ctx context.Context) error {
	return schema.Alter(ctx, "services", func(table *schema.Blueprint) {
		table.Boolean("previews_enabled").Default(false)
		table.ForeignUUID("preview_of").Nullable().References("services").CascadeOnDelete()
		table.Integer("pr_number").Nullable()

		table.Unique("preview_of", "pr_number")
	})
}
