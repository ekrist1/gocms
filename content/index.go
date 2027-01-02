package content

import (
	"context"
	"reflect"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/ekrist1/gocms/blueprint"
	"github.com/ekrist1/gocms/internal/entryindex"
	"github.com/ekrist1/gocms/models"
	"github.com/ekrist1/gocms/search"
)

// Reindex rebuilds derived data without changing revisions. Migrations use
// the normal publishing pipeline and roll back the entire run on failure.
func Reindex(ctx context.Context, migrate bool) error {
	return rebuild(ctx, migrate, false, "", "")
}

// ReindexSearch rebuilds a named index and site. Empty values select all.
func ReindexSearch(ctx context.Context, handle, site string) error {
	return rebuild(ctx, false, true, handle, site)
}

func rebuild(ctx context.Context, migrate, onlySearch bool, handle, site string) error {
	return db.Transaction(ctx, func(tx context.Context) error {
		if err := search.Clear(tx, handle, site); err != nil {
			return err
		}
		if !onlySearch {
			if _, err := db.Table("cms_entry_index").WhereNotNull("entry_id").Delete(tx); err != nil {
				return err
			}
		}
		collections := map[string]models.Collection{}
		schemas := map[[2]string]*blueprint.ResolvedSchema{}
		q := model.Query[models.Entry]()
		if site != "" {
			q = q.WhereEq("site", site)
		}
		if names := search.From(tx).Collections(handle); len(names) > 0 {
			q = q.WhereIn("collection", names)
		}
		for entries, err := range q.ChunkByID(tx, 100) {
			if err != nil {
				return err
			}
			for _, e := range entries {
				key := [2]string{e.Collection, e.Blueprint}
				s, ok := schemas[key]
				if !ok {
					col, found := collections[e.Collection]
					if !found {
						col, err = model.Query[models.Collection]().WhereEq("handle", e.Collection).First(tx)
						if err != nil {
							return err
						}
						collections[e.Collection] = col
					}
					s, err = Schema(tx, col, e.Blueprint)
					if err != nil {
						return err
					}
					schemas[key] = s
				}
				if onlySearch {
					text, _, _ := blueprint.Describe(tx, s, e.Data.V)
					if err := search.Insert(tx, e, text, handle); err != nil {
						return err
					}
					continue
				}
				if migrate {
					before := models.CloneData(e.Data.V)
					if err := blueprint.Migrate(tx, s, e.Data.V); err != nil {
						return err
					}
					if !reflect.DeepEqual(before, e.Data.V) {
						if _, err := Save(tx, &e, Change{Author: "cms:reindex"}); err != nil {
							return err
						}
						continue
					}
				}
				if err := entryindex.Replace(tx, e, s); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// InvalidateIndex forces lookup to scan source documents until they are
// saved or reindexed. Fieldsets may be shared across all collections.
func InvalidateIndex(ctx context.Context) error {
	_, err := db.Table("cms_entry_index").WhereNotNull("entry_id").Delete(ctx)
	return err
}
