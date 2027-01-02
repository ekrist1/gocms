package assets

import (
	"context"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/ekrist1/gocms/blueprint"
	"github.com/ekrist1/gocms/internal/entryindex"
	"github.com/ekrist1/gocms/models"
)

// SplitRef splits "container::path". It also accepts Statamic's rich text form,
// "asset::container::path".
func SplitRef(ref string) (container, assetPath string, ok bool) {
	container, assetPath, ok = strings.Cut(ref, "::")
	if ok && container == "asset" {
		if c, p, nested := strings.Cut(assetPath, "::"); nested {
			return c, p, true
		}
	}
	return container, assetPath, ok
}

// Usage names a piece of content that refers to an asset.
type Usage struct {
	Kind       string `json:"kind"`
	ID         string `json:"id"`
	Collection string `json:"collection,omitempty"`
	Title      string `json:"title"`
}

// rewriter finds asset references in content. Assets fields that name a container
// store bare paths, so it needs to know the handles of those fields.
type rewriter struct {
	container string
	fields    map[string]bool
	replace   func(assetPath string) (string, bool)
	hit       bool
}

func (w *rewriter) walk(v any, bare bool) any {
	switch v := v.(type) {
	case string:
		if container, p, ok := SplitRef(v); ok && container == w.container {
			if to, ok := w.replace(p); ok {
				w.hit = true
				return strings.TrimSuffix(v, p) + to
			}
		} else if bare && !ok {
			if to, ok := w.replace(v); ok {
				w.hit = true
				return to
			}
		}
	case []any:
		out := make([]any, len(v))
		for i := range v {
			out[i] = w.walk(v[i], bare)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(v))
		for k := range v {
			out[k] = w.walk(v[k], w.fields[k])
		}
		return out
	}
	return v
}

// containerFields collects assets fields limited to container, at any depth.
func containerFields(v any, container string, found map[string]bool) {
	switch v := v.(type) {
	case []any:
		for _, item := range v {
			containerFields(item, container, found)
		}
	case map[string]any:
		if handle, ok := v["handle"].(string); ok {
			config, _ := v["field"].(map[string]any)
			if config == nil {
				config = v
			}
			if config["type"] == "assets" && config["container"] == container {
				found[handle] = true
			}
		}
		for _, item := range v {
			containerFields(item, container, found)
		}
	}
}

type referenceFields struct {
	bare   map[string]bool
	schema *blueprint.ResolvedSchema
}

type document struct {
	table  string
	id     any
	data   map[string]any
	fields referenceFields
	usage  Usage
	entry  *models.Entry
}

// scan resolves each distinct blueprint once and bounds memory for all owners.
func scan(ctx context.Context, container string, unindexed bool, visit func(document) error) error {
	cache := map[string]referenceFields{}
	process := func(d document, namespace, handle string) error {
		key := namespace + "/" + handle
		fields, ok := cache[key]
		if !ok {
			schema, err := blueprint.FindAndResolve(ctx, namespace, handle)
			if err != nil && !db.IsNotFound(err) {
				return err
			}
			if schema == nil {
				schema = &blueprint.ResolvedSchema{}
			}
			fields = referenceFields{bare: map[string]bool{}, schema: schema}
			for _, f := range schema.Fields {
				containerFields(map[string]any{"handle": f.Handle, "field": f.Raw}, container, fields.bare)
			}
			cache[key] = fields
		}
		d.fields = fields
		return visit(d)
	}
	q := model.Query[models.Entry]()
	if unindexed {
		q = q.WhereNotIn("id", db.Table("cms_entry_index").Select("entry_id").WhereEq("asset", ""))
	}
	for entries, err := range q.ChunkByID(ctx, 200) {
		if err != nil {
			return err
		}
		for _, e := range entries {
			if err := process(document{table: "entries", id: e.ID, data: e.Data.V, entry: &e, usage: Usage{"entry", e.ID, e.Collection, e.Title()}}, "collections."+e.Collection, e.Blueprint); err != nil {
				return err
			}
		}
	}
	for terms, err := range model.Query[models.Term]().ChunkByID(ctx, 200) {
		if err != nil {
			return err
		}
		for _, t := range terms {
			if err := process(document{table: "taxonomy_terms", id: t.ID, data: t.Data.V, usage: Usage{"term", t.ID, t.Taxonomy, t.Title()}}, "taxonomies."+t.Taxonomy, t.Blueprint); err != nil {
				return err
			}
		}
	}
	for globals, err := range model.Query[models.GlobalVariables]().ChunkByID(ctx, 200) {
		if err != nil {
			return err
		}
		for _, g := range globals {
			if err := process(document{table: "global_set_variables", id: g.ID, data: g.Data.V, usage: Usage{"global", g.Handle, "", g.Handle}}, "globals", g.Handle); err != nil {
				return err
			}
		}
	}
	return nil
}

