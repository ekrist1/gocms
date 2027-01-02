package search

import (
	"context"
	"maps"
	"slices"

	"go.laravel.com/db"
)

type Status struct {
	Handle    string
	Documents int
	Stale     int
	API       bool
}

func scoped(handle, site string) *db.Query {
	q := db.Table(table)
	if handle != "" {
		q = q.WhereEq("handle", handle)
	}
	if site != "" {
		q = q.WhereIn("entry_id", db.Table("entries").WhereEq("site", site).Select("id"))
	}
	return q
}

func Clear(ctx context.Context, handle, site string) error {
	if handle != "" && handle != panel && From(ctx).indexes[handle].Handle == "" {
		return ErrUnknown
	}
	_, err := scoped(handle, site).WhereNotNull("entry_id").Delete(ctx)
	return err
}

func Statuses(ctx context.Context, site string) ([]Status, error) {
	indexes := From(ctx).indexes
	rows, err := scoped("", site).SelectRaw("handle, signature, count(*) as total").GroupBy("handle", "signature").Get[struct {
		Handle, Signature string
		Total             int
	}](ctx)
	if err != nil {
		return nil, err
	}
	stats := map[string]Status{}
	for _, row := range rows {
		stat := stats[row.Handle]
		if row.Signature == indexes[row.Handle].signature {
			stat.Documents += row.Total
		} else {
			stat.Stale += row.Total
		}
		stats[row.Handle] = stat
	}
	var out []Status
	for _, handle := range append([]string{panel}, slices.Sorted(maps.Keys(indexes))...) {
		stat := stats[handle]
		stat.Handle, stat.API = handle, indexes[handle].API
		out = append(out, stat)
	}
	return out, nil
}
