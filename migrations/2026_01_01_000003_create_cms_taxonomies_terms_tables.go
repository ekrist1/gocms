package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createCMSTaxonomiesTermsTables(ctx context.Context) error {
	if err := schema.Create(ctx, "taxonomies", func(table *schema.Blueprint) {
		table.ID()
		table.String("handle").Unique()
		table.String("title")
		table.JSONB("settings")
		table.Timestamps()
	}); err != nil {
		return err
	}

	return schema.Create(ctx, "taxonomy_terms", func(table *schema.Blueprint) {
		table.String("id").Length(36).Primary()
		table.String("site").Index()
		table.String("slug").Index()
		table.String("uri").Nullable().Index()
		table.String("taxonomy").Index()
		table.String("blueprint").Default("")
		table.JSONB("data")
		table.Timestamps()

		table.Unique("taxonomy", "slug", "site").Name("taxonomy_terms_taxonomy_slug_site_unique")
	})
}
