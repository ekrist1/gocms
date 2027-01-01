package migrations

import (
	"context"
	"go.laravel.com/schema"
)

func createEntryRevisions(ctx context.Context) error {
	return schema.Create(ctx, "cms_entry_revisions", func(t *schema.Blueprint) {
		t.ID()
		t.String("entry_id").Length(36).Index()
		t.String("collection").Index()
		t.String("author")
		t.String("kind")
		t.JSONB("snapshot")
		t.Timestamps()
	})
}
