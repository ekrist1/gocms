package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createCMSBlueprintsFieldsetsTables(ctx context.Context) error {
	if err := schema.Create(ctx, "blueprints", func(table *schema.Blueprint) {
		table.ID()
		table.String("namespace").Default("")
		table.String("handle")
		table.JSONB("data")
		table.Timestamps()

		table.Unique("namespace", "handle").Name("blueprints_namespace_handle_unique")
	}); err != nil {
		return err
	}

	return schema.Create(ctx, "fieldsets", func(table *schema.Blueprint) {
		table.ID()
		table.String("handle").Unique()
		table.JSONB("data")
		table.Timestamps()
	})
}
