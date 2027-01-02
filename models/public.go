package models

import (
	"context"
	"slices"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// Public is the access of an entry that everyone may see, also when its
// collection is protected. An entry without access follows its collection.
const Public = "public"

// Protection returns the access rules and groups that decide who may see the
// entry, separated by commas, or "" if everyone may.
func (e Entry) Protection(col *Collection) string {
	access := e.Access
	if access == "" && col != nil {
		access = col.Settings.V.Access
	}
	if access == Public {
		return ""
	}
	return access
}

// PublishedEntries queries the entries that are published and, where their
// collection hides future or past dates, not scheduled or expired. It applies
// the same rules as [Entry.ComputeStatus]. Protected entries are among them, so
// use [PublicEntries] for what visitors see.
func PublishedEntries(ctx context.Context) (*model.Builder[Entry], error) {
	q, _, err := publishedEntries(ctx)
	return q, err
}

// PublicEntries queries the published entries that aren't protected, or that
// are open to one of the rules and groups in allowed.
func PublicEntries(ctx context.Context, allowed ...string) (*model.Builder[Entry], error) {
	q, collections, err := publishedEntries(ctx)
	if err != nil {
		return nil, err
	}
	var closed []string
	for _, col := range collections {
		if access := col.Settings.V.Access; access != "" && access != Public && !slices.ContainsFunc(ParseAccess(access), func(h string) bool { return slices.Contains(allowed, h) }) {
			closed = append(closed, col.Handle)
		}
	}
	return q.WhereGroup(func(g *model.Builder[Entry]) *model.Builder[Entry] {
		g = g.WhereEq("access", Public)
		if len(allowed) > 0 {
			g = g.OrWhereGroup(func(g *model.Builder[Entry]) *model.Builder[Entry] { return WhereAccess(g, allowed...) })
		}
		return g.OrWhereGroup(func(g *model.Builder[Entry]) *model.Builder[Entry] {
			g = g.WhereEq("access", "")
			if len(closed) > 0 {
				g = g.WhereNotIn("collection", closed)
			}
			return g
		})
	}), nil
}

func publishedEntries(ctx context.Context) (*model.Builder[Entry], []Collection, error) {
	collections, err := model.Query[Collection]().Get(ctx)
	if err != nil {
		return nil, nil, err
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
	return q, collections, nil
}

// ShareAccess gives the translations of an entry the same access, and theirs in
// turn, because they show its content where they have none of their own.
func ShareAccess(ctx context.Context, e *Entry) error {
	seen := []string{e.ID}
	for from := seen; len(from) > 0; {
		ids, err := model.Query[Entry]().WhereIn("origin_id", from).WhereNotIn("id", seen).Pluck[string](ctx, "id")
		if err != nil {
			return err
		}
		if len(ids) > 0 {
			if _, err := model.Query[Entry]().WhereIn("id", ids).Update(ctx, db.Values{"access": e.Access}); err != nil {
				return err
			}
		}
		seen, from = append(seen, ids...), ids
	}
	return nil
}
