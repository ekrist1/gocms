package api

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/str"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/models"
	"github.com/ekrist1/gocms/sites"
)

// Envelope wraps single resources in Statamic's standard {"data": ...} envelope.
func Envelope(data any) *web.Response {
	return web.JSON(map[string]any{"data": data})
}

// CreatedEnvelope returns 201 Created wrapped in {"data": ...}.
func CreatedEnvelope(data any) *web.Response {
	return web.Created(map[string]any{"data": data})
}

// ErrorJSON returns a clean JSON error response with status.
func ErrorJSON(status int, message string, details ...any) *web.Response {
	body := map[string]any{"message": message}
	if len(details) > 0 && details[0] != nil {
		body["errors"] = details[0]
	}
	return web.JSON(body).WithStatus(status)
}

// tokenUser finds the user whose token came with the request.
func tokenUser(r *web.Request) (*models.User, error) {
	return models.UserByToken(r, r.BearerToken())
}

// readsAll reports whether the request may see drafts and protected content, as
// in the Control Panel. A token alone isn't enough.
func readsAll(r *web.Request) (bool, error) {
	user := auth.User[models.User](r)
	if user == nil {
		return false, nil
	}
	return user.HasPermission(r, "access cp")
}

func querySite(r *web.Request, defaultSite string) string {
	if s := strings.TrimSpace(r.URL.Query().Get("site")); s != "" {
		return s
	}
	if defaultSite != "" {
		return sites.Current(r, defaultSite)
	}
	return "default"
}

func queryLimit(r *web.Request, fallback int) int {
	raw := strings.TrimSpace(r.URL.Query().Get("limit"))
	if raw == "" {
		raw = strings.TrimSpace(r.URL.Query().Get("per_page"))
	}
	if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 200 {
		return n
	}
	return fallback
}

// applySort parses Statamic-style sort syntax (`sort=-date,title` or `sort=slug:desc`).
func applySort[T any](q *model.Builder[T], sortParam string, allowed map[string]string, defaultCol string, defaultDesc bool) *model.Builder[T] {
	sortParam = strings.TrimSpace(sortParam)
	if sortParam == "" {
		if defaultCol != "" {
			if defaultDesc {
				return q.OrderByDesc(defaultCol)
			}
			return q.OrderBy(defaultCol)
		}
		return q
	}
	for _, part := range strings.Split(sortParam, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		desc := false
		if strings.HasPrefix(part, "-") {
			desc = true
			part = strings.TrimPrefix(part, "-")
		} else if field, dir, ok := strings.Cut(part, ":"); ok {
			part = field
			desc = strings.EqualFold(dir, "desc")
		}
		col, ok := allowed[part]
		if !ok {
			// Support sorting on custom JSON data fields using Laravel Go's arrow syntax!
			if isSafeFieldKey(part) {
				col = "data->" + part
			} else {
				continue
			}
		}
		if desc {
			q = q.OrderByDesc(col)
		} else {
			q = q.OrderBy(col)
		}
	}
	return q
}

// applyEntryFilters parses Statamic Content API query filters:
// `?filter[slug]=hello`, `?filter[title:contains]=go`, `?filter[featured:is]=true`, `?filter[status]=published`.
func applyEntryFilters(q *model.Builder[models.Entry], r *web.Request) *model.Builder[models.Entry] {
	directCols := map[string]bool{
		"id": true, "site": true, "slug": true, "uri": true, "date": true,
		"status": true, "blueprint": true, "published": true, "collection": true,
	}
	for key, vals := range r.URL.Query() {
		if !strings.HasPrefix(key, "filter[") || !strings.HasSuffix(key, "]") || len(vals) == 0 {
			continue
		}
		expr := key[len("filter[") : len(key)-1]
		field, op, hasOp := strings.Cut(expr, ":")
		if !hasOp {
			op = "is"
		}
		val := vals[0]

		col := field
		if !directCols[field] {
			if !isSafeFieldKey(field) {
				continue
			}
			col = "data->" + field
		}

		switch strings.ToLower(op) {
		case "is", "equals", "eq":
			if field == "published" {
				b := val == "true" || val == "1"
				q = q.WhereEq("published", b)
			} else {
				q = q.WhereEq(col, val)
			}
		case "isnt", "not", "ne":
			q = q.WhereNe(col, val)
		case "contains":
			q = q.WhereLike(col, "%"+val+"%", false)
		case "starts_with":
			q = q.WhereLike(col, val+"%", false)
		case "ends_with":
			q = q.WhereLike(col, "%"+val, false)
		case "gt":
			q = q.WhereGt(col, val)
		case "gte":
			q = q.Where(col, ">=", val)
		case "lt":
			q = q.WhereLt(col, val)
		case "lte":
			q = q.Where(col, "<=", val)
		case "in":
			items := strings.Split(val, ",")
			q = q.WhereIn(col, items)
		}
	}
	return q
}

