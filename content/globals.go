package content

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/ekrist1/gocms/models"
)

// GlobalsBySite loads all localized values once for listing global sets.
func GlobalsBySite(ctx context.Context, site string) (map[string]models.GlobalVariables, error) {
	rows, err := model.Query[models.GlobalVariables]().WhereEq("site", site).Get(ctx)
	if err != nil {
		return nil, err
	}
	byHandle := make(map[string]models.GlobalVariables, len(rows))
	for _, row := range rows {
		byHandle[row.Handle] = row
	}
	return byHandle, nil
}

// CreateGlobal creates the definition and its first locale atomically.
func CreateGlobal(ctx context.Context, set models.GlobalSet, site string, data map[string]any) error {
	return db.Transaction(ctx, func(tx context.Context) error {
		if err := model.Create(tx, &set); err != nil {
			return err
		}
		return model.Create(tx, &models.GlobalVariables{Handle: set.Handle, Site: site, Data: db.NewJSON(data)})
	})
}

// UpdateGlobal stores already validated values for a single locale and
// optionally renames the global set. An empty title leaves the name alone.
func UpdateGlobal(ctx context.Context, set models.GlobalSet, row models.GlobalVariables, title string, data map[string]any) error {
	return db.Transaction(ctx, func(tx context.Context) error {
		if title != "" {
			if err := model.Update(tx, &set, db.Values{"title": title}); err != nil {
				return err
			}
		}
		if row.ID != 0 {
			return model.Update(tx, &row, db.Values{"data": db.NewJSON(data)})
		}
		row.Handle = set.Handle
		row.Data = db.NewJSON(data)
		return model.Create(tx, &row)
	})
}

func DeleteGlobal(ctx context.Context, set models.GlobalSet) error {
	return db.Transaction(ctx, func(tx context.Context) error {
		if _, err := model.Query[models.GlobalVariables]().WhereEq("handle", set.Handle).Delete(tx); err != nil {
			return err
		}
		return model.Delete(tx, &set)
	})
}
