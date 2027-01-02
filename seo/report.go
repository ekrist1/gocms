package seo

import (
	"context"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ekrist1/gocms/models"
	"go.laravel.com/db"
	"go.laravel.com/model"
)

type page struct {
	URI     string
	Updated time.Time
	Meta    ResolvedMeta
	Term    bool
	Links   []string
}

// Load defaults once per site for the entire sitemap or audit.
func publicPages(ctx context.Context, site, brand string) ([]page, error) {
	if site == "" {
		site = "default"
	}
	rows, err := model.Query[models.SEODefault]().WhereEq("site", site).Get(ctx)
	if err != nil {
		return nil, err
	}
	defaults := map[string]models.SEODefaultData{}
	for _, row := range rows {
		defaults[row.Handle] = row.Data.V
	}
	q, err := models.PublicEntries(ctx)
	if err != nil {
		return nil, err
	}
	entries, err := q.WhereEq("site", site).WhereNotNull("uri").Latest("updated_at").Get(ctx)
	if err != nil {
		return nil, err
	}
	terms, err := model.Query[models.Term]().WhereEq("site", site).WhereNotNull("uri").OrderBy("uri").Get(ctx)
	if err != nil {
		return nil, err
	}
	var pages []page
	add := func(uri *string, updated time.Time, section, title string, data map[string]any, term bool) {
		if uri == nil || *uri == "" {
			return
		}
		p := page{URI: *uri, Updated: updated, Term: term, Meta: resolve(defaults["site"], defaults[section], brand, data, title, term)}
		if brand != "" {
			collectLinks(data["content"], &p.Links)
		}
		pages = append(pages, p)
	}
	for _, e := range entries {
		data, _ := e.ResolvedData(ctx)
		add(e.URI, e.UpdatedAt, "collections::"+e.Collection, e.Title(), data, false)
	}
	for _, t := range terms {
		add(t.URI, t.UpdatedAt, "taxonomies::"+t.Taxonomy, t.Title(), t.Data.V, true)
	}
	return pages, nil
}

func collectLinks(v any, links *[]string) {
	switch node := v.(type) {
	case []any:
		for _, child := range node {
			collectLinks(child, links)
		}
	case map[string]any:
		if node["type"] == "link" {
			attrs, _ := node["attrs"].(map[string]any)
			if href := strField(attrs, "href"); href != "" {
				*links = append(*links, href)
			}
		}
		for _, key := range []string{"marks", "content"} {
			collectLinks(node[key], links)
		}
	}
}

type Result struct {
	URI, Title, Grade string
	Score             int
	Issues            []string
}
type Report struct {
	model.Model
	ID                   int64
	Site, Grade          string
	Score                int
	Pages                db.JSON[[]Result]
	CreatedAt, UpdatedAt time.Time
}

func (Report) TableName() string { return "cms_seo_reports" }

type Audit struct{ Site, Brand, Root string }

func grade(score int) string {
	switch {
	case score >= 90:
		return "A"
	case score >= 80:
		return "B"
	case score >= 70:
		return "C"
	case score >= 60:
		return "D"
	}
	return "F"
}

func (job Audit) Handle(ctx context.Context) error {
	pages, err := publicPages(ctx, job.Site, firstNonEmpty(job.Brand, "GoCMS"))
	if err != nil {
		return err
	}
	counts := map[string]int{}
	known := map[string]bool{}
	for _, p := range pages {
		known[strings.TrimSuffix(p.URI, "/")] = true
		if p.Meta.Indexable() {
			counts[strings.ToLower(p.Meta.FullTitle())]++
		}
	}
	results := []Result{}
	total := 0
	for _, p := range pages {
		m := p.Meta
		if !m.Indexable() {
			continue
		}
		r := Result{URI: m.Path(p.URI), Title: m.FullTitle(), Score: 100}
		issue := func(msg string, cost int) {
			if !slices.Contains(r.Issues, msg) {
				r.Issues = append(r.Issues, msg)
				r.Score = max(0, r.Score-cost)
			}
		}
		if m.Title == "" {
			issue("Add a title", 25)
		} else if n := utf8.RuneCountInString(r.Title); n < 20 || n > 60 {
			issue("Aim for a title of 20–60 characters", 10)
		}
		if counts[strings.ToLower(r.Title)] > 1 {
			issue("Make the title unique", 20)
		}
		if m.Description == "" {
			issue("Add a description", 25)
		} else if n := utf8.RuneCountInString(m.Description); n < 70 || n > 160 {
			issue("Aim for a description of 70–160 characters", 10)
		}
		if m.OGImage == "" {
			issue("Choose a sharing image", 10)
		}
		if strings.Count(strings.Trim(r.URI, "/"), "/") >= 4 {
			issue("Review URL depth", 5)
		}
		if m.Canonical != "" && absolute(job.Root, m.Canonical) != absolute(job.Root, r.URI) {
			issue("Check the alternate canonical URL", 10)
		}
		base, _ := url.Parse(absolute(job.Root, r.URI))
		if base != nil {
			for _, ref := range p.Links {
				u, err := base.Parse(ref)
				if err == nil && u.Host == base.Host && (u.Scheme == "http" || u.Scheme == "https") && !known[strings.TrimSuffix(u.Path, "/")] {
					issue("Verify link outside public CMS pages · "+u.Path, 10)
				}
			}
		}
		r.Grade = grade(r.Score)
		total += r.Score
		results = append(results, r)
	}
	score := total / max(len(results), 1)
	letter := grade(score)
	if len(results) == 0 {
		letter = "—"
	}
	return model.Create(ctx, &Report{Site: job.Site, Grade: letter, Score: score, Pages: db.NewJSON(results)})
}

type Miss struct {
	model.Model
	ID                   int64
	Site, Path           string
	Hits                 int64
	CreatedAt, UpdatedAt time.Time
}

func (Miss) TableName() string { return "cms_seo_misses" }

// Track only paths, with a bounded number of rows per site. Logging failure
// must never turn a missing page into a server error.
func RecordMiss(ctx context.Context, site, path string) {
	if len(path) > 255 || !strings.HasPrefix(path, "/") || strings.ContainsAny(path, "?#\r\n") {
		return
	}
	q := model.Query[Miss]().WhereEq("site", site)
	if row, err := q.WhereEq("path", path).First(ctx); err == nil {
		_ = model.Increment(ctx, &row, "hits", 1)
		return
	}
	if n, err := model.Query[Miss]().WhereEq("site", site).Count(ctx); err == nil && n < 1000 {
		_ = model.Create(ctx, &Miss{Site: site, Path: path, Hits: 1})
	}
}
