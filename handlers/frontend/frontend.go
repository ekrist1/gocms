package frontend

import (
	"context"
	"html/template"
	"net/http"
	"strings"
	"time"

	"go.laravel.com/model"
	"go.laravel.com/view"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/assets"
	"github.com/ekrist1/gocms/bard"
	"github.com/ekrist1/gocms/models"
	"github.com/ekrist1/gocms/seo"
)

// Controller serves database-driven frontend content pages, sitemap.xml, and robots.txt.
type Controller struct {
	DefaultSite    string
	SiteName       string
	UISDK          bool
	UISDKScriptURL string
	UISDKStyleURL  string
	SetRenderers   map[string]bard.SetRenderer
}

// EntryPageData is passed to entry frontend views (`cms::frontend.entry` or app overrides).
type EntryPageData struct {
	Entry          models.Entry
	Collection     models.Collection
	Data           map[string]any
	ContentHTML    template.HTML
	Title          string
	SiteName       string
	UISDK          bool
	UISDKScriptURL string
	UISDKStyleURL  string
}

// TermPageData is passed to taxonomy term frontend views (`cms::frontend.term` or app overrides).
type TermPageData struct {
	Term           models.Term
	Taxonomy       models.Taxonomy
	Entries        []models.Entry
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
		WhereEq("uri", uri).
		WhereEq("published", true).
		First(r)
	if err == nil {
		col, _ := model.Query[models.Collection]().WhereEq("handle", entry.Collection).First(r)
		if entry.ComputeStatus(&col, time.Now()) == "published" {
			return c.RenderEntry(r, entry, col)
		}
	}

	// 2. Try matching a Taxonomy Term by URI
	term, err := model.Query[models.Term]().
		WhereEq("uri", uri).
		First(r)
	if err == nil {
		tax, _ := model.Query[models.Taxonomy]().WhereEq("handle", term.Taxonomy).First(r)
		meta := seo.ResolveForTerm(r, &term, c.SiteName)
		seo.ApplyHead(r, meta)

		// Fetch published entries tagged with this term slug
		entries := findEntriesForTerm(r, &term)

		viewName := "cms::frontend.term"
		if tax.Settings.V.TermTemplate != "" && view.Exists(r, tax.Settings.V.TermTemplate) {
			viewName = tax.Settings.V.TermTemplate
		} else if view.Exists(r, term.Taxonomy+".show") {
			viewName = term.Taxonomy + ".show"
		}

		return web.View(viewName, TermPageData{
			Term:           term,
			Taxonomy:       tax,
			Entries:        entries,
			Title:          term.Title(),
			SiteName:       c.SiteName,
			UISDK:          c.UISDK,
			UISDKScriptURL: c.UISDKScriptURL,
			UISDKStyleURL:  c.UISDKStyleURL,
		})
	}

	return web.Abort(http.StatusNotFound)
}

// RenderEntry renders the public page or an authenticated, in-memory preview.
func (c *Controller) RenderEntry(r *web.Request, entry models.Entry, col models.Collection) *web.Response {
	resolvedData, _ := entry.ResolvedData(r)
	if resolvedData == nil {
		resolvedData = map[string]any{}
	}

	// Cascade SEO metadata into Laravel Go's head package
	meta := seo.ResolveForEntry(r, &entry, c.SiteName)
	seo.ApplyHead(r, meta)

	// Render primary Bard/content field if present
	var contentHTML template.HTML
	if rawContent, ok := resolvedData["content"]; ok {
		contentHTML = bard.Render(rawContent, bard.RenderOptions{
			SetRenderers: c.SetRenderers,
			AssetURL: func(ref string) string {
				return ResolveAssetRef(r, ref)
			},
		})
	}

	viewName := pickEntryView(r, &entry, &col)
	return web.View(viewName, EntryPageData{
		Entry:          entry,
		Collection:     col,
		Data:           resolvedData,
		ContentHTML:    contentHTML,
		Title:          entry.Title(),
		SiteName:       c.SiteName,
		UISDK:          c.UISDK,
		UISDKScriptURL: c.UISDKScriptURL,
		UISDKStyleURL:  c.UISDKStyleURL,
	})
}

// Sitemap renders /sitemap.xml dynamically from all published entries and terms.
func (c *Controller) Sitemap(r *web.Request) *web.Response {
	xmlBytes, err := seo.BuildSitemapXML(r, r.Root(), c.DefaultSite)
	if err != nil {
		return web.Fail(err)
	}
	return web.Text(string(xmlBytes)).WithHeader("Content-Type", "application/xml; charset=utf-8")
}

