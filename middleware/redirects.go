package middleware

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/models"
)

// Redirects checks incoming GET/HEAD requests against cms_redirects and
// executes exact, wildcard, or regex redirects (301/302/307/308) or 410 Gone.
type Redirects struct {
	Site string
	// SkipPrefixes are URL prefixes (such as the Control Panel or API) bypassed by redirects.
	SkipPrefixes []string
}

func (m Redirects) Handle(r *web.Request, next web.Next) *web.Response {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return next(r)
	}

	reqPath := normalizePath(r.URL.Path)
	for _, skip := range m.SkipPrefixes {
		if skip != "" && (reqPath == skip || strings.HasPrefix(reqPath, skip+"/")) {
			return next(r)
		}
	}

	rules, err := model.Query[models.Redirect]().
		WhereEq("enabled", true).
		OrderBy("id").
		Get(r)
	if err != nil || len(rules) == 0 {
		return next(r)
	}

	for i := range rules {
		rule := rules[i]
		if rule.Site != nil && *rule.Site != "" && m.Site != "" && *rule.Site != m.Site {
			continue
		}
		if dest, matched := matchRedirect(reqPath, rule); matched {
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
	}

	return next(r)
}

func matchRedirect(reqPath string, rule models.Redirect) (string, bool) {
	source := normalizePath(rule.Source)
	switch rule.MatchType {
	case "regex":
		re, err := regexp.Compile(rule.Source)
		if err != nil {
			return "", false
		}
		if re.MatchString(reqPath) {
			return re.ReplaceAllString(reqPath, rule.Destination), true
		}
		return "", false
	case "wildcard":
		// Convert wildcard * to capture group (.*) and expand $1, $2... in destination.
		parts := strings.Split(source, "*")
		for i, p := range parts {
			parts[i] = regexp.QuoteMeta(p)
		}
		pattern := "^" + strings.Join(parts, "(.*)") + "$"
		re, err := regexp.Compile(pattern)
		if err != nil {
			return "", false
		}
		if re.MatchString(reqPath) {
			return re.ReplaceAllString(reqPath, rule.Destination), true
		}
		return "", false
	default: // "exact"
		if strings.EqualFold(reqPath, source) {
			return rule.Destination, true
		}
		return "", false
	}
}

func recordHit(ctx context.Context, rule *models.Redirect) {
	now := time.Now().UTC()
	_ = model.Update(ctx, rule, db.Values{
		"hits":        rule.Hits + 1,
		"last_hit_at": &now,
	})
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
