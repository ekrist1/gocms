package frontend

import (
	"context"
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/pagination"
	"go.laravel.com/view"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/assets"
	"github.com/ekrist1/gocms/bard"
	"github.com/ekrist1/gocms/images"
	"github.com/ekrist1/gocms/models"
	"github.com/ekrist1/gocms/search"
	"github.com/ekrist1/gocms/seo"
	"github.com/ekrist1/gocms/sites"
)

// Controller serves database-driven frontend content pages, sitemap.xml, and robots.txt.
type Controller struct {
	SitemapHook    seo.SitemapHook
	DefaultSite    string
	SiteName       string
	UISDK          bool
	UISDKScriptURL string
	UISDKStyleURL  string
	SetRenderers   map[string]bard.SetRenderer
	// Layout is used where neither the entry or term nor its collection or taxonomy chooses one.
	Layout string
	// Images are the sizes that templates can show images in, made by ImageDriver.
	Images      images.Presets
	ImageDriver images.Driver
	// RichTextImage is the size for images in rich text, or "" to show the files themselves.
	RichTextImage string
	// Access are the rules that decide who may see protected entries.
	Access Access
}

// EntryPageData is passed to entry frontend views (`cms::frontend.entry` or app overrides).
type EntryPageData struct {
	Entry      models.Entry
	Collection models.Collection
	// Data holds the values as they are stored. Fields holds them prepared by field type.
	Data        map[string]any
	Fields      map[string]any
	ContentHTML template.HTML
	// Content is the rendered template, for a layout chosen in the Control Panel.
	Content        template.HTML
	Title          string
	SiteName       string
	UISDK          bool
	UISDKScriptURL string
	UISDKStyleURL  string
}

// TermPageData is passed to taxonomy term frontend views (`cms::frontend.term` or app overrides).
type TermPageData struct {
	Term     models.Term
	Taxonomy models.Taxonomy
	Entries  []*Entry
	// Fields holds the term's values, prepared by field type.
	Fields map[string]any
	// Content is the rendered template, for a layout chosen in the Control Panel.
	Content        template.HTML
	Title          string
	SiteName       string
	UISDK          bool
	UISDKScriptURL string
	UISDKStyleURL  string
}

// ResolveContent resolves any unmatched GET/HEAD request URI against published
// CMS entries and taxonomy terms (just like Statamic's dynamic route resolver).
func (c *Controller) ResolveContent(r *web.Request) *web.Response {
	uri := normalizeURI(r.URL.Path)

	// 1. Try matching a published Entry by URI
	entry, err := model.Query[models.Entry]().
		WhereEq("uri", uri).WhereEq("site", sites.Current(r, c.DefaultSite)).
		WhereEq("published", true).
		First(r)
	if err != nil && !db.IsNotFound(err) {
		return web.Fail(err)
	}
	if err == nil {
		col, err := model.Query[models.Collection]().WhereEq("handle", entry.Collection).First(r)
		if err != nil && !db.IsNotFound(err) {
			return web.Fail(err) // it may be protected
		}
		if entry.ComputeStatus(&col, time.Now()) == "published" {
			return c.servePublished(r, entry, col)
		}
	}

	// 2. Try matching a Taxonomy Term by URI
	term, err := model.Query[models.Term]().
		WhereEq("uri", uri).WhereEq("site", sites.Current(r, c.DefaultSite)).
		First(r)
	if err != nil && !db.IsNotFound(err) {
		return web.Fail(err)
	}
	if err == nil {
		tax, _ := model.Query[models.Taxonomy]().WhereEq("handle", term.Taxonomy).First(r)
		meta := seo.ResolveForTerm(r, &term, c.SiteName)
		if redirect := slashRedirect(r, meta); redirect != nil {
			return redirect
		}
		seo.ApplyHead(r, meta)

		// Fetch published entries tagged with this term slug
		res := c.resolver(r)
		entries, err := res.entries("*", "sort", "-date,-created_at", term.Taxonomy, term.Slug)
		if err != nil {
			return web.Fail(err)
		}

		chosen := func(key string) string { s, _ := term.Data.V[key].(string); return s }
		viewName := pickView(r, "template", chosen("template"), tax.Settings.V.TermTemplate)
		if viewName == "" {
			viewName = "cms::frontend.term"
			if view.Exists(r, term.Taxonomy+".show") {
				viewName = term.Taxonomy + ".show"
			}
		}
		layout := pickView(r, "layout", chosen("layout"), tax.Settings.V.Layout, c.Layout)

		return renderPage(viewName, layout, TermPageData{
			Term:           term,
			Taxonomy:       tax,
			Entries:        entries,
			Fields:         (&Term{Term: term, s: res}).Fields(),
			Title:          term.Title(),
			SiteName:       c.SiteName,
			UISDK:          c.UISDK,
			UISDKScriptURL: c.UISDKScriptURL,
			UISDKStyleURL:  c.UISDKStyleURL,
		}, func(d *TermPageData, html template.HTML) { d.Content = html })
	}

	if seo.SiteDefaults(r, sites.Current(r, c.DefaultSite)).Track404 {
		seo.RecordMiss(r, sites.Current(r, c.DefaultSite), uri)
	}
	return web.Abort(http.StatusNotFound)
}