// updateReferences rewrites moved paths in content, revisions and SEO defaults. It
// writes to the tables directly, so that moving a file doesn't count as an edit.
func updateReferences(ctx context.Context, container string, renamed map[string]string) error {
	replace := func(p string) (string, bool) { to, ok := renamed[p]; return to, ok }
	entryFields := map[string]map[string]bool{}
	save := func(d document) error {
		if d.entry != nil {
			entryFields[d.entry.ID] = d.fields.bare
		}
		w := rewriter{container: container, fields: d.fields.bare, replace: replace}
		next, _ := w.walk(d.data, false).(map[string]any)
		if !w.hit {
			return nil
		}
		q := db.Table(d.table).WhereEq("id", d.id)
		changes := db.Values{"data": db.NewJSON(next)}
		if d.entry != nil {
			q = q.WhereEq("version", d.entry.Version)
			changes["version"] = d.entry.Version + 1
		}
		n, err := q.Update(ctx, changes)
		if err != nil {
			return err
		}
		if n != 1 {
			return models.ErrConflict
		}
		if d.entry != nil {
			d.entry.Data = db.NewJSON(next)
			return entryindex.Replace(ctx, *d.entry, d.fields.schema)
		}
		return nil
	}
	if err := scan(ctx, container, false, save); err != nil {
		return err
	}
	for revisions, err := range model.Query[models.EntryRevision]().ChunkByID(ctx, 200) {
		if err != nil {
			return err
		}
		for _, rev := range revisions {
			w := rewriter{container: container, fields: entryFields[rev.EntryID], replace: replace}
			next, _ := w.walk(rev.Snapshot.V.Data, false).(map[string]any)
			if !w.hit {
				continue
			}
			rev.Snapshot.V.Data = next
			if _, err := db.Table("cms_entry_revisions").WhereEq("id", rev.ID).Update(ctx, db.Values{"snapshot": rev.Snapshot}); err != nil {
				return err
			}
		}
	}
	defaults, err := model.Query[models.SEODefault]().Get(ctx)
	if err != nil {
		return err
	}
	for _, d := range defaults {
		w := rewriter{container: container, replace: replace}
		for _, ref := range []*string{&d.Data.V.OGImage, &d.Data.V.TwitterImage, &d.Data.V.IdentityLogo} {
			*ref, _ = w.walk(*ref, false).(string)
		}
		if w.hit {

			if err := model.Update(ctx, &d, db.Values{"data": d.Data}); err != nil {
				return err
			}
		}
	}
	return nil
}

// Usages lists the entries, terms and globals that refer to an asset.
func Usages(ctx context.Context, container, assetPath string) ([]Usage, error) {
	found := []Usage{}
	key := container + "::" + assetPath
	if len(key) <= 1024 {
		entries, err := model.Query[models.Entry]().WhereIn("id", db.Table("cms_entry_index").Select("entry_id").WhereEq("asset", key)).Get(ctx)
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			found = append(found, Usage{"entry", e.ID, e.Collection, e.Title()})
		}
	}
	err := scan(ctx, container, len(key) <= 1024, func(d document) error {
		w := rewriter{container: container, fields: d.fields.bare, replace: func(p string) (string, bool) { return p, p == assetPath }}
		w.walk(d.data, false)
		if !w.hit {
			_, _, refs := blueprint.Describe(ctx, d.fields.schema, d.data)
			for _, ref := range refs {
				if c, p, ok := SplitRef(ref); ok && c == container && p == assetPath {
					w.hit = true
					break
				}
			}
		}
		if w.hit {
			found = append(found, d.usage)
		}
		return nil
	})
	return found, err
}
