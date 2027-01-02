package models

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

var routeVariable = regexp.MustCompile(`\{\{\s*([a-zA-Z0-9_-]+)\s*\}\}|\{([a-zA-Z0-9_-]+)\}`)
var ErrRouteConflict = errors.New("a generated URL is already used by another entry")
var ErrInvalidRoute = errors.New("use a local URL pattern such as /articles/{slug} with valid placeholders")

func ValidRoute(pattern string) bool {
	if pattern == "" {
		return true
	}
	path := routeVariable.ReplaceAllString(pattern, "value")
	return strings.HasPrefix(path, "/") && !strings.Contains(path, "//") && !strings.ContainsAny(path, "{}?#\\ \r\n\t") && !strings.Contains(path+"/", "/../") && !strings.Contains(path+"/", "/./")
}

// UpdateCollection rebuilds affected URLs atomically. Other sites' overrides
// and explicit API URLs on unchanged routes are left alone.
func UpdateCollection(ctx context.Context, col *Collection, title string, settings CollectionSettings) error {
	if settings.Structure != nil && settings.Structure.MaxDepth < 0 {
		return fmt.Errorf("%w: maximum depth cannot be negative", ErrStructure)
	}
	for _, route := range settings.Routes {
		if !ValidRoute(route) {
			return ErrInvalidRoute
		}
	}
	next := *col
	next.Settings = db.NewJSON(settings)
	next.Title = title
	err := db.Transaction(ctx, func(tx context.Context) error {
		current, err := lockedCollection(tx, col.Handle)
		if err != nil {
			return err
		}
		if settings.Structure != nil {
			sites, err := model.Query[Entry]().WhereEq("collection", col.Handle).Distinct().Pluck[string](tx, "site")
			if err != nil {
				return err
			}
			for _, site := range sites {
				reroute := current.RoutePattern(site) != next.RoutePattern(site) || current.Settings.V.Mount != settings.Mount || current.Settings.V.Structure.HasRoot() != settings.Structure.HasRoot()
				if err := syncOrder(tx, &next, site, reroute); err != nil {
					return err
				}
			}
			return model.Update(tx, col, db.Values{"title": title, "settings": next.Settings})
		}
		if current.Settings.V.Structure == nil && maps.Equal(settings.Routes, col.Settings.V.Routes) && settings.Mount == col.Settings.V.Mount {
			return model.Update(tx, col, db.Values{"title": title, "settings": next.Settings})
		}
		rows, err := model.Query[Entry]().WhereEq("collection", col.Handle).Get(tx)
		if err != nil {
			return err
		}
		seen := map[string]bool{}
		for i := range rows {
			e := &rows[i]
			if !treeRoutes(&current, e.Site) && col.RoutePattern(e.Site) == next.RoutePattern(e.Site) && col.Settings.V.Mount == settings.Mount {
				continue
			}
			uri := e.ComputeURI(&next)
			if uri != nil {
				if !ValidRoute(*uri) {
					return ErrInvalidRoute
				}
				key := e.Site + "\x00" + *uri
				if seen[key] {
					return fmt.Errorf("%w: %s", ErrRouteConflict, *uri)
				}
				seen[key] = true
				n, err := model.Query[Entry]().WhereEq("site", e.Site).WhereEq("uri", *uri).WhereNe("collection", col.Handle).Count(tx)
				if err != nil {
					return err
				}
				if n > 0 {
					return fmt.Errorf("%w: %s", ErrRouteConflict, *uri)
				}
			}
			if equalURI(e.URI, uri) {
				continue
			}
			moved := *e
			moved.URI = uri
			if err := redirectMovedEntry(tx, &next, &moved, e); err != nil {
				return err
			}
			if err := model.Update(tx, e, db.Values{"uri": uri, "version": e.Version + 1}); err != nil {
				return err
			}
		}
		return model.Update(tx, col, db.Values{"title": title, "settings": next.Settings})
	})
	return err
}
