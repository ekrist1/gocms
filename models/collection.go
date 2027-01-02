package models

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// CollectionStructure mirrors Statamic's collection structure configuration.
type CollectionStructure struct {
	Root        bool `json:"root,omitempty" yaml:"root,omitempty"`
	MaxDepth    int  `json:"max_depth,omitempty" yaml:"max_depth,omitempty"`
	ExpectsRoot bool `json:"expects_root,omitempty" yaml:"expects_root,omitempty"`
}

// CollectionSettings mirrors Statamic's collection YAML/JSON settings.
type CollectionSettings struct {
	Routes   map[string]string `json:"routes,omitempty" yaml:"routes,omitempty"`
	Template string            `json:"template,omitempty" yaml:"template,omitempty"`
	Layout   string            `json:"layout,omitempty" yaml:"layout,omitempty"`
	// Access names the rules and groups that may see the entries, or is "" for
	// everyone. See [TidyAccess].
	Access              string               `json:"access,omitempty" yaml:"access,omitempty"`
	Mount               string               `json:"mount,omitempty" yaml:"mount,omitempty"`
	Dated               bool                 `json:"dated,omitempty" yaml:"dated,omitempty"`
	PastDateBehavior    string               `json:"past_date_behavior,omitempty" yaml:"past_date_behavior,omitempty"`
	FutureDateBehavior  string               `json:"future_date_behavior,omitempty" yaml:"future_date_behavior,omitempty"`
	DefaultPublishState bool                 `json:"default_publish_state,omitempty" yaml:"default_publish_state,omitempty"`
	SortDir             string               `json:"sort_dir,omitempty" yaml:"sort_dir,omitempty"`
	SortField           string               `json:"sort_field,omitempty" yaml:"sort_field,omitempty"`
	Taxonomies          []string             `json:"taxonomies,omitempty" yaml:"taxonomies,omitempty"`
	Sites               []string             `json:"sites,omitempty" yaml:"sites,omitempty"`
	Structure           *CollectionStructure `json:"structure,omitempty" yaml:"structure,omitempty"`
	Revisions           bool                 `json:"revisions,omitempty" yaml:"revisions,omitempty"`
	SearchIndex         string               `json:"search_index,omitempty" yaml:"search_index,omitempty"`
	Inject              map[string]any       `json:"inject,omitempty" yaml:"inject,omitempty"`
}

// Collection represents a Statamic collection stored in the collections table.
type Collection struct {
	model.Model

	ID        int64                       `json:"id"`
	Handle    string                      `json:"handle"`
	Title     string                      `json:"title"`
	Settings  db.JSON[CollectionSettings] `json:"settings"`
	CreatedAt time.Time                   `json:"created_at"`
	UpdatedAt time.Time                   `json:"updated_at"`
}

func (Collection) TableName() string { return "collections" }

// RoutePattern returns the route template for site (e.g. "/blog/{slug}").
func (c Collection) RoutePattern(site string) string {
	if c.Settings.V.Routes == nil {
		return ""
	}
	if r, ok := c.Settings.V.Routes[site]; ok {
		return r
	}
	if r, ok := c.Settings.V.Routes["default"]; ok && r != "" {
		return r
	}
	return ""
}

// Entry represents a Statamic entry stored in the entries table.
// Custom blueprint fields live in Data (JSONB) without manipulation.
type Entry struct {
	model.Model

	ID         string     `json:"id" db:",uuid"`
	Site       string     `json:"site"`
	Version    int64      `json:"version"`
	OriginID   *string    `json:"origin_id"`
	Published  bool       `json:"published"`
	Status     string     `json:"status"`
	Slug       string     `json:"slug"`
	URI        *string    `json:"uri"`
	Date       *time.Time `json:"date"`
	Order      *int64     `json:"order"`
	Collection string     `json:"collection"`
	Blueprint  string     `json:"blueprint"`
	// Access names rules and groups, or is [Public], or "" to follow the
	// collection. See [TidyAccess].
	Access    string                  `json:"access"`
	Data      db.JSON[map[string]any] `json:"data"`
	CreatedAt time.Time               `json:"created_at"`
	UpdatedAt time.Time               `json:"updated_at"`
}

func (Entry) TableName() string { return "entries" }

// Title returns the entry's title from Data["title"], falling back to Slug.
func (e Entry) Title() string {
	if e.Data.V != nil {
		if t, ok := e.Data.V["title"].(string); ok && t != "" {
			return t
		}
	}
	return e.Slug
}

// Field returns the value for key in Data, or nil if absent.
func (e Entry) Field(key string) any {
	if e.Data.V == nil {
		return nil
	}
	return e.Data.V[key]
}

// StringField returns a string field value from Data.
func (e Entry) StringField(key string) string {
	if v, ok := e.Field(key).(string); ok {
		return v
	}
	return ""
}