// RenderEntry renders the public page or an authenticated, in-memory preview.
func (c *Controller) RenderEntry(r *web.Request, entry models.Entry, col models.Collection) *web.Response {
	res := c.resolver(r)
	resolvedData, err := res.resolved(entry)
	if err != nil {
		return web.Fail(err)
	}
	if resolvedData == nil {
		resolvedData = map[string]any{}
	}

	// Cascade SEO metadata into Laravel Go's head package
	meta := seo.ResolveEntryData(r, &entry, resolvedData, c.SiteName)
	if redirect := slashRedirect(r, meta); redirect != nil {
		return redirect
	}
	seo.ApplyHead(r, meta)

	// Read from the resolved data, so that a translation follows its original.
	chosen := func(key string) string { s, _ := resolvedData[key].(string); return s }
	fields, err := res.entry(entry).Fields()
	if err != nil {
		return web.Fail(err)
	}
	// Render primary Bard/content field if present
	var contentHTML template.HTML
	if content, ok := resolvedData["content"]; ok {
		var sets map[string]any
		for _, f := range res.schema("collections."+entry.Collection, entry.Blueprint) {
			if f.Handle == "content" && f.Type == "bard" {
				sets = f.Sets
			}
		}
		contentHTML = res.bard(content, sets)
	}
	viewName := pickEntryView(r, chosen("template"), &entry, &col)
	layout := pickView(r, "layout", chosen("layout"), col.Settings.V.Layout, c.Layout)
	return renderPage(viewName, layout, EntryPageData{
		Entry:          entry,
		Collection:     col,
		Data:           resolvedData,
		Fields:         fields,
		ContentHTML:    contentHTML,
		Title:          entry.Title(),
		SiteName:       c.SiteName,
		UISDK:          c.UISDK,
		UISDKScriptURL: c.UISDKScriptURL,
		UISDKStyleURL:  c.UISDKStyleURL,
	}, func(d *EntryPageData, html template.HTML) { d.Content = html })
}

// Sitemap renders /sitemap.xml dynamically from all published entries and terms.
func (c *Controller) Sitemap(r *web.Request) *web.Response {
	part := 0
	if raw := r.URL.Query().Get("page"); raw != "" {
		n, err := strconv.ParseUint(raw, 10, 16)
		if err != nil || n == 0 {
			return web.Abort(404)
		}
		part = int(n)
	}
	xmlBytes, err := seo.SitemapPart(r, r.Root(), sites.Current(r, c.DefaultSite), c.SitemapHook, part)
	if err != nil {
		return web.Fail(err)
	}
	return web.Text(string(xmlBytes)).WithHeader("Content-Type", "application/xml; charset=utf-8")
}

// Robots renders /robots.txt dynamically from SEO defaults.
func (c *Controller) Robots(r *web.Request) *web.Response {
	body := seo.BuildRobotsTxt(r, r.Root(), sites.Current(r, c.DefaultSite))
	return web.Text(body).WithHeader("Content-Type", "text/plain; charset=utf-8")
}

