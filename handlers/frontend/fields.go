package frontend

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"html"
	"html/template"
	"maps"
	"strings"
	"time"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/str"

	"github.com/ekrist1/gocms/assets"
	"github.com/ekrist1/gocms/bard"
	"github.com/ekrist1/gocms/blueprint"
	"github.com/ekrist1/gocms/field"
	"github.com/ekrist1/gocms/models"
	"github.com/ekrist1/gocms/sites"
)

// Entry is an entry as templates see it. Its Fields are ready to show, while
// Data holds them as they are stored.
type Entry struct {
	models.Entry
	s      *resolver
	fields map[string]any
}

// Fields returns the entry's values by handle, prepared by field type.
func (e *Entry) Fields() (map[string]any, error) {
	if e.fields == nil {
		data, err := e.s.resolved(e.Entry)
		if err != nil {
			return nil, err
		}
		schema := e.s.schema("collections."+e.Collection, e.Blueprint)
		e.fields = e.s.values(schema, data)
	}
	return e.fields, nil
}

// Term is a taxonomy term as templates see it.
type Term struct {
	models.Term
	s      *resolver
	fields map[string]any
}

// Fields returns the term's values by handle, prepared by field type.
func (t *Term) Fields() map[string]any {
	if t.fields == nil {
		t.fields = t.s.values(t.s.schema("taxonomies."+t.Taxonomy, t.Blueprint), t.Data.V)
	}
	return t.fields
}

// global returns the values of a global set, prepared by field type. They are as
// stored if the set has no blueprint.
func (s *resolver) global(handle string) (map[string]any, error) {
	row, err := model.Query[models.GlobalVariables]().WhereEq("handle", handle).WhereEq("site", s.site).First(s.ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return map[string]any{}, nil
	}
	if err != nil {
		return nil, err
	}
	schema, err := blueprint.ForGlobal(s.ctx, handle)
	if err != nil {
		return nil, err
	}
	var fields []blueprint.ResolvedField
	if schema != nil {
		fields = schema.Fields
	}
	return s.values(fields, row.Data.V), nil
}

// Asset is a file chosen in an assets field. It prints as its URL.
type Asset struct {
	models.AssetMeta
	URL    string
	s      *resolver
	public bool
}

func (a *Asset) String() string { return a.URL }

// resolver prepares stored values for templates during one render.
type resolver struct {
	site     string
	origins  map[string]models.Entry
	metadata map[string]models.AssetMeta
	related  map[string]*Entry

	ctx        context.Context
	c          *Controller
	schemas    map[string][]blueprint.ResolvedField
	assets     map[string]*Asset
	containers map[string]*models.AssetContainer
	// collections are those that entries have been checked against.
	collections map[string]*models.Collection
}

func (c *Controller) resolver(ctx context.Context) *resolver {
	v, _ := ctx.Value(visitorKey{}).(*visitor)
	if v != nil && v.resolver != nil {
		return v.resolver
	}
	s := &resolver{site: sites.Current(ctx, c.DefaultSite), origins: map[string]models.Entry{}, metadata: map[string]models.AssetMeta{}, related: map[string]*Entry{}, ctx: ctx, c: c, schemas: map[string][]blueprint.ResolvedField{}, assets: map[string]*Asset{}, containers: map[string]*models.AssetContainer{}, collections: map[string]*models.Collection{}}
	if v != nil {
		v.resolver = s
	}
	return s
}

func (s *resolver) collection(handle string) (*models.Collection, error) {
	if col, ok := s.collections[handle]; ok {
		return col, nil
	}
	col, err := model.Query[models.Collection]().WhereEq("handle", handle).First(s.ctx)
	if err != nil {
		return nil, err
	}
	s.collections[handle] = &col
	return &col, nil
}

func (s *resolver) entry(e models.Entry) *Entry { return &Entry{Entry: e, s: s} }

func (s *resolver) wrap(rows []models.Entry) []*Entry {
	s.preload(rows)
	entries := make([]*Entry, len(rows))
	for i, e := range rows {
		entries[i] = s.entry(e)
	}
	return entries
}

