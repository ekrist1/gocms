package seo

import (
	"context"
	"encoding/xml"
	"fmt"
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

// ResolveForEntry builds SEO metadata by cascading:
// 1. Entry data fields (`seo` nested map OR `seo_title`, `seo_description`, `seo_robots`, `seo_canonical`, `seo_og_image`)
// 2. Collection SEO defaults (`collections::<handle>`)
// 3. Site SEO defaults (`site`)
// 4. Smart fallbacks from Entry Title and Bard/excerpt text.
func ResolveForEntry(ctx context.Context, entry *models.Entry, siteName string) ResolvedMeta {
	siteDef := loadDefault(ctx, "site", entry.Site)
	colDef := loadDefault(ctx, "collections::"+entry.Collection, entry.Site)

	meta := mergeDefaults(siteDef, colDef, siteName)
	data := entry.Data.V

	// Support both Statamic SEO Pro nested `seo` map and flat `seo_*` / `meta_*` fields.
	applyItemSEO(&meta, data, entry.Title())

	// Fallback description from excerpt or Bard content.
	if meta.Description == "" {
		if excerpt := strField(data, "excerpt"); excerpt != "" {
			meta.Description = truncate(excerpt, 160)
		} else if content, ok := data["content"]; ok {
			meta.Description = truncate(bard.PlainText(content), 160)
		}
	}

	if !entry.Published {
		meta.Robots = "noindex, nofollow"
	}

	return meta
}

// ResolveForTerm builds SEO metadata for a taxonomy term.
func ResolveForTerm(ctx context.Context, term *models.Term, siteName string) ResolvedMeta {
	siteDef := loadDefault(ctx, "site", term.Site)
	taxDef := loadDefault(ctx, "taxonomies::"+term.Taxonomy, term.Site)
	meta := mergeDefaults(siteDef, taxDef, siteName)
	applyItemSEO(&meta, term.Data.V, term.Title())
	if meta.Description == "" {
		if desc := strField(term.Data.V, "description"); desc != "" {
			meta.Description = truncate(desc, 160)
		}
	}
	return meta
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
	} else {
		h.Canonical = head.CurrentURL()
	}
	if image := assets.ResolveRef(r, m.OGImage); image != "" {
		h.Images = []head.Image{{URL: image, Alt: m.OGImageAlt}}
	}
	if m.TwitterHandle != "" {
		h.Meta = map[string]string{"twitter:site": m.TwitterHandle}
	}
	head.Merge(r, h)
}

type sitemapURLSet struct {
	XMLName xml.Name     `xml:"urlset"`
	Xmlns   string       `xml:"xmlns,attr"`
	URLs    []sitemapURL `xml:"url"`
}

type sitemapURL struct {
	Loc        string `xml:"loc"`
	LastMod    string `xml:"lastmod,omitempty"`
	ChangeFreq string `xml:"changefreq,omitempty"`
	Priority   string `xml:"priority,omitempty"`
}