// Robots renders /robots.txt dynamically from SEO defaults.
func (c *Controller) Robots(r *web.Request) *web.Response {
	body := seo.BuildRobotsTxt(r, r.Root(), c.DefaultSite)
	return web.Text(body).WithHeader("Content-Type", "text/plain; charset=utf-8")
}

// ViewFuncs exposes Statamic-like template helpers to every Go html/template in the host app.
func (c *Controller) ViewFuncs(ctx context.Context) template.FuncMap {
	return template.FuncMap{
		"cmsCollection": func(handle string) []models.Entry {
			entries, err := model.Query[models.Entry]().
				WhereEq("collection", handle).
				WhereEq("published", true).
				OrderByDesc("date").
				OrderByDesc("created_at").
				Get(ctx)
			if err != nil {
				return nil
			}
			return entries
		},
		"cmsEntry": func(collection, slug string) *models.Entry {
			e, err := model.Query[models.Entry]().
				WhereEq("collection", collection).
				WhereEq("slug", slug).
				WhereEq("published", true).
				First(ctx)
			if err != nil {
				return nil
			}
			return &e
		},
		"cmsTaxonomy": func(handle string) []models.Term {
			terms, err := model.Query[models.Term]().
				WhereEq("taxonomy", handle).
				OrderBy("slug").
				Get(ctx)
			if err != nil {
				return nil
			}
			return terms
		},
		"cmsGlobal": func(handle string) map[string]any {
			gv, err := model.Query[models.GlobalVariables]().
				WhereEq("handle", handle).
				WhereEq("site", c.DefaultSite).
				First(ctx)
			if err != nil || gv.Data.V == nil {
				return map[string]any{}
			}
			return gv.Data.V
		},
		"cmsAssetURL": func(container, assetPath string) string {
			cont, err := model.Query[models.AssetContainer]().WhereEq("handle", container).First(ctx)
			if err != nil {
				return ""
			}
			return assets.URLFor(ctx, &cont, assetPath)
		},
		"cmsAsset": func(ref any) string {
			return assets.ResolveRef(ctx, firstRef(ref))
		},
		"cmsAssetMeta": func(ref any) *models.AssetMeta {
			container, path, ok := assets.SplitRef(firstRef(ref))
			if !ok {
				return nil
			}
			meta, err := model.Query[models.AssetMeta]().WhereEq("container", container).WhereEq("path", path).First(ctx)
			if err != nil {
				return nil
			}
			return &meta
		},
		"cmsBard": func(val any) template.HTML {
			return bard.Render(val, bard.RenderOptions{
				SetRenderers: c.SetRenderers,
				AssetURL: func(ref string) string {
					return ResolveAssetRef(ctx, ref)
				},
			})
		},
		"cmsField": func(data map[string]any, key string) any {
			if data == nil {
				return nil
			}
			return data[key]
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

func pickEntryView(r *web.Request, entry *models.Entry, col *models.Collection) string {
	if tpl := entry.StringField("template"); tpl != "" && view.Exists(r, tpl) {
		return tpl
	}
	if col != nil && col.Settings.V.Template != "" && view.Exists(r, col.Settings.V.Template) {
		return col.Settings.V.Template
	}
	if view.Exists(r, entry.Collection+".show") {
		return entry.Collection + ".show"
	}
	if view.Exists(r, "cms.entry") {
		return "cms.entry"
	}
	return "cms::frontend.entry"
}

func findEntriesForTerm(ctx context.Context, term *models.Term) []models.Entry {
	all, err := model.Query[models.Entry]().
		WhereEq("published", true).
		OrderByDesc("date").
		OrderByDesc("created_at").
		Get(ctx)
	if err != nil {
		return nil
	}
	var matched []models.Entry
	for _, e := range all {
		if e.Data.V == nil {
			continue
		}
		raw, ok := e.Data.V[term.Taxonomy]
		if !ok {
			continue
		}
		switch v := raw.(type) {
		case string:
			if v == term.Slug {
				matched = append(matched, e)
			}
		case []any:
			for _, item := range v {
				if s, ok := item.(string); ok && s == term.Slug {
					matched = append(matched, e)
					break
				}
			}
		}
	}
	return matched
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
