package migrations

import (
	"context"
	"encoding/json"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func contentServices(ctx context.Context) error {
	if err := schema.Alter(ctx, "cms_redirects", func(t *schema.Blueprint) { t.Index("site", "entry_id") }); err != nil {
		return err
	}
	if err := schema.Create(ctx, "cms_seo_pages", func(t *schema.Blueprint) { t.ID(); t.BigInteger("report_id").Index(); t.JSONB("result") }); err != nil {
		return err
	}
	if err := schema.Alter(ctx, "cms_seo_reports", func(t *schema.Blueprint) { t.Integer("page_count").Default(0) }); err != nil {
		return err
	}
	reports, err := db.Table("cms_seo_reports").Get[struct {
		ID    int64
		Pages db.JSON[[]json.RawMessage]
	}](ctx)
	if err != nil {
		return err
	}
	for _, report := range reports {
		for _, page := range report.Pages.V {
			if err := db.Table("cms_seo_pages").Insert(ctx, db.Values{"report_id": report.ID, "result": db.NewJSON(page)}); err != nil {
				return err
			}
		}
		if _, err := db.Table("cms_seo_reports").WhereEq("id", report.ID).Update(ctx, db.Values{"page_count": len(report.Pages.V)}); err != nil {
			return err
		}
	}
	if err := schema.Alter(ctx, "cms_seo_reports", func(t *schema.Blueprint) { t.DropColumn("pages") }); err != nil {
		return err
	}
	if err := schema.Create(ctx, "cms_entry_index", func(t *schema.Blueprint) {
		t.ID()
		t.String("entry_id").Length(36).Index()
		t.Text("asset").Index()
		t.Text("search_text")
		t.Text("preview")
	}); err != nil {
		return err
	}
	return schema.Alter(ctx, "entries", func(t *schema.Blueprint) { t.BigInteger("version").Default(0); t.Index("site", "uri") })
}
