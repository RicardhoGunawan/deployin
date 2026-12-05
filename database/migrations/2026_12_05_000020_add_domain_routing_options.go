package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addDomainRoutingOptions(ctx context.Context) error {
	return schema.Alter(ctx, "domains", func(table *schema.Blueprint) {
		table.String("internal_path").Default("/")
		table.Boolean("strip_path").Default(false)
		table.String("certificate_type").Default("letsencrypt")
	})
}
