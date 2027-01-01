package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createCMSGlobalsTables(ctx context.Context) error {
	if err := schema.Create(ctx, "global_sets", func(table *schema.Blueprint) {
		table.ID()
		table.String("handle").Unique()
		table.String("title")
		table.JSONB("settings")
		table.Timestamps()
	}); err != nil {
		return err
	}

	return schema.Create(ctx, "global_set_variables", func(table *schema.Blueprint) {
		table.ID()
		table.String("handle").Index()
		table.String("site").Index()
		table.String("origin").Nullable()
		table.JSONB("data")
		table.Timestamps()

		table.Unique("handle", "site").Name("global_set_variables_handle_site_unique")
	})
}
