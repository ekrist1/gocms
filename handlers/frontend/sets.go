package frontend

import (
	"context"
	"html/template"
	"regexp"

	laravel "go.laravel.com"
	"go.laravel.com/view"

	"github.com/ekrist1/gocms/assets"
	"github.com/ekrist1/gocms/bard"
	"github.com/ekrist1/gocms/blueprint"
)

// Set is a set in rich text as its template sees it.
type Set struct {
	Type string
	// Values holds the values as they are stored. Fields holds them prepared by field type.
	Values map[string]any
	Fields map[string]any
}

// The name comes from content, so it must not lead to other views.
var setHandle = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

// SetView returns the name of the view that shows a set, such as "sets.video",
// or "" if there is none.
func SetView(ctx context.Context, handle string) string {
	if name := "sets." + handle; setHandle.MatchString(handle) && view.Exists(ctx, name) {
		return name
	}
	return ""
}

// The bundled figure stores a file, which a blueprint needn't describe.
var figure = map[string]any{"fields": []any{
	map[string]any{"handle": "image", "field": map[string]any{"type": "assets", "max_items": 1}},
}}

// bard renders rich text. sets describes the sets of its field, and can be nil
// if the field isn't known. A set uses the function registered for it, then its
// view, then the built-in HTML.
func (s *resolver) bard(v any, sets map[string]any) template.HTML {
	opt := bard.RenderOptions{
		SetRenderers: s.c.SetRenderers,
		AssetURL:     func(ref string) string { return assets.ResolveRef(s.ctx, ref) },
	}
	if s.c.RichTextImage != "" {
		opt.Image = func(src string, attributes ...string) template.HTML {
			a := s.asset(src)
			if a == nil || a.ID == 0 {
				return ""
			}
			img, err := a.Picture(s.c.RichTextImage, attributes...)
			if err != nil {
				laravel.Report(s.ctx, err)
			}
			return img
		}
	}
	opt.DefaultSetRenderer = func(name string, values map[string]any) template.HTML {
		page := SetView(s.ctx, name)
		if page == "" {
			return bard.DefaultSetHTML(name, values, opt)
		}
		config := blueprint.FindSet(sets, name)
		if config == nil && name == "image" {
			config = figure
		}
		html, err := view.Render(s.ctx, page, Set{Type: name, Values: values, Fields: s.values(s.nested(config), values)})
		if err != nil {
			// One broken set must not take the page down.
			laravel.Report(s.ctx, err)
			return ""
		}
		return template.HTML(html)
	}
	return bard.Render(v, opt)
}
