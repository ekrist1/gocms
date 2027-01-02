package cp

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/assets"
	"github.com/ekrist1/gocms/models"
	"github.com/ekrist1/gocms/seo"
)

// --- SEO & Redirects ---

type SEOPage struct {
	LayoutData
	SiteSEO                                   models.SEODefaultData
	Scope, Locale, Query, Structured, Sitemap string
	Scopes                                    map[string]string
	Locales                                   []string
	ImageURL, XImageURL                       string // of the sharing image
	Root                                      string
}

// RobotsChoices are the usual instructions for search engines.
func (SEOPage) RobotsChoices() map[string]string {
	return map[string]string{
		"index, follow":     "Show pages and follow their links",
		"index, nofollow":   "Show pages, don’t follow links",
		"noindex, follow":   "Leave pages out, follow their links",
		"noindex, nofollow": "Leave pages out, don’t follow links",
	}
}

func (c *Controller) SEOIndex(r *web.Request) *web.Response {
	rec, err := c.siteSEO(r)
	if err != nil {
		return web.Fail(err)
	}
	return c.seoPage(r, rec, "", "")
}

func (c *Controller) seoPage(r *web.Request, rec models.SEODefault, problem, raw string) *web.Response {
	scopes := map[string]string{"site": "Entire site"}
	cols, err := model.Query[models.Collection]().Get(r)
	if err != nil {
		return web.Fail(err)
	}
	taxes, err := model.Query[models.Taxonomy]().Get(r)
	if err != nil {
		return web.Fail(err)
	}
	locales := append([]string{c.DefaultSite, rec.Site}, c.SEOSites...)
	for _, col := range cols {
		scopes["collections::"+col.Handle] = "Collection · " + col.Title
		locales = append(locales, col.Settings.V.Sites...)
	}
	for _, tax := range taxes {
		scopes["taxonomies::"+tax.Handle] = "Taxonomy · " + tax.Title
		locales = append(locales, tax.Settings.V.Sites...)
	}
	sites, err := model.Query[models.Entry]().Distinct().Pluck[string](r, "site")
	if err != nil {
		return web.Fail(err)
	}
	locales = append(locales, sites...)
	slices.Sort(locales)
	structured := ""
	if rec.Data.V.JSONLD != nil {
		b, _ := json.MarshalIndent(rec.Data.V.JSONLD, "", "  ")
		structured = string(b)
	}
	enabled := ""
	if v := rec.Data.V.SitemapEnabled; v != nil {
		if *v {
			enabled = "true"
		} else {
			enabled = "false"
		}
	}
	layout := c.layout(r, "SEO defaults")
	if problem != "" {
		layout.ErrorMsg = problem
		structured = raw
	}
	return formPage("cms::cp.seo", SEOPage{
		Scopes: scopes, Locales: slices.Compact(locales), Scope: rec.Handle, Locale: rec.Site, Query: c.seoQuery(rec), Structured: structured, Sitemap: enabled,
		LayoutData: layout,
		SiteSEO:    rec.Data.V,
		ImageURL:   assets.OpenRef(r, rec.Data.V.OGImage),
		XImageURL:  assets.OpenRef(r, rec.Data.V.TwitterImage),
		Root:       r.Root(),
	}, problem)
}

func (c *Controller) seoQuery(rec models.SEODefault) string {
	if rec.Site == c.DefaultSite && rec.Handle == "site" {
		return ""
	}
	return "?" + url.Values{"site": {rec.Site}, "scope": {rec.Handle}}.Encode()
}

// siteSEO returns the site's SEO defaults, which have no ID until they are saved.
func (c *Controller) siteSEO(r *web.Request) (models.SEODefault, error) {
	scope, site := r.URL.Query().Get("scope"), r.URL.Query().Get("site")
	if scope == "" {
		scope = "site"
	}
	if site == "" {
		site = c.DefaultSite
	}
	if scope != "site" && !strings.HasPrefix(scope, "collections::") && !strings.HasPrefix(scope, "taxonomies::") {
		return models.SEODefault{}, sql.ErrNoRows
	}
	rec, err := model.Query[models.SEODefault]().WhereEq("handle", scope).WhereEq("site", site).First(r)
	if errors.Is(err, sql.ErrNoRows) {
		return models.SEODefault{Handle: scope, Site: site}, nil
	}
	return rec, err
}