// ViewFuncs exposes Statamic-like template helpers to every Go html/template in the host app.
func (c *Controller) ViewFuncs(ctx context.Context) template.FuncMap {
	s := c.resolver(ctx)
	return template.FuncMap{
		"cmsSearch": func(index, text string, page ...int) (search.Results, error) {
			q := search.Query{Text: text}
			if len(page) > 0 {
				q.Page = page[0]
			}
			visible, err := s.visible()
			if err != nil {
				return search.Results{}, err
			}
			return search.From(ctx).SearchVisible(ctx, index, q, visible)
		},
		"cmsEntries": func(collection string, args ...any) ([]*Entry, error) {
			return s.entries(collection, args...)
		},
		"cmsPaginate": func(collection string, args ...any) (*pagination.Paginator[*Entry], error) {
			return s.paginate(collection, args...)
		},
		"cmsCollection": func(handle string) []*Entry {
			entries, err := s.entries(handle)
			if err != nil {
				return nil
			}
			return entries
		},
		"cmsEntry": func(collection, slug string) *Entry {
			entries, err := s.entries(collection, "slug", slug, "limit", 1)
			if err != nil || len(entries) == 0 {
				return nil
			}
			return entries[0]
		},
		"cmsTree": func(handle string) ([]*NavItem, error) {
			col, err := model.Query[models.Collection]().WhereEq("handle", handle).First(ctx)
			if db.IsNotFound(err) {
				return nil, nil
			}
			if err != nil {
				return nil, err
			}
			if col.Settings.V.Structure == nil {
				return nil, nil
			}
			order, err := models.ReadOrder(ctx, &col, sites.Current(ctx, c.DefaultSite))
			if err != nil {
				return nil, err
			}
			q, err := s.visible()
			if err != nil {
				return nil, err
			}
			ids, err := q.WhereEq("collection", handle).WhereEq("site", s.site).Pluck[string](ctx, "id")
			if err != nil {
				return nil, err
			}
			return s.resolveTree(models.KeepEntries(order.Items, ids))
		},
		"cmsNav": func(handle string) ([]*NavItem, error) {
			return s.navigation(handle)
		},
		"cmsMarkdown": func(value any) template.HTML {
			return markdown(value)
		},
		"cmsExcerpt": func(words int, value any) string {
			return excerpt(words, value)
		},
		"cmsReadingTime": func(value any) int {
			return readingTime(value)
		},
		"cmsGlobalFields": func(handle string) (map[string]any, error) {
			return s.global(handle)
		},
		"cmsTaxonomy": func(handle string) []*Term {
			terms, err := model.Query[models.Term]().
				WhereEq("taxonomy", handle).
				OrderBy("slug").
				Get(ctx)
			if err != nil {
				return nil
			}
			out := make([]*Term, len(terms))
			for i, term := range terms {
				out[i] = &Term{Term: term, s: s}
			}
			return out
		},
		"cmsGlobal": func(handle string) map[string]any {
			gv, err := model.Query[models.GlobalVariables]().
				WhereEq("handle", handle).
				WhereEq("site", sites.Current(ctx, c.DefaultSite)).
				First(ctx)
			if err != nil || gv.Data.V == nil {
				return map[string]any{}
			}
			return gv.Data.V
		},
		"cmsAssetURL": func(container, assetPath string) string {
			cont := s.container(container)
			if cont == nil {
				return ""
			}
			return s.address(cont, assetPath)
		},
		"cmsAsset": func(ref any) string {
			return s.ref(firstRef(ref))
		},
		"cmsAssetMeta": func(ref any) *Asset {
			if a := s.asset(firstRef(ref)); a != nil && a.ID > 0 {
				return a
			}
			return nil
		},
		"cmsBard": func(val any) template.HTML {
			return s.bard(val, nil)
		},
		"cmsField": func(data map[string]any, key string) any {
			if data == nil {
				return nil
			}
			return data[key]
		},
		"cmsAllowed": func(rule string, entry ...any) (bool, error) {
			return s.asks(rule, entry)
		},
		"cmsUISDK": func() bool {
			return c.UISDK
		},
	}
}

// firstRef reads an assets field, which holds one reference or a list of them.
func firstRef(v any) string {
	if list, ok := v.([]any); ok && len(list) > 0 {
		v = list[0]
	}
	ref, _ := v.(string)
	return ref
}

// ResolveAssetRef resolves Statamic's `container::path/to/file.jpg` references to a URL.
func ResolveAssetRef(ctx context.Context, ref string) string {
	return assets.ResolveRef(ctx, ref)
}

func pickEntryView(r *web.Request, chosen string, entry *models.Entry, col *models.Collection) string {
	byBlueprint := func(name string) string {
		if name == BlueprintTemplate {
			return entry.Collection + "." + entry.Blueprint
		}
		return name
	}
	if name := pickView(r, "template", byBlueprint(chosen), byBlueprint(col.Settings.V.Template)); name != "" {
		return name
	}
	if view.Exists(r, entry.Collection+".show") {
		return entry.Collection + ".show"
	}
	if view.Exists(r, "cms.entry") {
		return "cms.entry"
	}
	return "cms::frontend.entry"
}

func normalizeURI(p string) string {
	if p == "" {
		return "/"
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	if len(p) > 1 {
		p = strings.TrimRight(p, "/")
	}
	return p
}

func slashRedirect(r *web.Request, m seo.ResolvedMeta) *web.Response {
	if r.Method != "GET" && r.Method != "HEAD" || m.TrailingSlash == "" {
		return nil
	}
	// Laravel trims trailing slashes from URL.Path before routing.
	original, err := url.ParseRequestURI(r.RequestURI)
	if err != nil {
		return nil
	}
	path := m.Path(r.URL.Path)
	if path == original.Path || strings.HasPrefix(path, "//") || strings.Contains(path, `\`) {
		return nil
	}
	dest := url.URL{Path: path, RawQuery: r.URL.RawQuery}
	return web.Redirect(dest.String()).WithStatus(301)
}

func (c *Controller) Humans(r *web.Request) *web.Response {
	text := seo.SiteDefaults(r, sites.Current(r, c.DefaultSite)).HumansTxt
	if text == "" {
		return c.ResolveContent(r)
	}
	return web.Text(text).WithHeader("Content-Type", "text/plain; charset=utf-8")
}
