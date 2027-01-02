package cp

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/assets"
	"github.com/ekrist1/gocms/models"
	"github.com/ekrist1/gocms/panel"
	"github.com/ekrist1/gocms/seo"
)

func (c *Controller) RegisterSEO() {
	p, site, prefix, brand := c.Panel, c.DefaultSite, c.CPPrefix, c.SiteName
	p.Nav(panel.Tools, panel.Item{Title: "SEO defaults", Icon: "Search", Path: "/seo", Permission: "manage seo", Order: 10})
	p.Permissions("Site", panel.Permission{Handle: "manage seo", Label: "Manage SEO defaults"})
	p.Routes(func(r *routing.Router) {
		r.Get("/seo", c.SEOIndex).Name("seo.index")
		r.Get("/seo/reports", c.SEOReports).Middleware(panel.Require("manage seo")).Name("seo.reports")
		r.Post("/seo/reports", c.RunSEO).Middleware(panel.Require("manage seo")).Name("seo.run")
		r.Post("/seo", c.SEOSave).Middleware(panel.Require("manage seo")).Name("seo.save")
	})

	p.Component(panel.Component{Handle: "seo", Label: "SEO", Placement: panel.EntryTab, View: "cms::cp.seo_entry", Preview: func(r *web.Request, entry models.Entry) *web.Response {
		meta := seo.ResolveForEntry(r, &entry, brand)
		uri := ""
		if entry.URI != nil {
			uri = meta.Path(*entry.URI)
		}
		return web.JSON(map[string]any{
			"title":        meta.FullTitle(),
			"description":  meta.Description,
			"url":          strings.TrimRight(r.Root(), "/") + uri,
			"social":       meta.OGTitle,
			"summary":      meta.OGDescription,
			"image":        assets.OpenRef(r, meta.OGImage),
			"site":         meta.SiteName,
			"card":         meta.TwitterCard,
			"twitter":      meta.TwitterTitle,
			"tweet":        meta.TwitterDescription,
			"twitterImage": assets.OpenRef(r, meta.TwitterImage),
		}).WithHeader("Cache-Control", "private, no-store")
	},
		Data: func(_ *web.Request, e models.Entry) (any, error) { return seoEntry{e}, nil },
		Apply: func(_ context.Context, data map[string]any, v map[string]*string) error {
			if problem := applySEO(data, v); problem != "" {
				return errors.New(problem)
			}
			return nil
		}})
	p.Component(panel.Component{Handle: "seo-health", Label: "SEO", Permission: "manage seo", Placement: panel.Dashboard, View: "cms::cp.seo_widget",
		Data: func(r *web.Request, _ models.Entry) (any, error) {
			report, err := model.Query[seo.Report]().WhereEq("site", site).OrderByDesc("id").First(r)
			if err != nil && !db.IsNotFound(err) {
				return nil, err
			}
			misses, err := model.Query[seo.Miss]().WhereEq("site", site).OrderByDesc("updated_at").Limit(3).Get(r)
			return struct {
				CPPrefix  string
				LatestSEO seo.Report
				Misses    []seo.Miss
			}{prefix, report, misses}, err
		}})
}

type seoEntry struct{ Entry models.Entry }

func (p seoEntry) SEOValues() map[string]string {
	return seoValues(p.Entry.Data.V)
}

func seoValues(record map[string]any) map[string]string {
	values := map[string]string{}
	data, _ := record["seo"].(map[string]any)
	for k, v := range data {
		values[k] = inputText(v)
	}
	return values
}

func (seoEntry) SEOFields() map[string]string { return advancedSEOFields() }

func advancedSEOFields() map[string]string {
	return map[string]string{
		"title_template":      "Title template (%s)",
		"og_title":            "Sharing title",
		"og_description":      "Sharing description",
		"og_type":             "Open Graph type",
		"og_image_alt":        "Image alternative text",
		"twitter_title":       "X title",
		"twitter_description": "X description",
		"twitter_image":       "X image",
		"twitter_card":        "X card (summary or summary_large_image)",
		"twitter_handle":      "X account",
		"sitemap_priority":    "Sitemap priority (0–1)",
		"sitemap_changefreq":  "Change frequency (e.g. weekly)",
	}
}

func applySEO(data map[string]any, fields formValues) string {
	if len(fields) > 0 {
		seoMap := map[string]any{}
		if prev, ok := data["seo"].(map[string]any); ok {
			maps.Copy(seoMap, prev)
		}
		values := fields.strings()
		if problem := seo.Validate(models.SEODefaultData{TitleTemplate: values["title_template"], SitemapPriority: values["sitemap_priority"], SitemapChangeFreq: values["sitemap_changefreq"]}); problem != "" {
			return problem
		}
		for k, v := range values {
			if strings.TrimSpace(v) != "" {
				v = strings.TrimSpace(v)
				switch k {
				case "json_ld":
					var obj map[string]any
					if json.Unmarshal([]byte(v), &obj) != nil || obj == nil || seo.Validate(models.SEODefaultData{JSONLD: obj}) != "" {
						return "Enter a JSON-LD object with @type and no empty values."
					}
					seoMap[k] = obj
				case "sitemap":
					seoMap[k] = v == "true"
				default:
					seoMap[k] = v
				}
			} else {
				delete(seoMap, k)
			}
		}
		if len(seoMap) > 0 {
			data["seo"] = seoMap
		} else {
			delete(data, "seo")
		}
	}

	return ""
}
