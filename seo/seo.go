package seo

import (
	"context"
	"encoding/xml"
	"fmt"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/head"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/assets"
	"github.com/ekrist1/gocms/bard"
	"github.com/ekrist1/gocms/models"
)

// ResolvedMeta holds the merged SEO metadata for an entry, term, or site page.
type ResolvedMeta struct {
	OGTitle, OGDescription, TwitterTitle, TwitterDescription, TwitterImage string
	GoogleVerification, BingVerification, YandexVerification               string
	IdentityType, IdentityName, IdentityLogo                               string
	Breadcrumbs, SitemapEnabled                                            bool
	SitemapPriority, SitemapChangeFreq, TrailingSlash                      string
	JSONLD                                                                 map[string]any

	Title         string
	TitleTemplate string
	Description   string
	Robots        string
	Canonical     string
	OGType        string
	OGImage       string
	OGImageAlt    string
	SiteName      string
	TwitterCard   string
	TwitterHandle string
}

// ResolveForEntry includes inherited translation fields.
func ResolveForEntry(ctx context.Context, entry *models.Entry, siteName string) ResolvedMeta {
	data, _ := entry.ResolvedData(ctx)
	return ResolveEntryData(ctx, entry, data, siteName)
}

func ResolveEntryData(ctx context.Context, entry *models.Entry, data map[string]any, siteName string) ResolvedMeta {
	m := resolve(loadDefault(ctx, "site", entry.Site), loadDefault(ctx, "collections::"+entry.Collection, entry.Site), siteName, data, entry.Title(), false)
	if !entry.Published {
		m.Robots = "noindex, nofollow"
	}
	return m
}

func ResolveForTerm(ctx context.Context, term *models.Term, siteName string) ResolvedMeta {
	return resolve(loadDefault(ctx, "site", term.Site), loadDefault(ctx, "taxonomies::"+term.Taxonomy, term.Site), siteName, term.Data.V, term.Title(), true)
}

func (m ResolvedMeta) FullTitle() string { return strings.Replace(m.TitleTemplate, "%s", m.Title, 1) }

func (m ResolvedMeta) Path(uri string) string {
	if uri == "" || uri == "/" {
		return uri
	}
	switch m.TrailingSlash {
	case "add":
		return strings.TrimRight(uri, "/") + "/"
	case "remove":
		return strings.TrimRight(uri, "/")
	}
	return uri
}

// ApplyHead merges ResolvedMeta into Laravel Go's server-side head metadata.
func ApplyHead(r *web.Request, m ResolvedMeta) {
	h := head.Head{
		Title:         m.Title,
		TitleTemplate: m.TitleTemplate,
		Description:   m.Description,
		Robots:        m.Robots,
		Type:          m.OGType,
		SiteName:      m.SiteName,
		TwitterCard:   m.TwitterCard,
	}
	if m.Canonical != "" {
		h.Canonical = head.CanonicalURL(m.Canonical)
	} else if m.TrailingSlash == "add" {
		h.Canonical = head.CanonicalURL(m.Path(r.URL.EscapedPath()))
	} else {
		h.Canonical = head.CurrentURL()
	}
	if image := assets.ResolveRef(r, m.OGImage); image != "" {
		h.Images = []head.Image{{URL: image, Alt: m.OGImageAlt}}
	}
	h.Meta = map[string]string{}
	for key, value := range map[string]string{
		"twitter:site": m.TwitterHandle, "og:title": m.OGTitle, "og:description": m.OGDescription,
		"twitter:title": firstNonEmpty(m.TwitterTitle, m.OGTitle), "twitter:description": firstNonEmpty(m.TwitterDescription, m.OGDescription),
		"google-site-verification": m.GoogleVerification, "msvalidate.01": m.BingVerification, "yandex-verification": m.YandexVerification,
	} {
		if value != "" {
			h.Meta[key] = value
		}
	}
	if image := assets.ResolveRef(r, m.TwitterImage); image != "" {
		h.Meta["twitter:image"] = absolute(r.Root(), image)
	}
	h.Schemas = schemas(r, m)
	head.Merge(r, h)
}

type sitemapURLSet struct {
	XMLName xml.Name     `xml:"urlset"`
	Xmlns   string       `xml:"xmlns,attr"`
	URLs    []SitemapURL `xml:"url"`
}

