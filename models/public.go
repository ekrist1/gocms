package models

import (
	"context"
	"time"

	"go.laravel.com/model"
)

// PublicEntries queries the entries that visitors may see: those that are
// published and, where their collection hides future or past dates, not
// scheduled or expired. It applies the same rules as [Entry.ComputeStatus].
func PublicEntries(ctx context.Context) (*model.Builder[Entry], error) {
	collections, err := model.Query[Collection]().Get(ctx)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	q := model.Query[Entry]().WhereEq("published", true)
	for _, col := range collections {
		hide := func(operator string) {
			q = q.WhereGroup(func(g *model.Builder[Entry]) *model.Builder[Entry] {
				return g.WhereNe("collection", col.Handle).OrWhereGroup(func(g *model.Builder[Entry]) *model.Builder[Entry] {
					return g.WhereNull("date")
				}).OrWhere("date", operator, now)
			})
		}
		if !col.Settings.V.Dated {
			continue
		}
		if col.Settings.V.FutureDateBehavior == "private" {
			hide("<=")
		}
		if col.Settings.V.PastDateBehavior == "private" {
			hide(">=")
		}
	}
	return q, nil
}