func (s *resolver) schema(namespace, handle string) []blueprint.ResolvedField {
	key := namespace + "/" + handle
	fields, ok := s.schemas[key]
	if !ok {
		found, err := blueprint.FindAndResolve(s.ctx, namespace, handle)
		if db.IsNotFound(err) && strings.HasPrefix(namespace, "collections.") {
			// A collection without a blueprint of its own has the built-in form.
			found, err = blueprint.Resolve(s.ctx, &models.Blueprint{Data: db.NewJSON(blueprint.DefaultEntryData(""))})
		}
		if err == nil {
			fields = found.Fields
		}
		s.schemas[key] = fields
	}
	return fields
}

func (s *resolver) values(fields []blueprint.ResolvedField, data map[string]any) map[string]any {
	out := map[string]any{}
	maps.Copy(out, data)
	for _, f := range fields {
		if v, ok := data[f.Handle]; ok {
			out[f.Handle] = s.value(f, v)
		}
	}
	return out
}

func (s *resolver) value(f blueprint.ResolvedField, v any) any {
	if v == nil || v == "" {
		return nil
	}
	single := f.Raw["max_items"] == float64(1) || f.Raw["max_items"] == 1
	switch f.Type {
	case "bard":
		return s.bard(v, f.Sets)
	case "markdown":
		return markdown(v)
	case "assets":
		container, _ := f.Raw["container"].(string)
		var found []*Asset
		for _, ref := range texts(v) {
			if !strings.Contains(ref, "::") && container != "" {
				ref = container + "::" + ref
			}
			if a := s.asset(ref); a != nil {
				found = append(found, a)
			}
		}
		return oneOr(found, single)
	case "entries":
		return oneOr(s.entriesByID(texts(v)), single)
	case "terms":
		return oneOr(s.terms(f, texts(v)), single)
	case "link":
		if text, ok := v.(string); ok {
			return s.link(text)
		}
	case "date":
		if text, ok := v.(string); ok {
			for _, layout := range []string{time.DateOnly, "2006-01-02 15:04", time.DateTime, time.RFC3339} {
				if t, err := time.Parse(layout, text); err == nil {
					return t
				}
			}
		}
	case "group":
		if row, ok := v.(map[string]any); ok {
			return s.values(s.nested(f.Raw), row)
		}
	case "grid":
		return s.rows(v, func(map[string]any) []blueprint.ResolvedField { return s.nested(f.Raw) })
	case "replicator":
		return s.rows(v, func(row map[string]any) []blueprint.ResolvedField {
			name, _ := row["type"].(string)
			return s.nested(blueprint.FindSet(f.Sets, name))
		})
	}
	if t, ok := field.From(s.ctx).Get(f.Type); ok {
		if blueprint.IsEmpty(v) {
			return nil
		}
		prepared, err := t.Prepare(s.ctx, t.Field(f.Handle, f.Display, f.Raw), v)
		if err != nil {
			laravel.Report(s.ctx, err)
			return nil
		}
		return prepared
	}
	return v
}

// oneOr returns the only item for a field that holds one, or nil so that
// {{with}} skips it. Other fields give a list.
func oneOr[T any](items []*T, single bool) any {
	if !single {
		return items
	}
	if len(items) == 0 {
		return nil
	}
	return items[0]
}

func (s *resolver) nested(config map[string]any) []blueprint.ResolvedField {
	items, _ := config["fields"].([]any)
	return blueprint.ResolveFields(s.ctx, items)
}

func (s *resolver) rows(v any, fields func(map[string]any) []blueprint.ResolvedField) any {
	list, ok := v.([]any)
	if !ok {
		return v
	}
	rows := make([]map[string]any, 0, len(list))
	for _, item := range list {
		row, ok := item.(map[string]any)
		if !ok || row["enabled"] == false {
			continue
		}
		rows = append(rows, s.values(fields(row), row))
	}
	return rows
}

