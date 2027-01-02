package search

import (
	"context"
	"errors"
	"html"
	"html/template"
	"regexp"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/ekrist1/gocms/models"
	"github.com/ekrist1/gocms/sites"
)

var ErrUnknown = errors.New("unknown search index")
var word = regexp.MustCompile(`[\pL\pN]+`)

type Query struct {
	Text, Site    string
	Collections   []string
	Page, PerPage int
	Facets        bool
}

type Hit struct {
	ID         string `json:"id"`
	Collection string `json:"collection"`
	Title      string `json:"title"`
	URL        string `json:"url"`
	Excerpt    string `json:"excerpt"`
	highlight  *regexp.Regexp
}

func (h Hit) Highlight() template.HTML {
	if h.highlight == nil {
		return template.HTML(html.EscapeString(h.Excerpt))
	}
	var b strings.Builder
	start := 0
	for _, span := range h.highlight.FindAllStringIndex(h.Excerpt, -1) {
		b.WriteString(html.EscapeString(h.Excerpt[start:span[0]]))
		b.WriteString("<mark>" + html.EscapeString(h.Excerpt[span[0]:span[1]]) + "</mark>")
		start = span[1]
	}
	b.WriteString(html.EscapeString(h.Excerpt[start:]))
	return template.HTML(b.String())
}

type Results struct {
	Items       []Hit          `json:"data"`
	Total       int            `json:"total"`
	Page        int            `json:"page"`
	PerPage     int            `json:"per_page"`
	Collections map[string]int `json:"collections,omitempty"`
}

func (r Results) Next() int {
	if r.Page*r.PerPage < r.Total {
		return r.Page + 1
	}
	return 0
}

func (r Results) Previous() int { return max(0, r.Page-1) }

// Only Unicode words enter either engine's prefix grammar.
func tokens(text string) []string {
	if len(text) > 512 {
		return nil
	}
	return word.FindAllString(strings.ToLower(text), 12)
}

func matches(ctx context.Context, i Index, words []string) (*db.Query, string) {
	q := db.Table(table).WhereEq(table+".handle", i.Handle).WhereEq("signature", i.signature)
	pg := db.From(ctx).Dialect() == db.Postgres
	and, or, suffix := " AND ", " OR ", "*"
	if pg {
		and, or, suffix = " & ", " | ", ":*"
	}
	var parts []string
	for _, w := range words {
		options := []string{w + suffix}
		for _, s := range i.Synonyms[w] {
			if t := tokens(s); len(t) == 1 {
				options = append(options, t[0]+suffix)
			}
		}
		for _, v := range i.Vocabulary {
			if len(options) >= 8 {
				break
			}
			if closeWord(w, v) {
				options = append(options, v+suffix)
			}
		}
		parts = append(parts, "("+strings.Join(options, or)+")")
	}
	text := strings.Join(parts, and)
	if pg {
		return q.WhereRaw("terms @@ to_tsquery('simple', ?)", text), text
	}
	return q.Join("cms_search_fts", "cms_search_fts.rowid", "=", table+".id").WhereRaw("cms_search_fts MATCH ?", text), text
}

// FilterPanel preserves partial title and URI lookups for unindexed entries.
func FilterPanel(ctx context.Context, q *model.Builder[models.Entry], text string) *model.Builder[models.Entry] {
	words := tokens(text)
	if len(words) == 0 {
		return q.WhereEq("id", "")
	}
	m, _ := matches(ctx, Index{Handle: panel}, words)
	return q.WhereGroup(func(g *model.Builder[models.Entry]) *model.Builder[models.Entry] {
		g = g.WhereIn("id", m.Select("entry_id"))
		for _, col := range []string{"data->title", "slug", "uri"} {
			g = g.OrWhereGroup(func(b *model.Builder[models.Entry]) *model.Builder[models.Entry] { return b.WhereContains(col, text) })
		}
		return g
	})
}

