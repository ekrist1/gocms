package models

import (
	"context"
	"maps"
	"slices"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/model"
)

// GoCMS dispatches these events with Laravel Go's event package. Register
// listeners with laravel.Listen or laravel.ListenQueued. Apart from EntrySaving,
// they are dispatched in the transaction that stores the change, so listeners
// run once it has been committed and never hear of a change that was undone.

// EntrySaving is dispatched before an entry or a working copy is stored. A
// listener can change Entry, or return an error to stop the save. Return Reject
// to show the editor a message.
//
// Its listeners always run inside the transaction, so keep them fast.
type EntrySaving struct {
	// Entry is what will be stored. Changes to it are not validated against the
	// blueprint again.
	Entry *Entry
	// Previous is the stored entry, or nil if the entry is new.
	Previous   *Entry
	Collection Collection
	// Working reports that only a working copy is being saved.
	Working bool
	Author  string
}

// AtDispatch runs every listener right away, so that each of them can stop the save.
func (EntrySaving) AtDispatch() bool { return true }

// EntrySaved follows every saved entry. Saving a working copy does not send it.
type EntrySaved struct {
	Entry Entry
	// Previous is the entry as it was, or nil if the entry is new.
	Previous   *Entry
	Collection Collection
	Author     string
}

// EntryPublished follows EntrySaved when the save made the entry public.
type EntryPublished struct {
	Entry      Entry
	Collection Collection
	Author     string
}

// EntryUnpublished follows EntrySaved when the save made a public entry private.
type EntryUnpublished struct {
	Entry      Entry
	Collection Collection
	Author     string
}

// EntryDeleted is dispatched for each deleted entry, also when its whole
// collection is deleted.
type EntryDeleted struct{ Entry Entry }

// AssetUploaded is dispatched when a file has been uploaded.
type AssetUploaded struct {
	Asset AssetMeta
	// Replaced reports that the file took the place of one with the same path.
	Replaced bool
}

// AssetMoved is dispatched for each file that was moved or renamed, also as part
// of a folder. Content that refers to the file has been updated.
type AssetMoved struct {
	Asset AssetMeta
	// From is the old path in the container. Asset.Path is the new one.
	From string
}

// AssetDeleted is dispatched for each deleted file, also as part of a folder.
type AssetDeleted struct{ Asset AssetMeta }

// Rejection stops a save with messages for the editor, keyed by field handle.
type Rejection map[string][]string

func (r Rejection) Error() string {
	messages := []string{}
	for _, field := range slices.Sorted(maps.Keys(r)) {
		messages = append(messages, field+": "+strings.Join(r[field], " "))
	}
	return "rejected: " + strings.Join(messages, "; ")
}

// Reject returns a Rejection with one message.
func Reject(field, message string) error { return Rejection{field: {message}} }

// saving lets listeners change or stop a save. The address and status follow
// from what they changed, unless the address was set by hand.
func saving(ctx context.Context, col *Collection, e, previous *Entry, working bool, author string) error {
	computed := e.ComputeURI(col)
	automatic := e.URI == computed || e.URI != nil && computed != nil && *e.URI == *computed
	// Listeners get a copy of the data, so a stopped save leaves the caller's as it was.
	data := maps.Clone(e.Data.V)
	if data == nil {
		data = map[string]any{}
	}
	e.Data = db.NewJSON(data)
	if err := event.Dispatch(ctx, EntrySaving{Entry: e, Previous: previous, Collection: *col, Working: working, Author: author}); err != nil {
		return err
	}
	if automatic {
		e.URI = e.ComputeURI(col)
	}
	e.Status = e.ComputeStatus(col, time.Now().UTC())
	return nil
}

func saved(ctx context.Context, col *Collection, e, previous *Entry, author string) error {
	if err := redirectMovedEntry(ctx, col, e, previous); err != nil {
		return err
	}
	if err := event.Dispatch(ctx, EntrySaved{Entry: *e, Previous: previous, Collection: *col, Author: author}); err != nil {
		return err
	}
	was, is := previous != nil && previous.Status == "published", e.Status == "published"
	switch {
	case is && !was:
		return event.Dispatch(ctx, EntryPublished{Entry: *e, Collection: *col, Author: author})
	case was && !is:
		return event.Dispatch(ctx, EntryUnpublished{Entry: *e, Collection: *col, Author: author})
	}
	return nil
}

// Keep automatic redirects attached to the entry across repeated moves.
// A manual rule always wins, and moving back releases the original path.
func redirectMovedEntry(ctx context.Context, col *Collection, e, prev *Entry) error {
	if e.URI == nil || *e.URI == "" || e.ComputeStatus(col, time.Now()) != "published" || e.Protection(col) != "" {
		return nil
	}
	if prev != nil && prev.URI != nil && *prev.URI == *e.URI && prev.Published {
		return nil
	}
	cfg, err := model.Query[SEODefault]().WhereEq("site", e.Site).WhereEq("handle", "site").First(ctx)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !cfg.Data.V.AutoRedirects {
		return nil
	}
	next := *e.URI
	if strings.HasPrefix(next, "//") || strings.ContainsAny(next, "\\\r\n") {
		return nil
	}
	note := "Moved entry " + e.ID
	rules, err := model.Query[Redirect]().WhereEq("site", e.Site).WhereEq("match_type", "exact").WhereNotNull("entry_id").Get(ctx)
	if err != nil {
		return err
	}
	for _, rule := range rules {

		if strings.EqualFold(rule.Source, next) {
			if err := model.Delete(ctx, &rule); err != nil {
				return err
			}
		} else if *rule.EntryID == e.ID {
			if err := model.Update(ctx, &rule, db.Values{"destination": next}); err != nil {
				return err
			}
		}
	}
	if prev == nil || prev.URI == nil || prev.ComputeStatus(col, time.Now()) != "published" || prev.Protection(col) != "" || *prev.URI == "" || strings.EqualFold(*prev.URI, next) {
		return nil
	}
	n, err := model.Query[Redirect]().WhereEq("source", *prev.URI).Count(ctx)
	if err != nil || n > 0 {
		return err
	}
	return model.Create(ctx, &Redirect{EntryID: &e.ID, Source: *prev.URI, Destination: next, Site: &e.Site, Description: &note, MatchType: "exact", Enabled: true, Type: 301})
}
