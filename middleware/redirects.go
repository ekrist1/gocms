package middleware

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/models"
	"github.com/ekrist1/gocms/redirects"
	"github.com/ekrist1/gocms/sites"
)

// Redirects checks incoming GET/HEAD requests against cms_redirects and
// executes exact, wildcard, or regex redirects (301/302/307/308) or 410 Gone.
type Redirects struct {
	Site    string
	mu      sync.Mutex
	expires time.Time

	index *matcher
	// SkipPrefixes are URL prefixes (such as the Control Panel or API) bypassed by redirects.
	SkipPrefixes []string
}

func (m *Redirects) Handle(r *web.Request, next web.Next) *web.Response {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return next(r)
	}

	reqPath := normalizePath(r.URL.Path)
	for _, skip := range m.SkipPrefixes {
		if skip != "" && (reqPath == skip || strings.HasPrefix(reqPath, skip+"/")) {
			return next(r)
		}
	}

	if rule, dest, matched := m.load(r).match(reqPath, sites.Current(r, m.Site)); matched {
		recordHit(r, &rule)
		status := int(rule.Type)
		if status == http.StatusGone {
			return web.Text("Gone").WithStatus(http.StatusGone)
		}
		if status != http.StatusMovedPermanently &&
			status != http.StatusFound &&
			status != http.StatusTemporaryRedirect &&
			status != http.StatusPermanentRedirect {
			status = http.StatusMovedPermanently
		}
		if r.URL.RawQuery != "" && !strings.Contains(dest, "?") {
			dest += "?" + r.URL.RawQuery
		}
		return web.Redirect(dest).WithStatus(status)
	}

	return next(r)
}

type compiled struct {
	rule    models.Redirect
	order   int
	pattern *regexp.Regexp
}

type matcher struct {
	exact    map[string][]compiled
	patterns []compiled
}

func (m *Redirects) Invalidate() {
	m.mu.Lock()
	m.expires = time.Time{}
	m.mu.Unlock()
}

func (m *Redirects) load(ctx context.Context) *matcher {
	m.mu.Lock()
	defer m.mu.Unlock()
	if time.Now().Before(m.expires) {
		return m.index
	}
	rows, err := model.Query[models.Redirect]().WhereEq("enabled", true).OrderBy("created_at").OrderBy("id").Get(ctx)
	if err != nil {
		return nil
	}
	m.index = compile(rows)

	m.expires = time.Now().Add(5 * time.Second)
	return m.index
}

func compile(rows []models.Redirect) *matcher {
	m := &matcher{exact: map[string][]compiled{}}
	for i, r := range rows {
		c := compiled{rule: r, order: i}
		pattern := r.Source
		switch r.MatchType {
		case "regex":
		case "wildcard":
			pattern = "^" + strings.ReplaceAll(regexp.QuoteMeta(normalizePath(pattern)), `\*`, "(.*)") + "$"
		default:
			if !redirects.SafeDestination(r.Destination) {
				continue
			}
			key := strings.ToLower(normalizePath(pattern))
			m.exact[key] = append(m.exact[key], c)
			continue
		}
		if re, err := regexp.Compile(pattern); err == nil {
			c.pattern = re
			m.patterns = append(m.patterns, c)
		}
	}
	return m
}

func (c compiled) applies(site string) bool {
	return c.rule.Site == nil || *c.rule.Site == "" || *c.rule.Site == site
}

func (m *matcher) match(path, site string) (models.Redirect, string, bool) {
	if m != nil {
		var exact *compiled
		matches := m.exact[strings.ToLower(path)]
		for i := range matches {
			c := &matches[i]
			if c.applies(site) {
				exact = c
				break
			}
		}
		for _, c := range m.patterns {
			if exact != nil && c.order > exact.order {
				break
			}
			if c.applies(site) && c.pattern.MatchString(path) {
				dest := c.pattern.ReplaceAllString(path, c.rule.Destination)
				if redirects.SafeDestination(dest) {
					return c.rule, dest, true
				}
			}
		}
		if exact != nil {
			return exact.rule, exact.rule.Destination, true
		}
	}
	return models.Redirect{}, "", false
}

func recordHit(ctx context.Context, rule *models.Redirect) {
	_, _ = db.Table("cms_redirects").WhereEq("id", rule.ID).Update(ctx, db.Values{"hits": db.Raw("hits + 1"), "last_hit_at": time.Now().UTC()})
}

func normalizePath(p string) string {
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
