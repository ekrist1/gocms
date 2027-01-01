package models

import (
	"context"
	"errors"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// EntrySnapshot omits identity, site and URI. A restored entry keeps its identity
// and gets its URL from the current collection settings.
type EntrySnapshot struct {
	Slug      string         `json:"slug"`
	Blueprint string         `json:"blueprint"`
	Date      *time.Time     `json:"date"`
	Published bool           `json:"published"`
	Order     *int64         `json:"order"`
	Data      map[string]any `json:"data"`
}

type EntryRevision struct {
	model.Model
	ID         int64
	EntryID    string
	Collection string
	Author     string
	Kind       string
	Snapshot   db.JSON[EntrySnapshot]
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

func (EntryRevision) TableName() string { return "cms_entry_revisions" }

// Apply loads content while retaining the current publication state.
func (rev EntryRevision) Apply(e *Entry) {
	s := rev.Snapshot.V
	e.Slug, e.Blueprint, e.Date, e.Order = s.Slug, s.Blueprint, s.Date, s.Order
	e.Data = db.NewJSON(s.Data)
}

func recordRevision(ctx context.Context, e *Entry, author, kind string) (*EntryRevision, error) {
	rev := &EntryRevision{
		EntryID: e.ID, Collection: e.Collection, Author: author, Kind: kind,
		Snapshot: db.NewJSON(EntrySnapshot{
			Slug: e.Slug, Blueprint: e.Blueprint, Date: e.Date,
			Published: e.Published, Order: e.Order, Data: e.Data.V,
		}),
	}
	return rev, model.Create(ctx, rev)
}

// SaveEntry keeps REST and CP writes in the same transaction as history.
// A working copy is only a snapshot and never updates the public entry.
func SaveEntry(ctx context.Context, col *Collection, e *Entry, create, working bool, author string) (*EntryRevision, error) {
	if working && (create || !col.Settings.V.Revisions) {
		return nil, errors.New("working copies require an existing entry with revisions enabled")
	}
	var revision *EntryRevision
	err := db.Transaction(ctx, func(tx context.Context) error {
		if !create && col.Settings.V.Revisions {
			current, err := model.Query[Entry]().WhereEq("id", e.ID).WhereEq("collection", col.Handle).LockForUpdate().First(tx)
			if err != nil {
				return err
			}
			count, err := model.Query[EntryRevision]().WhereEq("entry_id", e.ID).Count(tx)
			if err != nil {
				return err
			}
			if count == 0 {
				if _, err := recordRevision(tx, &current, "", "Original"); err != nil {
					return err
				}
			}
			if working {
				revision, err = recordRevision(tx, e, author, "Working copy")
				return err
			}
		}
		if e.URI != nil {
			if !ValidRoute(*e.URI) {
				return ErrInvalidRoute
			}
			n, err := model.Query[Entry]().WhereEq("site", e.Site).WhereEq("uri", *e.URI).WhereNe("id", e.ID).Count(tx)
			if err != nil {
				return err
			}
			if n > 0 {
				return ErrRouteConflict
			}
		}
		if create {
			if err := model.Create(tx, e); err != nil {
				return err
			}
		} else {
			if err := model.Update(tx, e, db.Values{
				"slug": e.Slug, "published": e.Published, "status": e.Status,
				"uri": e.URI, "date": e.Date, "order": e.Order,
				"blueprint": e.Blueprint, "data": e.Data,
			}); err != nil {
				return err
			}
		}
		if col.Settings.V.Revisions {
			kind := "Draft"
			if e.Published {
				kind = "Published"
			}
			var err error
			revision, err = recordRevision(tx, e, author, kind)
			return err
		}
		return nil
	})
	return revision, err
}

func DeleteEntry(ctx context.Context, e *Entry) error {
	return db.Transaction(ctx, func(tx context.Context) error {
		if _, err := model.Query[EntryRevision]().WhereEq("entry_id", e.ID).Delete(tx); err != nil {
			return err
		}
		return model.Delete(tx, e)
	})
}
