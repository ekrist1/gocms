// Package sites resolves the active site at the HTTP boundary.
package sites

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"strings"

	"go.laravel.com/web"
)

type Site struct {
	Handle string `json:"handle"`
	Name   string `json:"name"`
	Locale string `json:"locale"`
	URL    string `json:"url"`
}

type Resolver func(*web.Request) (string, error)
type key struct{}

func Current(ctx context.Context, fallback string) string {
	if site, _ := ctx.Value(key{}).(string); site != "" {
		return site
	}
	return fallback
}

func With(ctx context.Context, site string) context.Context {
	return context.WithValue(ctx, key{}, site)
}

func Middleware(all []Site, fallback string, resolve Resolver) (web.Middleware, error) {
	hosts := map[string]string{}
	handles := map[string]bool{}
	for _, site := range all {
		if site.Handle == "" || handles[site.Handle] {
			return nil, fmt.Errorf("invalid or duplicate site %q", site.Handle)
		}
		handles[site.Handle] = true
		u, err := url.Parse(site.URL)
		if err != nil {
			return nil, err
		}
		if host := strings.ToLower(u.Hostname()); host != "" {
			if hosts[host] != "" && resolve == nil {
				return nil, fmt.Errorf("sites sharing %s need a SiteResolver", host)
			}
			hosts[host] = site.Handle
		}
	}
	handles[fallback] = true
	return web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		name := hosts[strings.ToLower(host)]
		if name == "" {
			name = fallback
		}
		if resolve != nil {
			var err error
			name, err = resolve(r)
			if err != nil {
				return web.Fail(err)
			}
			if !handles[name] {
				return web.Abort(404)
			}
		}
		return next(r.WithContext(With(r.Context(), name)))
	}), nil
}
