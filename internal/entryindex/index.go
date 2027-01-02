// Package entryindex stores derived data for entry listings and asset lookups.
package entryindex

import (
	"context"
	"slices"
	"strings"

	"go.laravel.com/db"

	"github.com/ekrist1/gocms/blueprint"
	"github.com/ekrist1/gocms/models"
)

// An empty asset marks a fully indexed entry, including those without assets.
func Replace(ctx context.Context, e models.Entry, s *blueprint.ResolvedSchema) error {
	if _, err := db.Table("cms_entry_index").WhereEq("entry_id", e.ID).Delete(ctx); err != nil {
		return err
	}
	text, preview, refs := describe(ctx, s, e.Data.V)

	row := func(asset, text, preview string) db.Values {
		return db.Values{"entry_id": e.ID, "asset": asset, "search_text": text, "preview": preview}
	}
	rows := []db.Values{row("", strings.Join([]string{e.Title(), e.Slug, text}, " "), preview)}
	seen := map[string]bool{}
	for _, ref := range refs {
		if strings.Count(ref, "::") > 1 {
			ref = strings.TrimPrefix(ref, "asset::")
		}
		if !seen[ref] && ref != "" && len(ref) <= 1024 {
			seen[ref] = true
			rows = append(rows, row(ref, "", ""))
		}
	}
	for batch := range slices.Chunk(rows, 150) {
		if err := db.Table("cms_entry_index").Insert(ctx, batch...); err != nil {
			return err
		}
	}
	return nil
}

func describe(ctx context.Context, s *blueprint.ResolvedSchema, data map[string]any) (string, string, []string) {
	text, preview, refs := blueprint.Describe(ctx, s, data)
	var collect func(any)
	collect = func(v any) {
		switch v := v.(type) {
		case string:
			if strings.Contains(v, "::") {
				refs = append(refs, v)
			}
		case []any:
			for _, x := range v {
				collect(x)
			}
		case []string:
			for _, x := range v {
				collect(x)
			}
		case map[string]any:
			for _, x := range v {
				collect(x)
			}
		}
	}
	collect(data)

	return text, preview, refs
}
