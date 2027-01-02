package frontend

import (
	"bytes"
	"context"
	"html/template"
	"log/slog"
	"strings"
	"sync"

	"go.laravel.com/view"
	"go.laravel.com/web"
)

// View is a template or layout that people can choose in the Control Panel.
type View struct {
	// Name is the view's name, such as "blog.feature" for resources/views/blog/feature.html.
	Name string
	// Label is shown in the Control Panel. It defaults to the name.
	Label string
}

// BlueprintTemplate picks the view named after an entry's collection and
// blueprint, as in Statamic: "articles.long" for the blueprint "long".
const BlueprintTemplate = "@blueprint"

// ViewName accepts Statamic's "blog/show" as well as "blog.show".
func ViewName(name string) string {
	return strings.ReplaceAll(strings.TrimSpace(name), "/", ".")
}

// pickView returns the first of names that exists. A chosen view that is
// missing is logged, so that falling back to another doesn't go unnoticed.
func pickView(r *web.Request, kind string, names ...string) string {
	for _, name := range names {
		if name = ViewName(name); name == "" {
			continue
		}
		if view.Exists(r, name) {
			return name
		}
		warnOnce(r, kind+" "+name, "cms: the chosen "+kind+" doesn't exist, so another is used", "name", name)
	}
	return ""
}

var warned sync.Map

func warnOnce(ctx context.Context, key, message string, args ...any) {
	if _, seen := warned.LoadOrStore(key, true); !seen {
		slog.WarnContext(ctx, message, args...)
	}
}

// renderPage renders a template inside the chosen layout. Without a layout the
// template renders on its own, and may name a layout itself.
//
// Go templates can't choose a layout while they render. So the template's
// "content" block, or all of it if it has none, is rendered first and given to
// the layout as .Content.
func renderPage[T any](name, layout string, data T, setContent func(*T, template.HTML)) *web.Response {
	if layout == "" {
		return web.View(name, data)
	}
	return web.View(name, data).Fragment("content").Then(func(r *web.Request, res *web.Response) error {
		content := bytes.TrimSpace(res.Body)
		if len(content) == 0 {
			whole, err := view.Render(r, name, data)
			if err != nil {
				return err
			}
			if bytes.Contains(bytes.ToLower(whole), []byte("<html")) {
				// It names its own layout, and its content block is empty or has another name.
				res.Body = whole
				return nil
			}
			content = bytes.TrimSpace(whole)
		}
		inLayout := data
		setContent(&inLayout, template.HTML(content))
		page, err := view.Render(r, layout, inLayout)
		if err != nil {
			return err
		}
		if !bytes.Contains(page, content) {
			// Serving the page without its content would be worse than without the chosen layout.
			warnOnce(r, "content "+layout, "cms: the layout doesn't show {{.Content}}, so the template is used without it", "layout", layout, "template", name)
			page, err = view.Render(r, name, data)
			if err != nil {
				return err
			}
		}
		res.Body = page
		return nil
	})
}