// BuildSitemapXML generates a standard XML sitemap for all published entries and terms
// that have not opted out of the sitemap.
func BuildSitemapXML(ctx context.Context, rootURL, site string) ([]byte, error) {
	rootURL = strings.TrimRight(rootURL, "/")
	siteDef := loadDefault(ctx, "site", site)
	defaultFreq := siteDef.SitemapChangeFreq
	if defaultFreq == "" {
		defaultFreq = "weekly"
	}
	defaultPriority := siteDef.SitemapPriority
	if defaultPriority == "" {
		defaultPriority = "0.5"
	}

	public, err := models.PublicEntries(ctx)
	if err != nil {
		return nil, err
	}
	entries, err := public.
		WhereNotNull("uri").
		Latest("updated_at").
		Get(ctx)
	if err != nil {
		return nil, err
	}

	set := sitemapURLSet{Xmlns: "http://www.sitemaps.org/schemas/sitemap/0.9"}
	for _, e := range entries {
		if e.URI == nil || *e.URI == "" {
			continue
		}
		if e.Data.V != nil {
			if enabled, ok := e.Data.V["sitemap"].(bool); ok && !enabled {
				continue
			}
			if seoMap, ok := e.Data.V["seo"].(map[string]any); ok {
				if enabled, ok := seoMap["sitemap"].(bool); ok && !enabled {
					continue
				}
			}
		}
		priority := defaultPriority
		if *e.URI == "/" {
			priority = "1.0"
		}
		set.URLs = append(set.URLs, sitemapURL{
			Loc:        rootURL + *e.URI,
			LastMod:    e.UpdatedAt.UTC().Format(time.RFC3339),
			ChangeFreq: defaultFreq,
			Priority:   priority,
		})
	}

	terms, err := model.Query[models.Term]().WhereNotNull("uri").Get(ctx)
	if err == nil {
		for _, t := range terms {
			if t.URI == nil || *t.URI == "" {
				continue
			}
			set.URLs = append(set.URLs, sitemapURL{
				Loc:        rootURL + *t.URI,
				LastMod:    t.UpdatedAt.UTC().Format(time.RFC3339),
				ChangeFreq: defaultFreq,
				Priority:   "0.4",
			})
		}
	}

	body, err := xml.MarshalIndent(set, "", "  ")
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

func mergeDefaults(siteDef, sectionDef models.SEODefaultData, fallbackSiteName string) ResolvedMeta {
	siteName := firstNonEmpty(sectionDef.SiteName, siteDef.SiteName, fallbackSiteName, "GoCMS")
	sep := firstNonEmpty(sectionDef.TitleSeparator, siteDef.TitleSeparator, "·")
	tpl := firstNonEmpty(sectionDef.TitleTemplate, siteDef.TitleTemplate, "%s "+sep+" "+siteName)
	return ResolvedMeta{
		TitleTemplate: tpl,
		Description:   firstNonEmpty(sectionDef.Description, siteDef.Description),
		Robots:        firstNonEmpty(sectionDef.Robots, siteDef.Robots, "index, follow"),
		OGType:        firstNonEmpty(sectionDef.OGType, siteDef.OGType, "website"),
		OGImage:       firstNonEmpty(sectionDef.OGImage, siteDef.OGImage),
		SiteName:      siteName,
		TwitterCard:   firstNonEmpty(sectionDef.TwitterCard, siteDef.TwitterCard, "summary_large_image"),
		TwitterHandle: firstNonEmpty(sectionDef.TwitterHandle, siteDef.TwitterHandle),
	}
}

func applyItemSEO(meta *ResolvedMeta, data map[string]any, fallbackTitle string) {
	seoMap, _ := data["seo"].(map[string]any)

	title := firstNonEmpty(
		strField(seoMap, "title"),
		strField(data, "seo_title"),
		strField(data, "meta_title"),
		fallbackTitle,
	)
	if title != "" {
		meta.Title = title
	}
	if desc := firstNonEmpty(strField(seoMap, "description"), strField(data, "seo_description"), strField(data, "meta_description")); desc != "" {
		meta.Description = desc
	}
	if robots := firstNonEmpty(strField(seoMap, "robots"), strField(data, "seo_robots")); robots != "" {
		meta.Robots = robots
	}
	if canonical := firstNonEmpty(strField(seoMap, "canonical_url"), strField(seoMap, "canonical"), strField(data, "seo_canonical")); canonical != "" {
		meta.Canonical = canonical
	}
	if img := firstNonEmpty(strField(seoMap, "image"), strField(data, "seo_og_image"), strField(data, "og_image"), strField(data, "featured_image")); img != "" {
		meta.OGImage = img
		meta.OGImageAlt = meta.Title
	}
	if ogType := firstNonEmpty(strField(seoMap, "og_type"), strField(data, "seo_og_type")); ogType != "" {
		meta.OGType = ogType
	}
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
