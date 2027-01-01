package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createCMSSEORedirectsTables(ctx context.Context) error {
	if err := schema.Create(ctx, "cms_seo_defaults", func(table *schema.Blueprint) {
		table.ID()
		table.String("handle").Index()
		table.String("site").Default("default").Index()
		table.JSONB("data")
		table.Timestamps()

		table.Unique("handle", "site").Name("cms_seo_defaults_handle_site_unique")
	}); err != nil {
		return err
	}

	return schema.Create(ctx, "cms_redirects", func(table *schema.Blueprint) {
		table.String("id").Length(36).Primary()
		table.String("source").Index()
		table.String("destination").Default("")
		table.Integer("type").Default(301)
		table.String("match_type").Default("exact")
		table.String("site").Nullable().Index()
		table.Boolean("enabled").Default(true).Index()
		table.BigInteger("hits").Default(0)
		table.Timestamp("last_hit_at").Nullable()
		table.String("description").Nullable()
		table.Timestamps()
	})
}
