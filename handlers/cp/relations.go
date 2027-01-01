package cp

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/models"
)

// searchLimit is how many items a search for entries or terms answers with. The
// control panel's relation field says so when it gets this many.
const searchLimit = 30

// related is what the control panel shows of an entry or term that can be chosen.
type related struct {
	ID         string `json:"id"` // what is stored: an entry's ID or a term's slug
	Title      string `json:"title"`
	Collection string `json:"collection"` // or taxonomy
	URL        string `json:"url"`
	Status     string `json:"status"`
}

func relatedEntries(rows []models.Entry) []related {
	out := make([]related, 0, len(rows))
	for _, e := range rows {
		item := related{ID: e.ID, Title: e.Title(), Collection: e.Collection, Status: e.Status}
		if e.URI != nil {
			item.URL = *e.URI
		}
		out = append(out, item)
	}
	return out
}

func relatedTerms(rows []models.Term) []related {
	out := make([]related, 0, len(rows))
	for _, t := range rows {
		item := related{ID: t.Slug, Title: t.Title(), Collection: t.Taxonomy}
		if t.URI != nil {
			item.URL = *t.URI
		}
		out = append(out, item)
	}
	return out
}

// searched reads what to search for: text, a site, and collections or taxonomies.
func (c *Controller) searched(r *web.Request) (text, site string, in []string) {
	query := r.URL.Query()
	site = query.Get("site")
	if site == "" {
		site = c.DefaultSite
	}
	return strings.TrimSpace(query.Get("q")), site, query["in"]
}

// EntrySearch finds entries to link to, by title or address, or the ones with the given IDs.
func (c *Controller) EntrySearch(r *web.Request) *web.Response {
	text, site, in := c.searched(r)
	if ids := r.URL.Query()["id"]; len(ids) > 0 {
		items, err := findRelated(r, "entries", site, in, ids)
		if err != nil {
			return web.Fail(err)
		}
		return web.JSON(items)
	}
	q := model.Query[models.Entry]().WhereEq("site", site)
	if len(in) > 0 {
		q = q.WhereIn("collection", in)
	}
	if text != "" {
		q = q.WhereGroup(func(g *model.Builder[models.Entry]) *model.Builder[models.Entry] {
			return g.WhereContains("data->title", text).OrWhereGroup(func(g *model.Builder[models.Entry]) *model.Builder[models.Entry] {
				return g.WhereContains("uri", text)
			})
		})
	}
	rows, err := q.OrderByDesc("updated_at").Limit(searchLimit).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(relatedEntries(rows))
}

// TermSearch finds terms to choose, by title or slug, or the ones with the given slugs.
func (c *Controller) TermSearch(r *web.Request) *web.Response {
	text, site, in := c.searched(r)
	if ids := r.URL.Query()["id"]; len(ids) > 0 {
		items, err := findRelated(r, "terms", site, in, ids)
		if err != nil {
			return web.Fail(err)
		}
		return web.JSON(items)
	}
	q := model.Query[models.Term]().WhereEq("site", site)
	if len(in) > 0 {
		q = q.WhereIn("taxonomy", in)
	}
	if text != "" {
		q = q.WhereGroup(func(g *model.Builder[models.Term]) *model.Builder[models.Term] {
			return g.WhereContains("data->title", text).OrWhereGroup(func(g *model.Builder[models.Term]) *model.Builder[models.Term] {
				return g.WhereContains("slug", text)
			})
		})
	}
	rows, err := q.OrderBy("slug").Limit(searchLimit).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(relatedTerms(rows))
}

func texts(value any) []string {
	switch v := value.(type) {
	case string:
		if v != "" {
			return []string{v}
		}
	case []any:
		var out []string
		for _, item := range v {
			out = append(out, texts(item)...)
		}
		return out
	}
	return nil
}

// findRelated describes the chosen entries or terms. Those that don't exist are
// left out.
func findRelated(ctx context.Context, kind, site string, from, chosen []string) ([]related, error) {
	items := []related{}
	if len(chosen) > 0 && kind == "entries" {
		rows, err := model.Query[models.Entry]().WhereIn("id", chosen).Get(ctx)
		if err != nil {
			return nil, err
		}
		items = relatedEntries(rows)
	} else if len(chosen) > 0 {
		// Statamic stores "tags::go" in fields that span several taxonomies.
		slugs := make([]string, len(chosen))
		for i, id := range chosen {
			slugs[i] = id[strings.LastIndex(id, ":")+1:]
		}
		q := model.Query[models.Term]().WhereEq("site", site).WhereIn("slug", slugs)
		if len(from) > 0 {
			q = q.WhereIn("taxonomy", from)
		}
		rows, err := q.Get(ctx)
		if err != nil {
			return nil, err
		}
		terms := relatedTerms(rows)
		for i, id := range chosen {
			n := slices.IndexFunc(terms, func(t related) bool {
				return t.ID == slugs[i] && (id == t.ID || id == t.Collection+"::"+t.ID)
			})
			if n >= 0 {
				item := terms[n]
				item.ID = id
				items = append(items, item)
			}
		}
	}
	return items, nil
}

// loadRelated adds what the form shows of the chosen entries or terms. The rest
// are searched for, so a form never holds all of a site's content.
func (ff *EntryFormField) loadRelated(r *web.Request, site string, value any) error {
	ff.Multiple = ff.Raw["max_items"] != float64(1)
	if single, _ := value.(string); single != "" && ff.Raw["max_items"] == nil {
		ff.Multiple = false
	}
	if n, ok := ff.Raw["max_items"].(float64); ok {
		ff.MaxItems = int(n)
	}
	from := texts(ff.Raw["collections"])
	if ff.Type == "terms" {
		from = append(texts(ff.Raw["taxonomies"]), texts(ff.Raw["taxonomy"])...)
	}
	ff.From = strings.Join(from, ",")

	items, err := findRelated(r, ff.Type, site, from, texts(value))
	if err != nil {
		return err
	}
	b, err := json.Marshal(items)
	ff.Related = string(b)
	return err
}