func (r *Registry) Search(ctx context.Context, handle string, in Query) (Results, error) {
	visible, err := models.PublicEntries(ctx)
	if err != nil {
		return Results{}, err
	}
	return r.SearchVisible(ctx, handle, in, visible)
}

// SearchVisible accepts the host's already authorized, published entry scope.
func (r *Registry) SearchVisible(ctx context.Context, handle string, in Query, visible *model.Builder[models.Entry]) (Results, error) {
	i, ok := r.indexes[handle]
	if !ok && r.sources[handle].source == nil {
		return Results{}, ErrUnknown
	}
	if in.PerPage <= 0 {
		in.PerPage = 20
	}
	out := Results{Items: []Hit{}, Page: min(10000, max(in.Page, 1)), PerPage: min(in.PerPage, 100)}
	words := tokens(in.Text)
	if len(words) == 0 {
		return out, nil
	}
	if in.Site == "" {
		in.Site = sites.Current(ctx, r.DefaultSite)
	}
	in.Page, in.PerPage = out.Page, out.PerPage
	if source := r.sources[handle].source; source != nil {
		result, err := source.Search(ctx, in)
		if err == nil && r.Observe != nil {
			r.Observe(Observation{handle, in.Site, result.Total})
		}
		return result, err
	}
	visible = visible.WhereEq("site", in.Site).WhereIn("collection", i.Collections).WhereNotNull("uri")
	if len(in.Collections) > 0 {
		visible = visible.WhereIn("collection", in.Collections)
	}
	var q *db.Query
	var text string
	if i.Driver != nil {
		var err error
		q, err = candidates(ctx, i, in)
		if err != nil {
			return out, err
		}
	} else {
		q, text = matches(ctx, i, words)
	}
	q = q.Join("entries", "entries.id", "=", table+".entry_id").WhereIn("entry_id", visible.Select("id"))
	var err error
	out.Total, err = q.Count(ctx)
	if err != nil {
		return out, err
	}
	if in.Facets {
		rows, err := q.Reorder().SelectRaw("entries.collection, count(*) as total").GroupBy("entries.collection").Get[struct {
			Collection string
			Total      int
		}](ctx)
		if err != nil {
			return out, err
		}
		out.Collections = map[string]int{}
		for _, row := range rows {
			out.Collections[row.Collection] = row.Total
		}
	}
	if i.Driver == nil {
		if db.From(ctx).Dialect() == db.Postgres {
			q = q.OrderByRaw("ts_rank(terms,to_tsquery('simple', ?)) DESC", text)
		} else {
			q = q.OrderByRaw("bm25(cms_search_fts,10,5,1)")
		}
	}
	rows, err := q.Select("entry_id", "entries.collection", "entries.uri", table+".heading", table+".summary", table+".body").
		OrderBy("entry_id").Limit(out.PerPage).Offset((out.Page - 1) * out.PerPage).
		Get[struct{ EntryID, Collection, URI, Heading, Summary, Body string }](ctx)
	if err != nil {
		return out, err
	}
	re := regexp.MustCompile("(?i)(" + strings.Join(words, "|") + ")")
	for _, row := range rows {
		s := strings.TrimSpace(row.Summary + " " + row.Body)
		start := 0
		if pos := re.FindStringIndex(s); pos != nil {
			start = max(0, len([]rune(s[:pos[0]]))-65)
		}
		runes := []rune(s)
		excerpt := string(runes[start:min(len(runes), start+200)])
		if start > 0 {
			excerpt = "…" + excerpt
		}
		if start+200 < len(runes) {
			excerpt += "…"
		}
		out.Items = append(out.Items, Hit{
			ID: row.EntryID, Collection: row.Collection, Title: row.Heading,
			URL: row.URI, Excerpt: excerpt, highlight: re,
		})
	}
	if r.Observe != nil {
		r.Observe(Observation{handle, in.Site, out.Total})
	}
	return out, nil
}
