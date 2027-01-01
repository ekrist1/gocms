package assets

import (
	"context"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/ekrist1/gocms/blueprint"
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

// scan passes every stored document to visit, with the asset fields of its blueprint.
func scan(ctx context.Context, container string, visit func(table string, id any, data map[string]any, fields map[string]bool, usage Usage) error) error {
	cache := map[string]map[string]bool{}
	fieldsOf := func(namespace, handle string) map[string]bool {
		key := namespace + "/" + handle
		if fields, ok := cache[key]; ok {
			return fields
		}
		fields := map[string]bool{}
		if schema, err := blueprint.FindAndResolve(ctx, namespace, handle); err == nil {
			for _, f := range schema.Fields {
				containerFields(map[string]any{"handle": f.Handle, "field": f.Raw}, container, fields)
			}
		}
		cache[key] = fields
		return fields
	}
	for entries, err := range model.Query[models.Entry]().ChunkByID(ctx, 200) {
		if err != nil {
			return err
		}
		for _, e := range entries {
			if err := visit("entries", e.ID, e.Data.V, fieldsOf("collections."+e.Collection, e.Blueprint), Usage{"entry", e.ID, e.Collection, e.Title()}); err != nil {
				return err
			}
		}
	}
	terms, err := model.Query[models.Term]().Get(ctx)
	if err != nil {
		return err
	}
	for _, t := range terms {
		if err := visit("taxonomy_terms", t.ID, t.Data.V, fieldsOf("taxonomies."+t.Taxonomy, t.Blueprint), Usage{"term", t.ID, t.Taxonomy, t.Title()}); err != nil {
			return err
		}
	}
	globals, err := model.Query[models.GlobalVariables]().Get(ctx)
	if err != nil {
		return err
	}
	for _, g := range globals {
		if err := visit("global_set_variables", g.ID, g.Data.V, fieldsOf("globals", g.Handle), Usage{"global", g.Handle, "", g.Handle}); err != nil {
			return err
		}
	}
	return nil
}

// updateReferences rewrites moved paths in content, revisions and SEO defaults. It
// writes to the tables directly, so that moving a file doesn't count as an edit.
func updateReferences(ctx context.Context, container string, renamed map[string]string) error {
	replace := func(p string) (string, bool) { to, ok := renamed[p]; return to, ok }
	entryFields := map[string]map[string]bool{}
	save := func(table string, id any, data map[string]any, fields map[string]bool, usage Usage) error {
		if usage.Kind == "entry" {
			entryFields[usage.ID] = fields
		}
		w := rewriter{container: container, fields: fields, replace: replace}
		next := w.walk(data, false)
		if !w.hit {
			return nil
		}
		_, err := db.Table(table).WhereEq("id", id).Update(ctx, db.Values{"data": db.NewJSON(next)})
		return err
	}
	if err := scan(ctx, container, save); err != nil {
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
		image, _ := w.walk(d.Data.V.OGImage, false).(string)
		if w.hit {
			d.Data.V.OGImage = image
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
	err := scan(ctx, container, func(_ string, _ any, data map[string]any, fields map[string]bool, usage Usage) error {
		w := rewriter{container: container, fields: fields, replace: func(p string) (string, bool) { return p, p == assetPath }}
		w.walk(data, false)
		if w.hit {
			found = append(found, usage)
		}
		return nil
	})
	return found, err
}

// ResolveRef returns the URL of a "container::path" reference. It returns other
// values, such as web addresses, unchanged.
func ResolveRef(ctx context.Context, ref string) string {
	container, assetPath, ok := SplitRef(ref)
	if !ok {
		return ref
	}
	c, err := model.Query[models.AssetContainer]().WhereEq("handle", container).First(ctx)
	if err != nil {
		return ""
	}
	return URLFor(ctx, &c, assetPath)
}