// SitemapHook can add application routes or filter the generated URLs.
type SitemapHook func(context.Context, string, []SitemapURL) ([]SitemapURL, error)

type SitemapURL struct {
	Loc        string `xml:"loc"`
	LastMod    string `xml:"lastmod,omitempty"`
	ChangeFreq string `xml:"changefreq,omitempty"`
	Priority   string `xml:"priority,omitempty"`
}

// BuildSitemapXML generates a standard XML sitemap for all published entries and terms
// that have not opted out of the sitemap.
func BuildSitemapXML(ctx context.Context, rootURL, site string) ([]byte, error) {
	return BuildSitemapWithHook(ctx, rootURL, site, nil)
}

func BuildSitemapWithHook(ctx context.Context, rootURL, site string, hook SitemapHook) ([]byte, error) {
	return SitemapPart(ctx, rootURL, site, hook, 0)
}

const partSize = 10000

type indexLocation struct {
	Loc string `xml:"loc"`
}

type sitemapIndex struct {
	XMLName   xml.Name        `xml:"sitemapindex"`
	Xmlns     string          `xml:"xmlns,attr"`
	Locations []indexLocation `xml:"sitemap"`
}

// SitemapPart returns the root document for zero and one-based parts otherwise.
// Only hooks that transform the complete list require keeping every URL.
func SitemapPart(ctx context.Context, rootURL, site string, hook SitemapHook, part int) ([]byte, error) {
	rootURL = strings.TrimRight(rootURL, "/")
	set := sitemapURLSet{Xmlns: "http://www.sitemaps.org/schemas/sitemap/0.9"}
	count := 0
	add := func(u SitemapURL) {
		if hook != nil || count/partSize == max(0, part-1) {
			set.URLs = append(set.URLs, u)
		}
		count++
	}
	err := walkPages(ctx, site, "", func(p page) {
		m := p.Meta
		if !m.SitemapEnabled || !m.Indexable() {
			return
		}
		loc := rootURL + m.Path(p.URI)
		if m.Canonical != "" && absolute(rootURL, m.Canonical) != loc {
			return
		}
		priority := "0.5"
		if p.Term {
			priority = "0.4"
		} else if p.URI == "/" {
			priority = "1.0"
		}
		add(SitemapURL{Loc: loc, LastMod: p.Updated.UTC().Format(time.RFC3339), ChangeFreq: firstNonEmpty(m.SitemapChangeFreq, "weekly"), Priority: firstNonEmpty(m.SitemapPriority, priority)})
	})
	if err != nil {
		return nil, err
	}
	if hook != nil {
		set.URLs, err = hook(ctx, site, set.URLs)
		if err != nil {
			return nil, err
		}
		count = len(set.URLs)
		start := min(count, max(0, part-1)*partSize)
		set.URLs = set.URLs[start:min(start+partSize, count)]
	}
	var document any = set
	if part == 0 && count > partSize {
		idx := sitemapIndex{Xmlns: set.Xmlns}
		for i := 0; i < count; i += partSize {
			idx.Locations = append(idx.Locations, indexLocation{rootURL + "/sitemap.xml?page=" + strconv.Itoa(i/partSize+1)})
		}
		document = idx
	}
	body, err := xml.MarshalIndent(document, "", "  ")
	if err != nil {
		return nil, err
	}
	return append([]byte(xml.Header), body...), nil
}

// BuildRobotsTxt renders robots.txt from the site's SEO default or a sensible default.
func BuildRobotsTxt(ctx context.Context, rootURL, site string) string {
	siteDef := loadDefault(ctx, "site", site)
	if strings.TrimSpace(siteDef.RobotsTxt) != "" {
		return siteDef.RobotsTxt
	}
	rootURL = strings.TrimRight(rootURL, "/")
	return fmt.Sprintf("User-agent: *\nAllow: /\n\nSitemap: %s/sitemap.xml\n", rootURL)
}

func loadDefault(ctx context.Context, handle, site string) models.SEODefaultData {
	if site == "" {
		site = "default"
	}
	rec, err := model.Query[models.SEODefault]().
		WhereEq("handle", handle).
		WhereEq("site", site).
		First(ctx)
	if err != nil {
		return models.SEODefaultData{}
	}
	return rec.Data.V
}

