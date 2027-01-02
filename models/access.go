package models

import (
	"slices"
	"strings"

	"go.laravel.com/model"
)

// ParseAccess splits the rules and groups that something is open to, such as
// "members,group:board". One of them is enough to get in.
func ParseAccess(access string) []string {
	var out []string
	for part := range strings.SplitSeq(access, ",") {
		if part = strings.TrimSpace(part); part != "" && !slices.Contains(out, part) {
			out = append(out, part)
		}
	}
	return out
}

// TidyAccess returns access as it is stored, without spaces around the handles.
// Queries rely on that. Text without any handle stays closed to everyone, and
// doesn't turn into "", which opens it.
func TidyAccess(access string) string {
	if handles := ParseAccess(access); len(handles) > 0 || access == "" {
		return strings.Join(handles, ",")
	}
	return ","
}

// WhereAccess keeps entries that name one of the handles themselves. It doesn't
// look at their collections.
func WhereAccess(q *model.Builder[Entry], handles ...string) *model.Builder[Entry] {
	return q.WhereGroup(func(g *model.Builder[Entry]) *model.Builder[Entry] {
		g = g.WhereRaw("1 = 0")
		for _, handle := range handles {
			// Not LIKE, which ignores case on SQLite and reads _ as any letter.
			g = g.OrWhereRaw("REPLACE(',' || access || ',', ?, '') <> ',' || access || ','", ","+handle+",")
		}
		return g
	})
}

// WhereNoAccess keeps entries that name none of the handles themselves.
func WhereNoAccess(q *model.Builder[Entry], handles ...string) *model.Builder[Entry] {
	for _, handle := range handles {
		q = q.WhereRaw("REPLACE(',' || access || ',', ?, '') = ',' || access || ','", ","+handle+",")
	}
	return q
}
