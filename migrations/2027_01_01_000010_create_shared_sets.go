package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createSharedSets(ctx context.Context) error {
	return schema.Create(ctx, "shared_sets", func(table *schema.Blueprint) {
		table.ID()
		table.String("handle").Unique()
		table.JSONB("data")
		table.Timestamps()
	})
}