func resolve(site, section models.SEODefaultData, brand string, data map[string]any, title string, term bool) ResolvedMeta {
	item, _ := data["seo"].(map[string]any)
	get := func(key string) string { return firstNonEmpty(strField(item, key), strField(data, "seo_"+key)) }
	pick := firstNonEmpty
	field := func(name string) string {
		if name == "" {
			return ""
		}
		if list, ok := data[name].([]any); ok && len(list) > 0 {
			if v, ok := list[0].(string); ok {
				return v
			}
		}
		if v := strField(data, name); v != "" {
			return v
		}
		return bard.PlainText(data[name])
	}
	name := pick(section.SiteName, site.SiteName, brand, "GoCMS")
	template := pick(get("title_template"), section.TitleTemplate, site.TitleTemplate, "%s "+pick(section.TitleSeparator, site.TitleSeparator, "·")+" "+name)
	if strings.Count(template, "%s") != 1 {
		template = "%s"
	}
	m := ResolvedMeta{
		Title:         pick(get("title"), strField(data, "meta_title"), field(section.TitleField), section.Title, field(site.TitleField), site.Title, strField(data, "title"), title),
		TitleTemplate: template, SiteName: name,
		Description:    pick(get("description"), strField(data, "meta_description"), field(section.DescriptionField), section.Description, field(site.DescriptionField), site.Description),
		Robots:         pick(get("robots"), section.Robots, site.Robots, "index, follow"),
		OGImage:        pick(get("image"), get("og_image"), strField(data, "og_image"), field(section.ImageField), section.OGImage, field(site.ImageField), site.OGImage, field("featured_image")),
		OGType:         pick(get("og_type"), section.OGType, site.OGType, "website"),
		TwitterCard:    pick(get("twitter_card"), section.TwitterCard, site.TwitterCard, "summary_large_image"),
		TwitterHandle:  pick(get("twitter_handle"), section.TwitterHandle, site.TwitterHandle),
		Canonical:      pick(get("canonical_url"), get("canonical"), section.CanonicalMode, site.CanonicalMode),
		SitemapEnabled: true, JSONLD: site.JSONLD,
		OGTitle:            pick(get("og_title"), section.OGTitle, site.OGTitle),
		OGDescription:      pick(get("og_description"), section.OGDescription, site.OGDescription),
		OGImageAlt:         pick(get("og_image_alt"), section.OGImageAlt, site.OGImageAlt),
		TwitterTitle:       pick(get("twitter_title"), section.TwitterTitle, site.TwitterTitle),
		TwitterDescription: pick(get("twitter_description"), section.TwitterDescription, site.TwitterDescription),
		TwitterImage:       pick(get("twitter_image"), section.TwitterImage, site.TwitterImage),
		SitemapPriority:    pick(get("sitemap_priority"), section.SitemapPriority, site.SitemapPriority),
		GoogleVerification: site.GoogleVerification,
		BingVerification:   site.BingVerification,
		YandexVerification: site.YandexVerification,
		TrailingSlash:      site.TrailingSlash,
		IdentityType:       site.IdentityType,
		IdentityName:       site.IdentityName,
		IdentityLogo:       site.IdentityLogo,
		Breadcrumbs:        site.Breadcrumbs,

		SitemapChangeFreq: pick(get("sitemap_changefreq"), section.SitemapChangeFreq, site.SitemapChangeFreq),
	}
	if m.Description == "" {
		if term {
			m.Description = truncate(strField(data, "description"), 160)
		} else {
			m.Description = truncate(pick(strField(data, "excerpt"), bard.PlainText(data["content"])), 160)
		}
	}
	if m.Canonical == "current" {
		m.Canonical = ""
	}
	m.OGImageAlt = pick(m.OGImageAlt, m.Title)
	if section.JSONLD != nil {
		m.JSONLD = section.JSONLD
	}
	if obj, ok := item["json_ld"].(map[string]any); ok {
		m.JSONLD = obj
	}
	for _, v := range []*bool{site.SitemapEnabled, section.SitemapEnabled} {
		if v != nil {
			m.SitemapEnabled = *v
		}
	}
	for _, v := range []any{data["sitemap"], data["seo_sitemap"], item["sitemap_enabled"], item["sitemap"]} {
		if enabled, err := strconv.ParseBool(fmt.Sprint(v)); err == nil {
			m.SitemapEnabled = enabled
		}
	}
	if !ValidPriority(m.SitemapPriority) {
		m.SitemapPriority = ""
	}
	if !ValidFrequency(m.SitemapChangeFreq) {
		m.SitemapChangeFreq = ""
	}
	return m
}

