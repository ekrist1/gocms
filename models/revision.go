package models

import (
	"context"
	"errors"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/event"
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

// ErrOrigin is returned for a translation whose original isn't in its collection.
var ErrConflict = errors.New("this entry changed since you opened it. Reload it before saving")
var ErrOrigin = errors.New("the original must be an entry in the same collection")

// SaveEntry keeps REST and CP writes in the same transaction as history.
// A working copy is only a snapshot and never updates the public entry. Access
// isn't part of the history, so restoring a version never opens an entry.
// It dispatches EntrySaving first, and a listener's error stops the save. If
// anything fails, e is left as it was.
func SaveEntry(ctx context.Context, col *Collection, e *Entry, create, working bool, author string) (*EntryRevision, error) {
	var revision *EntryRevision
	given := *e
	err := db.Transaction(ctx, func(tx context.Context) error {
		currentCol, err := lockedCollection(tx, col.Handle)
		if err != nil {
			return err
		}
		col = &currentCol
		if working && (create || !col.Settings.V.Revisions) {
			return errors.New("working copies require an existing entry with revisions enabled")
		}
		ordered := col.Settings.V.Structure != nil
		var previous *Entry
		if !create {
			current, err := model.Query[Entry]().WhereEq("id", e.ID).WhereEq("collection", col.Handle).LockForUpdate().First(tx)
			if err != nil {
				return err
			}
			if e.Version != current.Version {
				return ErrConflict
			}
			previous = &current
		}
		if ordered {
			e.Order = nil
			if previous != nil {
				e.Order = previous.Order
			}
		}
		if e.OriginID != nil && *e.OriginID != "" {
			// A translation is as protected as its original.
			origin, err := model.Query[Entry]().WhereEq("id", *e.OriginID).First(tx)
			if err != nil && !db.IsNotFound(err) {
				return err
			}
			// Protection can come from the collection, so they have to share it. An
			// original that was deleted later doesn't stop its translations.
			if err == nil && origin.Collection != col.Handle || err != nil && create {
				return ErrOrigin
			}
			if err == nil {
				if _, err := e.ResolvedData(tx); err != nil {
					return err
				}
				e.Access = origin.Access
			}
		}
		if err := saving(tx, col, e, previous, working, author); err != nil {
			return err
		}
		if !create && col.Settings.V.Revisions {
			count, err := model.Query[EntryRevision]().WhereEq("entry_id", e.ID).Count(tx)
			if err != nil {
				return err
			}
			if count == 0 {
				if _, err := recordRevision(tx, previous, "", "Original"); err != nil {
					return err
				}
			}
			if working {
				revision, err = recordRevision(tx, e, author, "Working copy")
				return err
			}
		}
		if e.URI != nil && !(ordered && treeRoutes(col, e.Site)) {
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
			e.Version = 1
			if err := model.Create(tx, e); err != nil {
				return err
			}
			// It can replace a deleted original with the same ID.
			if err := ShareAccess(tx, e); err != nil {
				return err
			}
		} else {
			// Update writes what differs from the model it gets, so give it the stored entry.
			e.Version = previous.Version + 1
			stored := *previous
			if err := model.Update(tx, &stored, db.Values{
				"version": e.Version, "slug": e.Slug, "published": e.Published, "status": e.Status,
				"uri": e.URI, "date": e.Date, "order": e.Order,
				"blueprint": e.Blueprint, "data": e.Data, "access": e.Access,
			}); err != nil {
				return err
			}
			if previous.Access != e.Access {
				if err := ShareAccess(tx, e); err != nil {
					return err
				}
			}
			e.UpdatedAt = stored.UpdatedAt
		}
		if ordered && (create || treeRoutes(col, e.Site)) {
			if err := syncOrder(tx, col, e.Site, false); err != nil {
				return err
			}
			stored, err := model.Find[Entry](tx, e.ID)
			if err != nil {
				return err
			}
			e.Order, e.URI, e.Version = stored.Order, stored.URI, stored.Version
		}
		if col.Settings.V.Revisions {
			kind := "Draft"
			if e.Published {
				kind = "Published"
			}
			var err error
			if revision, err = recordRevision(tx, e, author, kind); err != nil {
				return err
			}
		}
		if _, err := db.Table("cms_entry_index").WhereEq("entry_id", e.ID).Delete(tx); err != nil {
			return err
		}
		return saved(tx, col, e, previous, author)
	})
	if err != nil {
		*e = given
		return nil, err
	}
	return revision, nil
}

func DeleteEntry(ctx context.Context, e *Entry) error {
	return db.Transaction(ctx, func(tx context.Context) error {
		col, err := lockedCollection(tx, e.Collection)
		if err != nil {
			return err
		}
		if _, err := model.Query[EntryRevision]().WhereEq("entry_id", e.ID).Delete(tx); err != nil {
			return err
		}
		if _, err := db.Table("cms_entry_index").WhereEq("entry_id", e.ID).Delete(tx); err != nil {
			return err
		}
		if err := model.Delete(tx, e); err != nil {
			return err
		}
		if col.Settings.V.Structure != nil {
			if err := syncOrder(tx, &col, e.Site, false); err != nil {
				return err
			}
		}
		return event.Dispatch(tx, EntryDeleted{Entry: *e})
	})
}

// DeleteCollection deletes a collection with its entries, history and tree.
func DeleteCollection(ctx context.Context, col *Collection) error {
	return db.Transaction(ctx, func(tx context.Context) error {
		var entries []Entry
		if event.HasListeners[EntryDeleted](tx) {
			var err error
			if entries, err = model.Query[Entry]().WhereEq("collection", col.Handle).Get(tx); err != nil {
				return err
			}
		}
		if _, err := model.Query[EntryRevision]().WhereEq("collection", col.Handle).Delete(tx); err != nil {
			return err
		}
		if _, err := db.Table("cms_entry_index").WhereIn("entry_id", db.Table("entries").Select("id").WhereEq("collection", col.Handle)).Delete(tx); err != nil {
			return err
		}
		if _, err := model.Query[Entry]().WhereEq("collection", col.Handle).Delete(tx); err != nil {
			return err
		}
		if _, err := model.Query[Tree]().WhereEq("handle", col.Handle).WhereEq("type", "collection").Delete(tx); err != nil {
			return err
		}
		if err := model.Delete(tx, col); err != nil {
			return err
		}
		for _, entry := range entries {
			if err := event.Dispatch(tx, EntryDeleted{Entry: entry}); err != nil {
				return err
			}
		}
		return nil
	})
}