func (c *Controller) SEOSave(r *web.Request) *web.Response {
	var form struct {
		SiteName        string     `json:"site_name"`
		CanonicalChoice string     `json:"canonical_choice"`
		TitleSeparator  string     `json:"title_separator"`
		Description     string     `json:"description"`
		Robots          string     `json:"robots"`
		OGImage         string     `json:"og_image"`
		TwitterCard     string     `json:"twitter_card"`
		TwitterHandle   string     `json:"twitter_handle"`
		RobotsTxt       string     `json:"robots_txt"`
		Extra           formValues `json:"extra"`
		Template        formValues `json:"template"`
	}
	if err := r.BindInto(&form); err != nil {
		return web.Fail(err)
	}
	rec, err := c.siteSEO(r)
	if err != nil {
		return web.Fail(err)
	}
	// Keep the settings that aren't on the form, such as structured data.
	data := rec.Data.V
	data.SiteName = strings.TrimSpace(form.SiteName)
	data.TitleSeparator = strings.TrimSpace(form.TitleSeparator)
	data.Description = strings.TrimSpace(form.Description)
	data.Robots = strings.TrimSpace(form.Robots)
	data.OGImage = strings.TrimSpace(form.OGImage)
	data.TwitterCard = strings.TrimSpace(form.TwitterCard)
	data.TwitterHandle = strings.TrimSpace(form.TwitterHandle)
	data.RobotsTxt = form.RobotsTxt
	if title, ok := form.Template.strings()["title"]; ok {
		data.TitleTemplate = strings.TrimSpace(title)
	}
	extra := form.Extra.strings()
	var problem string
	for k, v := range extra {
		v = strings.TrimSpace(v)
		switch k {
		case "title":
			data.Title = v
		case "title_field":
			data.TitleField = v
		case "description_field":
			data.DescriptionField = v
		case "image_field":
			data.ImageField = v
		case "og_title":
			data.OGTitle = v
		case "og_description":
			data.OGDescription = v
		case "og_image_alt":
			data.OGImageAlt = v
		case "twitter_title":
			data.TwitterTitle = v
		case "twitter_description":
			data.TwitterDescription = v
		case "twitter_image":
			data.TwitterImage = v
		case "google_verification":
			data.GoogleVerification = v
		case "bing_verification":
			data.BingVerification = v
		case "yandex_verification":
			data.YandexVerification = v
		case "humans_txt":
			data.HumansTxt = v
		case "trailing_slash":
			data.TrailingSlash = v
		case "identity_type":
			data.IdentityType = v
		case "identity_name":
			data.IdentityName = v
		case "identity_logo":
			data.IdentityLogo = v
		case "breadcrumbs":
			data.Breadcrumbs = v == "true"
		case "auto_redirects":
			data.AutoRedirects = v == "true"
		case "track404":
			data.Track404 = v == "true"
		case "canonical_mode":
			data.CanonicalMode = v
		case "sitemap_priority":
			data.SitemapPriority = v
		case "sitemap_changefreq":
			data.SitemapChangeFreq = v
		case "og_type":
			data.OGType = v

		case "sitemap_enabled":
			data.SitemapEnabled = nil
			if v != "" {
				enabled := v == "true"
				data.SitemapEnabled = &enabled
			}
		case "json_ld":
			data.JSONLD = nil
			if v != "" && (json.Unmarshal([]byte(v), &data.JSONLD) != nil || data.JSONLD == nil) {
				problem = "Enter one JSON-LD object."
			}
		}
	}
	switch form.CanonicalChoice {
	case "inherit":
		data.CanonicalMode = ""
	case "current":
		data.CanonicalMode = "current"
	case "custom":
		u, err := url.Parse(data.CanonicalMode)
		if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
			problem = "Enter a complete canonical URL starting with https:// or http://."
		}
	}
	if problem == "" {
		problem = seo.Validate(data)
	}
	if problem != "" {
		rec.Data = db.NewJSON(data)
		return c.seoPage(r, rec, problem, extra["json_ld"])
	}
	if rec.ID != 0 {
		err = model.Update(r, &rec, db.Values{"data": db.NewJSON(data)})
	} else {
		rec.Data = db.NewJSON(data)
		err = model.Create(r, &rec)
	}
	if err != nil {
		return web.Fail(err)
	}
	c.flash(r, "SEO defaults saved.")
	return web.Redirect(c.CPPrefix + "/seo" + c.seoQuery(rec))
}
