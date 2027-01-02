package seo

import (
	"context"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/ekrist1/gocms/models"
)

type page struct {
	URI     string
	Updated time.Time
	Meta    ResolvedMeta
	Term    bool
	Links   []string
}

// Load defaults once per site for the entire sitemap or audit.
func walkPages(ctx context.Context, site, brand string, visit func(page)) error {
	if site == "" {
		site = "default"
	}
	rows, err := model.Query[models.SEODefault]().WhereEq("site", site).Get(ctx)
	if err != nil {
		return err
	}
	defaults := map[string]models.SEODefaultData{}
	for _, row := range rows {
		defaults[row.Handle] = row.Data.V
	}
	q, err := models.PublicEntries(ctx)
	if err != nil {
		return err
	}
	add := func(uri *string, updated time.Time, section, title string, data map[string]any, term bool) {
		if uri == nil || *uri == "" {
			return
		}
		p := page{URI: *uri, Updated: updated, Term: term, Meta: resolve(defaults["site"], defaults[section], brand, data, title, term)}
		if brand != "" {
			collectLinks(data["content"], &p.Links)
		}
		visit(p)
	}
	for entries, err := range q.WhereEq("site", site).WhereNotNull("uri").ChunkByID(ctx, 200) {
		if err != nil {
			return err
		}
		origins := map[string]models.Entry{}
		for _, e := range entries {
			data, err := e.ResolveOrigins(ctx, func(ctx context.Context, id string) (models.Entry, error) {
				if origin, ok := origins[id]; ok {
					return origin, nil
				}
				origin, err := model.Find[models.Entry](ctx, id)
				if err == nil {
					origins[id] = origin
				}
				return origin, err
			})
			if err != nil {
				return err
			}
			add(e.URI, e.UpdatedAt, "collections::"+e.Collection, e.Title(), data, false)
		}
	}
	for terms, err := range model.Query[models.Term]().WhereEq("site", site).WhereNotNull("uri").ChunkByID(ctx, 200) {
		if err != nil {
			return err
		}
		for _, t := range terms {
			add(t.URI, t.UpdatedAt, "taxonomies::"+t.Taxonomy, t.Title(), t.Data.V, true)
		}
	}
	return nil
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

func (r *Result) deduct(msg string, cost int) {
	if !slices.Contains(r.Issues, msg) {
		r.Issues = append(r.Issues, msg)
		r.Score = max(0, r.Score-cost)
	}
}

type Report struct {
	model.Model
	ID                   int64
	Site, Grade          string
	Score                int
	PageCount            int
	CreatedAt, UpdatedAt time.Time
}

func (Report) TableName() string { return "cms_seo_reports" }

type ReportPage struct {
	model.Model
	ID, ReportID int64
	Result       db.JSON[Result]
}

func (ReportPage) TableName() string { return "cms_seo_pages" }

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
	// Only title counts and paths need a site-wide view. Score local checks
	// immediately so rich content and resolved metadata die with the batch.
	counts := map[string]int{}
	known := map[string]bool{}
	type pending struct {
		Result
		links []string
	}
	var results []pending
	err := walkPages(ctx, job.Site, firstNonEmpty(job.Brand, "GoCMS"), func(p page) {
		known[strings.TrimSuffix(p.URI, "/")] = true
		m := p.Meta
		if !m.Indexable() {
			return
		}
		counts[strings.ToLower(m.FullTitle())]++
		r := Result{URI: m.Path(p.URI), Title: m.FullTitle(), Score: 100}
		issue := r.deduct
		if m.Title == "" {
			issue("Add a title", 25)
		} else if n := utf8.RuneCountInString(r.Title); n < 20 || n > 60 {
			issue("Aim for a title of 20–60 characters", 10)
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
		results = append(results, pending{r, p.Links})
	})
	if err != nil {
		return err
	}
	total := 0
	for i := range results {
		r := &results[i]
		issue := r.deduct
		if counts[strings.ToLower(r.Title)] > 1 {
			issue("Make the title unique", 20)
		}
		base, _ := url.Parse(absolute(job.Root, r.URI))
		if base != nil {
			for _, ref := range r.links {
				u, err := base.Parse(ref)
				if err == nil && u.Host == base.Host && (u.Scheme == "http" || u.Scheme == "https") && !known[strings.TrimSuffix(u.Path, "/")] {
					issue("Verify link outside public CMS pages · "+u.Path, 10)
				}
			}
		}
		r.Grade = grade(r.Score)
		total += r.Score
		r.links = nil
	}
	score := total / max(len(results), 1)
	letter := grade(score)
	if len(results) == 0 {
		letter = "—"
	}
	return db.Transaction(ctx, func(tx context.Context) error {
		report := Report{Site: job.Site, Grade: letter, Score: score, PageCount: len(results)}
		if err := model.Create(tx, &report); err != nil {
			return err
		}
		for batch := range slices.Chunk(results, 200) {
			rows := make([]db.Values, 0, len(batch))
			for _, result := range batch {
				rows = append(rows, db.Values{"report_id": report.ID, "result": db.NewJSON(result.Result)})
			}
			if err := db.Table("cms_seo_pages").Insert(tx, rows...); err != nil {
				return err
			}
		}
		stale := db.Table("cms_seo_reports").WhereEq("site", job.Site).OrderByDesc("id").Offset(20).Limit(100).Select("id")
		if _, err := db.Table("cms_seo_pages").WhereIn("report_id", stale).Delete(tx); err != nil {
			return err
		}
		_, err := db.Table("cms_seo_reports").WhereIn("id", stale).Delete(tx)
		return err
	})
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
