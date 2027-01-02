package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func seoReports(ctx context.Context) error {
	if err := schema.Alter(ctx, "cms_redirects", func(t *schema.Blueprint) { t.String("entry_id").Nullable() }); err != nil {
		return err
	}
	if err := schema.Create(ctx, "cms_seo_reports", func(t *schema.Blueprint) {
		t.ID()
		t.String("site").Index()
		t.Integer("score")
		t.String("grade")
		t.JSONB("pages")
		t.Timestamps()
	}); err != nil {
		return err
	}
	return schema.Create(ctx, "cms_seo_misses", func(t *schema.Blueprint) {
		t.ID()
		t.String("site")
		t.String("path")
		t.BigInteger("hits").Default(0)
		t.Timestamps()
		t.Unique("site", "path").Name("cms_seo_misses_site_path")
	})
}