func (m ResolvedMeta) Indexable() bool {
	for _, v := range strings.Fields(strings.ReplaceAll(strings.ToLower(m.Robots), ",", " ")) {
		if v == "noindex" || v == "none" {
			return false
		}
	}
	return true
}

func ValidPriority(s string) bool {
	v, err := strconv.ParseFloat(s, 64)
	return s == "" || err == nil && v >= 0 && v <= 1
}

func ValidFrequency(s string) bool {
	switch s {
	case "", "always", "hourly", "daily", "weekly", "monthly", "yearly", "never":
		return true
	}
	return false
}

func absolute(root, ref string) string {
	if u, err := url.Parse(ref); err == nil && u.IsAbs() {
		return ref
	}
	return strings.TrimRight(root, "/") + "/" + strings.TrimLeft(ref, "/")
}

type schema map[string]any

func (s schema) SchemaType() string { return strField(s, "@type") }

func ValidSchema(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case string:
		return x != ""
	case map[string]any:
		if len(x) == 0 {
			return false
		}
		for _, child := range x {
			if !ValidSchema(child) {
				return false
			}
		}
	case []any:
		if len(x) == 0 {
			return false
		}
		for _, child := range x {
			if !ValidSchema(child) {
				return false
			}
		}
	}
	return true
}

func schemas(r *web.Request, m ResolvedMeta) []head.Schema {
	var out []head.Schema
	if m.IdentityType == "Organization" || m.IdentityType == "Person" {
		obj := schema{"name": firstNonEmpty(m.IdentityName, m.SiteName), "@type": m.IdentityType, "url": r.Root()}
		if logo := assets.ResolveRef(r, m.IdentityLogo); logo != "" {
			key := "logo"
			if m.IdentityType == "Person" {
				key = "image"
			}
			obj[key] = absolute(r.Root(), logo)
		}
		out = append(out, obj)
	}
	if m.Breadcrumbs && path.Clean(r.URL.Path) != "/" && m.Title != "" {
		items := []any{map[string]any{"@type": "ListItem", "position": 1, "name": m.SiteName, "item": absolute(r.Root(), "/")}}
		parts := strings.Split(strings.Trim(path.Clean(r.URL.Path), "/"), "/")
		for i, part := range parts {
			label := strings.ReplaceAll(part, "-", " ")
			if i == len(parts)-1 {
				label = m.Title
			}
			items = append(items, map[string]any{"@type": "ListItem", "position": i + 2, "name": label, "item": absolute(r.Root(), m.Path("/"+strings.Join(parts[:i+1], "/")))})
		}
		out = append(out, schema{"@type": "BreadcrumbList", "itemListElement": items})
	}
	if schema(m.JSONLD).SchemaType() != "" && ValidSchema(m.JSONLD) {
		out = append(out, schema(m.JSONLD))
	}
	return out
}

func SiteDefaults(ctx context.Context, site string) models.SEODefaultData {
	return loadDefault(ctx, "site", site)
}

func strField(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	if s, ok := m[key].(string); ok {
		return strings.TrimSpace(s)
	}
	return ""
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func truncate(s string, maxLen int) string {
	s = strings.Join(strings.Fields(s), " ")
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	return strings.TrimSpace(string(runes[:maxLen-1])) + "…"
}

func Validate(d models.SEODefaultData) string {
	switch {
	case d.TitleTemplate != "" && strings.Count(d.TitleTemplate, "%s") != 1:
		return "Include %s exactly once in the title template."
	case !ValidPriority(d.SitemapPriority):
		return "Use a sitemap priority from 0 to 1."
	case !ValidFrequency(d.SitemapChangeFreq):
		return "Choose a valid sitemap frequency."
	case d.JSONLD != nil && (schema(d.JSONLD).SchemaType() == "" || !ValidSchema(d.JSONLD)):
		return "JSON-LD needs a string @type and no empty or null values."
	}
	return ""
}
