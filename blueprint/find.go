package blueprint

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"go.laravel.com/model"

	"github.com/ekrist1/gocms/models"
)

// ForTerm returns the blueprint of a taxonomy's terms, or nil if it has none. A
// taxonomy with several uses the one with the given handle, or else the first.
// The form always has a title.
func ForTerm(ctx context.Context, taxonomy, handle string) (*ResolvedSchema, error) {
	schema, err := FindAndResolve(ctx, "taxonomies."+taxonomy, handle)
	if errors.Is(err, sql.ErrNoRows) {
		if handle != "" && handle != taxonomy {
			return nil, fmt.Errorf("%w: unknown term blueprint %q", ErrDefinition, handle)
		}
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(schema.Fields, func(f ResolvedField) bool { return f.Handle == "title" }) {
		title := ResolvedField{Handle: "title", Type: "text", Display: "Title", Width: 100, Validate: []string{"required"}, Raw: map[string]any{"type": "text"}}
		if len(schema.Tabs) == 0 {
			schema.Tabs = []ResolvedTab{{Handle: "main", Display: "Main"}}
		}
		tab := &schema.Tabs[0]
		title.Tab = tab.Handle
		tab.Sections = slices.Insert(tab.Sections, 0, ResolvedSection{Fields: []ResolvedField{title}})
		schema.Fields = slices.Insert(schema.Fields, 0, title)
	}
	return schema, nil
}

// ForGlobal returns the blueprint of a global set, or nil if it has none.
func ForGlobal(ctx context.Context, handle string) (*ResolvedSchema, error) {
	bp, err := model.Query[models.Blueprint]().WhereEq("namespace", "globals").WhereEq("handle", handle).First(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return Resolve(ctx, &bp)
}
