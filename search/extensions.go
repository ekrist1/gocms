package search

import (
	"context"
	"fmt"
	"strings"

	"go.laravel.com/db"
)

// Driver supplies ranked entry IDs from a host-managed engine. Only local
// documents passing the live visibility scope can become results.
type Driver interface {
	Candidates(context.Context, string, Query) ([]string, error)
}

// Source owns a separate named index for non-CMS records. The implementation
// must apply its own authorization and site filters before counting and paging.
type Source interface {
	Search(context.Context, Query) (Results, error)
}

type sourceIndex struct {
	source Source
	api    bool
}

func (r *Registry) RegisterSource(handle string, source Source, api bool) error {
	if !handlePattern.MatchString(handle) || source == nil || r.sources[handle].source != nil || r.indexes[handle].Handle != "" {
		return fmt.Errorf("invalid or duplicate search source %q", handle)
	}
	if r.sources == nil {
		r.sources = map[string]sourceIndex{}
	}
	r.sources[handle] = sourceIndex{source, api}
	return nil
}

// Observation omits visitor identifiers and raw queries. A zero Total
// indicates that the search returned no matches.
type Observation struct {
	Index, Site string
	Total       int
}

// A bounded candidate list keeps the SQL parameter count portable. The driver
// receives a query without pagination so private hits never consume page slots.
func candidates(ctx context.Context, i Index, in Query) (*db.Query, error) {
	in.Page, in.PerPage = 0, 0
	ids, err := i.Driver.Candidates(ctx, i.Handle, in)
	if err != nil {
		return nil, err
	}
	if len(ids) > 300 {
		return nil, fmt.Errorf("search driver for %s exceeded 300 candidates", i.Handle)
	}
	q := db.Table(table).WhereEq("handle", i.Handle).WhereEq("signature", i.signature)
	if len(ids) == 0 {
		return q.WhereRaw("1=0"), nil
	}
	var rank strings.Builder
	rank.WriteString("CASE entry_id")
	args := make([]any, len(ids))
	for n, id := range ids {
		fmt.Fprintf(&rank, " WHEN ? THEN %d", n)
		args[n] = id
	}
	rank.WriteString(" END")
	return q.WhereIn("entry_id", ids).OrderByRaw(rank.String(), args...), nil
}

// closeWord recognizes a single insertion, deletion, substitution or swap.
// Use an application-supplied public vocabulary to avoid suggesting hidden text.
func closeWord(a, b string) bool {
	x, y := []rune(a), []rune(b)
	if len(x) > len(y) {
		x, y = y, x
	}
	if len(x) < 4 || len(y)-len(x) > 1 {
		return false
	}
	for n := range x {
		if x[n] == y[n] {
			continue
		}
		if len(x) < len(y) {
			return string(x[n:]) == string(y[n+1:])
		}
		return string(x[n+1:]) == string(y[n+1:]) ||
			n+1 < len(x) && x[n+1] == y[n] && x[n] == y[n+1] && string(x[n+2:]) == string(y[n+2:])
	}
	return len(x) != len(y)
}
