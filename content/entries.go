// Package content is the supported publishing API for applications and extensions.
// Callers authorize the operation before submitting a change.
package content

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/ekrist1/gocms/blueprint"
	"github.com/ekrist1/gocms/internal/entryindex"
	"github.com/ekrist1/gocms/models"
	"github.com/ekrist1/gocms/search"
)

var ErrBlueprint = errors.New("unknown collection blueprint")

// Schema resolves an explicit handle exactly. Only an omitted handle chooses
// the default. Collections without definitions use the built-in form.
func Schema(ctx context.Context, col models.Collection, handle string) (*blueprint.ResolvedSchema, error) {
	ns := "collections." + col.Handle
	defs, err := model.Query[models.Blueprint]().WhereEq("namespace", ns).OrderBy("id").Get(ctx)
	if err != nil {
		return nil, err
	}
	if len(defs) == 0 {
		if handle != "" && handle != col.Handle {
			return nil, ErrBlueprint
		}
		return blueprint.Resolve(ctx, &models.Blueprint{Namespace: ns, Handle: col.Handle, Data: db.NewJSON(blueprint.DefaultEntryData(col.Title, col.Settings.V.Taxonomies...))})
	}
	for i := range defs {
		if defs[i].Handle == handle || handle == "" && defs[i].Handle == col.Handle {
			return blueprint.Resolve(ctx, &defs[i])
		}
	}
	if handle != "" {
		return nil, ErrBlueprint
	}
	return blueprint.Resolve(ctx, &defs[0])
}

type Change struct {
	Create, Working bool
	Author          string
}

// Save normalizes custom fields, checks the complete proposed record and
// commits the entry and its revision together. It updates e on success.
func Save(ctx context.Context, e *models.Entry, change Change) (*models.EntryRevision, error) {
	col, err := model.Query[models.Collection]().WhereEq("handle", e.Collection).First(ctx)
	if err != nil {
		return nil, err
	}
	schema, err := Schema(ctx, col, e.Blueprint)
	if errors.Is(err, ErrBlueprint) || errors.Is(err, blueprint.ErrDefinition) {
		return nil, models.Reject("blueprint", err.Error())
	}
	if err != nil {
		return nil, err
	}
	next := *e
	next.Blueprint = schema.Handle
	if next.ID == "" && change.Create {
		next.ID = uuid.NewString()
	}
	if next.Site == "" {
		next.Site = "default"
	}
	if next.Slug == "" {
		return nil, models.Reject("slug", "Enter a slug.")
	}
	data := models.CloneData(next.Data.V)
	if data == nil {
		data = map[string]any{}
	}
	next.Data = db.NewJSON(data)
	columns := map[string]any{"slug": next.Slug, "published": next.Published}
	if next.Date != nil {
		columns["date"] = next.Date.Format(time.DateOnly)
	}
	errs, err := blueprint.ValidateWith(ctx, schema, data, columns)
	if err != nil {
		return nil, err
	}
	if errs.HasErrors() {
		return nil, models.Rejection(errs)
	}
	if next.URI == nil {
		next.URI = next.ComputeURI(&col)
	}
	var rev *models.EntryRevision
	err = db.Transaction(ctx, func(tx context.Context) error {
		var saveErr error
		rev, saveErr = models.SaveEntry(tx, &col, &next, change.Create, change.Working, change.Author)
		if saveErr != nil || change.Working {
			return saveErr
		}
		if err := entryindex.Replace(tx, next, schema); err != nil {
			return err
		}
		return search.RefreshTranslations(tx, next.ID)
	})
	if err == nil {
		*e = next
	}
	return rev, err
}

// Entries returns the public query for one site.
func Entries(ctx context.Context, site string) (*model.Builder[models.Entry], error) {
	q, err := models.PublicEntries(ctx)
	if err != nil {
		return nil, err
	}
	return q.WhereEq("site", site), nil
}