// serializeEntry formats a models.Entry in Statamic's Content API shape, merging
// top-level metadata with custom blueprint Data fields so Statamic consumers
// work with zero data structure manipulation.
func serializeEntry(e models.Entry, fields []string) map[string]any {
	out := map[string]any{
		"version":    e.Version,
		"id":         e.ID,
		"site":       e.Site,
		"origin_id":  e.OriginID,
		"published":  e.Published,
		"status":     e.Status,
		"slug":       e.Slug,
		"uri":        e.URI,
		"date":       e.Date,
		"order":      e.Order,
		"collection": e.Collection,
		"blueprint":  e.Blueprint,
		"access":     e.Access,
		"data":       e.Data.V,
		"created_at": e.CreatedAt,
		"updated_at": e.UpdatedAt,
	}
	// Flatten top-level title convenience key if present in data (Statamic API shape)
	if e.Data.V != nil {
		if t, ok := e.Data.V["title"]; ok {
			out["title"] = t
		}
	}
	if len(fields) == 0 {
		return out
	}
	filtered := map[string]any{"id": e.ID}
	for _, f := range fields {
		if v, ok := out[f]; ok {
			filtered[f] = v
		} else if e.Data.V != nil {
			if v, ok := e.Data.V[f]; ok {
				filtered[f] = v
			}
		}
	}
	return filtered
}

func queryFields(r *web.Request) []string {
	raw := strings.TrimSpace(r.URL.Query().Get("fields"))
	if raw == "" {
		return nil
	}
	var out []string
	for _, f := range strings.Split(raw, ",") {
		if f = strings.TrimSpace(f); f != "" {
			out = append(out, f)
		}
	}
	return out
}

func isSafeFieldKey(k string) bool {
	if k == "" || len(k) > 64 {
		return false
	}
	for _, r := range k {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-') {
			return false
		}
	}
	return true
}

func slugify(s string) string {
	s = strings.ToLower(str.ASCII(strings.TrimSpace(s)))
	var sb strings.Builder
	prevDash := false
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			sb.WriteRune(r)
			prevDash = false
		} else if !prevDash && sb.Len() > 0 {
			sb.WriteByte('-')
			prevDash = true
		}
	}
	return strings.Trim(sb.String(), "-")
}

func ensureHandle(handle, fallbackTitle string) string {
	h := strings.TrimSpace(handle)
	if h == "" {
		h = strings.ReplaceAll(slugify(fallbackTitle), "-", "_")
	}
	return strings.ToLower(h)
}

func isNotFound(err error) bool {
	return db.IsNotFound(err)
}

func uniqueStrings(in []string) []string {
	if in == nil {
		return []string{}
	}
	cp := slices.Clone(in)
	slices.Sort(cp)
	return slices.Compact(cp)
}

func parseTimeOptional(s *string) (*time.Time, error) {
	if s == nil || strings.TrimSpace(*s) == "" {
		return nil, nil
	}
	raw := strings.TrimSpace(*s)
	for _, layout := range []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02 15:04", "2006-01-02"} {
		if parsed, err := time.Parse(layout, raw); err == nil {
			return &parsed, nil
		}
	}
	return nil, fmt.Errorf("invalid date format %q", raw)
}