// ComputeStatus calculates Statamic's status ("published", "draft", "scheduled", "expired")
// from Published, Date, and collection date behavior.
func (e Entry) ComputeStatus(col *Collection, now time.Time) string {
	if !e.Published {
		return "draft"
	}
	if col != nil && col.Settings.V.Dated && e.Date != nil {
		if e.Date.After(now) && col.Settings.V.FutureDateBehavior == "private" {
			return "scheduled"
		}
		if e.Date.Before(now) && col.Settings.V.PastDateBehavior == "private" {
			return "expired"
		}
	}
	return "published"
}

// ComputeURI expands the collection's route pattern (e.g., "/blog/{year}/{month}/{slug}" or "/{slug}")
// into a normalized leading-slash URI.
func (e Entry) ComputeURI(col *Collection) *string {
	if col == nil {
		return e.URI
	}
	return e.computeURI(col, "", 1, col.Settings.V.Structure.HasRoot() && (e.Order != nil && *e.Order == 1 || e.Order == nil && e.Slug == "home"))
}

func (e Entry) computeURI(col *Collection, parent string, depth int, root bool) *string {
	pattern := col.RoutePattern(e.Site)
	if pattern == "" {
		return nil
	}
	if pattern == "/" && (e.Slug == "home" || e.Slug == "") {
		root := "/"
		return &root
	}

	repl := map[string]string{
		"{slug}":       e.Slug,
		"{id}":         e.ID,
		"{collection}": e.Collection,
		"{mount}":      strings.Trim(col.Settings.V.Mount, "/"),
	}
	if col.Settings.V.Structure != nil {
		repl["{parent_uri}"] = strings.Trim(parent, "/")
		repl["{depth}"] = fmt.Sprint(depth)
		if root {
			repl["{slug}"] = ""
		}
	}
	if e.Date != nil {
		repl["{year}"] = fmt.Sprintf("%04d", e.Date.Year())
		repl["{month}"] = fmt.Sprintf("%02d", int(e.Date.Month()))
		repl["{day}"] = fmt.Sprintf("%02d", e.Date.Day())
	}
	uri := routeVariable.ReplaceAllStringFunc(pattern, func(token string) string {
		key := strings.Trim(token, "{} \t")
		if value, ok := repl["{"+key+"}"]; ok {
			return value
		}
		switch value := e.Field(key).(type) {
		case string, float64, int, int64, bool:
			return fmt.Sprint(value)
		}
		return ""
	})
	// Collapse duplicate slashes
	for strings.Contains(uri, "//") {
		uri = strings.ReplaceAll(uri, "//", "/")
	}
	if !strings.HasPrefix(uri, "/") {
		uri = "/" + uri
	}
	if len(uri) > 1 {
		uri = strings.TrimRight(uri, "/")
	}
	return &uri
}

// ResolvedData merges origin entry data underneath localized entry data,
// mirroring Statamic's multi-site origin inheritance.
func (e Entry) ResolvedData(ctx context.Context) (map[string]any, error) {
	return e.ResolveOrigins(ctx, func(ctx context.Context, id string) (Entry, error) { return model.Find[Entry](ctx, id) })
}

// ResolveOrigins accepts a request or batch loader to share translations.
func (e Entry) ResolveOrigins(ctx context.Context, load func(context.Context, string) (Entry, error)) (map[string]any, error) {
	merged := map[string]any{}
	seen := map[string]bool{}
	for {
		if seen[e.ID] || len(seen) >= 64 {
			return nil, fmt.Errorf("%w: cyclic or too deep at %s", ErrOrigin, e.ID)
		}
		seen[e.ID] = true
		for k, v := range e.Data.V {
			if _, exists := merged[k]; !exists {
				merged[k] = v
			}
		}
		if e.OriginID == nil || *e.OriginID == "" {
			break
		}
		origin, err := load(ctx, *e.OriginID)
		if db.IsNotFound(err) {
			break
		}
		if err != nil {
			return nil, err
		}
		if origin.Collection != e.Collection {
			return nil, ErrOrigin
		}
		e = origin
	}
	return merged, nil
}

// TreeNode mirrors Statamic's structure/navigation tree node JSON shape.
type TreeNode struct {
	ID       string         `json:"id,omitempty" yaml:"id,omitempty"`
	Entry    string         `json:"entry,omitempty" yaml:"entry,omitempty"`
	Title    string         `json:"title,omitempty" yaml:"title,omitempty"`
	URL      string         `json:"url,omitempty" yaml:"url,omitempty"`
	Data     map[string]any `json:"data,omitempty" yaml:"data,omitempty"`
	Children []TreeNode     `json:"children,omitempty" yaml:"children,omitempty"`
}

// Tree stores ordered hierarchical trees for structured collections and navigations.
type Tree struct {
	model.Model

	ID        int64                   `json:"id"`
	Handle    string                  `json:"handle"`
	Type      string                  `json:"type"` // "collection" or "navigation"
	Site      string                  `json:"site"`
	Tree      db.JSON[[]TreeNode]     `json:"tree"`
	Settings  db.JSON[map[string]any] `json:"settings"`
	CreatedAt time.Time               `json:"created_at"`
	UpdatedAt time.Time               `json:"updated_at"`
}

func (Tree) TableName() string { return "trees" }