func texts(v any) []string {
	switch v := v.(type) {
	case string:
		return []string{v}
	case []any:
		var out []string
		for _, item := range v {
			if s, ok := item.(string); ok && s != "" {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

func (s *resolver) asset(ref string) *Asset {
	if a, ok := s.assets[ref]; ok {
		return a
	}
	var a *Asset
	container, path, ok := assets.SplitRef(ref)
	if !ok {
		if ref != "" {
			a = &Asset{URL: ref, s: s}
		}
	} else if c := s.container(container); c != nil {
		if url := s.address(c, path); url != "" {
			a = &Asset{URL: url, s: s, public: assets.IsPublic(s.ctx, c, path)}
			if meta, ok := s.metadata[container+"::"+path]; ok {
				a.AssetMeta = meta
			} else if meta, err := model.Query[models.AssetMeta]().WhereEq("container", container).WhereEq("path", path).First(s.ctx); err == nil {
				a.AssetMeta = meta
			}
		}
	}
	s.assets[ref] = a
	return a
}

func (s *resolver) container(handle string) *models.AssetContainer {
	c, ok := s.containers[handle]
	if !ok {
		if found, err := model.Query[models.AssetContainer]().WhereEq("handle", handle).First(s.ctx); err == nil {
			c = &found
		}
		s.containers[handle] = c
	}
	return c
}

// entriesByID returns the chosen entries that visitors may see, in their order.
func (s *resolver) entriesByID(ids []string) []*Entry {
	s.loadRelated(ids)
	var entries []*Entry
	for _, id := range ids {
		if e := s.related[id]; e != nil {
			entries = append(entries, e)
		}
	}
	return entries
}

func (s *resolver) terms(f blueprint.ResolvedField, slugs []string) []*Term {
	for i, slug := range slugs {
		// Statamic stores "tags::go" in fields that span several taxonomies.
		if _, after, ok := strings.Cut(slug, "::"); ok {
			slugs[i] = after
		}
	}
	if len(slugs) == 0 {
		return nil
	}
	q := model.Query[models.Term]().WhereEq("site", s.site).WhereIn("slug", slugs)
	if taxonomies := append(texts(f.Raw["taxonomies"]), texts(f.Raw["taxonomy"])...); len(taxonomies) > 0 {
		q = q.WhereIn("taxonomy", taxonomies)
	}
	rows, err := q.Get(s.ctx)
	if err != nil {
		return nil
	}
	terms := make([]*Term, len(rows))
	for i, t := range rows {
		terms[i] = &Term{Term: t, s: s}
	}
	return inOrder(slugs, terms, func(t *Term) string { return t.Slug })
}

func inOrder[T any](keys []string, items []*T, key func(*T) string) []*T {
	byKey := map[string]*T{}
	for _, item := range items {
		byKey[key(item)] = item
	}
	var out []*T
	for _, k := range keys {
		if item := byKey[k]; item != nil {
			out = append(out, item)
		}
	}
	return out
}

// link resolves Statamic's "entry::id" and "asset::container::path" to addresses.
func (s *resolver) link(text string) any {
	if id, ok := strings.CutPrefix(text, "entry::"); ok {
		if found := s.entriesByID([]string{id}); len(found) > 0 && found[0].URI != nil {
			return *found[0].URI
		}
		return nil
	}
	if strings.HasPrefix(text, "asset::") {
		return s.ref(text)
	}
	return text
}

// HTML in the source is left out, and so are links that run scripts.
var toHTML = goldmark.New(goldmark.WithExtensions(extension.GFM))

func markdown(v any) template.HTML {
	text, _ := v.(string)
	var out bytes.Buffer
	if err := toHTML.Convert([]byte(text), &out); err != nil {
		return template.HTML(template.HTMLEscapeString(text))
	}
	return template.HTML(out.String())
}

// plainText reads text, HTML or a rich text field.
func plainText(v any) string {
	if h, ok := v.(template.HTML); ok {
		v = string(h)
	}
	text := bard.PlainText(v)
	if _, ok := v.(string); ok {
		text = html.UnescapeString(text)
	}
	return strings.Join(strings.Fields(text), " ")
}

func excerpt(words int, v any) string { return str.Words(plainText(v), words) }

// readingTime is in whole minutes, at 200 words a minute.
func readingTime(v any) int { return (str.WordCount(plainText(v)) + 199) / 200 }

func (s *resolver) resolved(e models.Entry) (map[string]any, error) {
	return e.ResolveOrigins(s.ctx, func(ctx context.Context, id string) (models.Entry, error) {
		if origin, ok := s.origins[id]; ok {
			return origin, nil
		}
		origin, err := model.Find[models.Entry](ctx, id)
		if err == nil {
			s.origins[id] = origin
		}
		return origin, err
	})
}
