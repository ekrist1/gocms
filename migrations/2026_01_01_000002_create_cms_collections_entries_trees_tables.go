package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createCMSCollectionsEntriesTreesTables mirrors Statamic Eloquent Driver's
// collections, entries, and trees schema so Statamic content copies over directly.
func createCMSCollectionsEntriesTreesTables(ctx context.Context) error {
	if err := schema.Create(ctx, "collections", func(table *schema.Blueprint) {
		table.ID()
		table.String("handle").Unique()
		table.String("title")
		table.JSONB("settings")
		table.Timestamps()
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "entries", func(table *schema.Blueprint) {
		table.String("id").Length(36).Primary()
		table.String("site").Index()
		table.String("origin_id").Length(36).Nullable().Index()
		table.Boolean("published").Default(true).Index()
		table.String("status").Default("published").Index()
		table.String("slug").Index()
		table.String("uri").Nullable().Index()
		table.Timestamp("date").Nullable().Index()
		table.Integer("order").Nullable().Index()
		table.String("collection").Index()
		table.String("blueprint").Default("").Index()
		table.JSONB("data")
		table.Timestamps()

		table.Index("collection", "site", "published")
		table.Index("collection", "site", "slug")
	}); err != nil {
		return err
	}

	return schema.Create(ctx, "trees", func(table *schema.Blueprint) {
		table.ID()
		table.String("handle")
		table.String("type")
		table.String("site")
		table.JSONB("tree")
		table.JSONB("settings")
		table.Timestamps()

		table.Unique("handle", "type", "site").Name("trees_handle_type_site_unique")
	})
}
