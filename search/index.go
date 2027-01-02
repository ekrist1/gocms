// Package search provides application-scoped, opt-in indexes for site search.
// Control panel documents are always separate from visitor-facing indexes.
package search

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/ekrist1/gocms/bard"
	"github.com/ekrist1/gocms/models"
)

const table = "cms_search_documents"
const panel = "_panel"
const ExclusionKey = "_exclude_from_search"

type Index struct {
	Handle      string
	Collections []string
	// Title, Summary and Body select fields in descending order of importance.
	Title         string
	Summary, Body []string
	// Transform opts individual fields into custom extraction. Bump Version
	// when changing a transformer to retire old documents immediately.
	Transform  map[string]func(any) string `json:"-"`
	Version    string
	API        bool
	Synonyms   map[string][]string
	Vocabulary []string
	Driver     Driver `json:"-"`
	signature  string
}

type Registry struct {
	DefaultSite string
	indexes     map[string]Index
	sources     map[string]sourceIndex
	Observe     func(Observation)
}

func For(app *laravel.Registrar) *Registry { return laravel.Builder[Registry](app) }
func From(ctx context.Context) *Registry   { return laravel.ServicesOf[*Registry](ctx) }

var handlePattern = regexp.MustCompile("^[a-z][a-z0-9_-]{0,63}$")

func (r *Registry) Register(i Index) error {
	if !handlePattern.MatchString(i.Handle) || len(i.Collections) == 0 || i.Title == "" {
		return fmt.Errorf("search index %q requires a valid handle, collections and title field", i.Handle)
	}
	if r.indexes == nil {
		r.indexes = map[string]Index{}
	}
	if _, ok := r.indexes[i.Handle]; ok || r.sources[i.Handle].source != nil {
		return fmt.Errorf("duplicate search index %q", i.Handle)
	}
	if len(i.Vocabulary) > 1000 {
		return fmt.Errorf("use at most 1000 spelling variants")
	}
	for _, v := range i.Vocabulary {
		if t := tokens(v); len(t) != 1 || t[0] != v {
			return fmt.Errorf("expected a single lowercase word, got %q", v)
		}
	}
	i.Collections = slices.Clone(i.Collections)
	i.Summary = slices.Clone(i.Summary)
	i.Body = slices.Clone(i.Body)
	i.Synonyms = maps.Clone(i.Synonyms)
	for key, values := range i.Synonyms {
		i.Synonyms[key] = slices.Clone(values)
	}
	i.Transform = maps.Clone(i.Transform)
	i.Vocabulary = slices.Clone(i.Vocabulary)
	keys := []string{}
	for k := range i.Transform {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	data, err := json.Marshal([]any{i.Collections, i.Title, i.Summary, i.Body, i.Version, keys})
	if err != nil {
		return err
	}
	i.signature = fmt.Sprintf("%x", sha256.Sum256(data))
	r.indexes[i.Handle] = i
	return nil
}

// Collections limits a scoped rebuild to entries consumed by that index.
func (r *Registry) Collections(handle string) []string {
	return slices.Clone(r.indexes[handle].Collections)
}

func (r *Registry) PublicAPI(handle string) bool {
	return r.indexes[handle].API || r.sources[handle].api
}

// PlainText skips Bard set attributes, links, and arbitrary nested objects.
func PlainText(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	nodes, _, _ := bard.Parse(v)
	var parts []string
	var visit func([]bard.Node)
	visit = func(nodes []bard.Node) {
		for _, n := range nodes {
			if n.Type == "set" {
				continue
			}
			if n.Type == "text" {
				parts = append(parts, n.Text)
			}
			visit(n.Content)
		}
	}
	visit(nodes)
	return strings.Join(parts, " ")
}

func (i Index) extract(data map[string]any, fields ...string) string {
	var parts []string
	for _, k := range fields {
		fn := i.Transform[k]
		if fn == nil {
			fn = PlainText
		}
		if v, ok := data[k]; ok {
			parts = append(parts, fn(v))
		}
	}
	return strings.Join(strings.Fields(strings.Join(parts, " ")), " ")
}

// Replace writes immutable documents inside the caller's publishing transaction.
func Replace(ctx context.Context, e models.Entry, editorText string) error {
	if _, err := db.Table(table).WhereEq("entry_id", e.ID).Delete(ctx); err != nil {
		return err
	}
	return Insert(ctx, e, editorText, "")
}

// Insert writes documents after the caller has cleared the target index.
func Insert(ctx context.Context, e models.Entry, editorText, handle string) error {
	row := func(handle, sig, title, summary, body string) db.Values {
		return db.Values{"entry_id": e.ID, "handle": handle, "signature": sig, "heading": title, "summary": summary, "body": body}
	}
	data, err := e.ResolvedData(ctx)
	if err != nil {
		return err
	}
	var rows []db.Values
	if handle == "" || handle == panel {
		rows = append(rows, row(panel, "", e.Title(), editorText, e.Slug+" "+PlainText(data["content"])))
	}
	if excluded, _ := data[ExclusionKey].(bool); e.Published && !excluded {
		for _, i := range From(ctx).indexes {
			if (handle == "" || handle == i.Handle) && slices.Contains(i.Collections, e.Collection) {
				rows = append(rows, row(i.Handle, i.signature, i.extract(data, i.Title), i.extract(data, i.Summary...), i.extract(data, i.Body...)))
			}
		}
	}
	if len(rows) == 0 {
		return nil
	}
	return db.Table(table).Insert(ctx, rows...)
}

// RefreshTranslations rebuilds inherited content, including chained translations.
func RefreshTranslations(ctx context.Context, id string) error {
	seen := []string{id}
	for from := seen; len(from) > 0; {
		entries, err := model.Query[models.Entry]().WhereIn("origin_id", from).WhereNotIn("id", seen).Get(ctx)
		if err != nil {
			return err
		}
		from = nil
		for _, e := range entries {
			old, err := db.Table(table).WhereEq("entry_id", e.ID).WhereEq("handle", panel).Value[string](ctx, "summary")
			if err != nil && !db.IsNotFound(err) {
				return err
			}
			if err := Replace(ctx, e, old); err != nil {
				return err
			}
			from = append(from, e.ID)
		}
		seen = append(seen, from...)
	}
	return nil
}
