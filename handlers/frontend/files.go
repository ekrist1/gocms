package frontend

import (
	"net/http"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/urls"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/assets"
	"github.com/ekrist1/gocms/models"
)

// ForFiles returns the rules that can protect a container. Those that decide
// for each entry can't, because a file doesn't belong to one.
func (rules AccessRules) ForFiles() AccessRules {
	var out AccessRules
	for _, rule := range rules {
		if rule.Allow != nil {
			out = append(out, rule)
		}
	}
	return out
}

// File serves a file from a protected container, and asks the rule every time.
// Files in other containers have addresses of their own.
func (c *Controller) File(r *web.Request) *web.Response {
	container, err := model.Query[models.AssetContainer]().WhereEq("handle", r.PathValue("container")).First(r)
	if err != nil {
		return web.Fail(err)
	}
	if !container.Protected() {
		return web.Abort(http.StatusNotFound)
	}
	if !r.URL.Query().Has("signature") || urls.Verify(r, r.URL) != nil {
		rule := container.Settings.V.Access
		ok, err := c.resolver(r).allowed(rule, nil)
		if err != nil {
			return web.Fail(err)
		}
		if !ok {
			res := web.Abort(http.StatusForbidden)
			rules, err := c.named(r, rule)
			if err != nil {
				return web.Fail(err)
			}
			for _, rule := range rules {
				if rule.DeniedFile == nil {
					continue
				}
				if answer := rule.DeniedFile(r); answer != nil {
					res = answer
					break
				}
			}
			return res.WithHeader("Cache-Control", "private, no-store")
		}
	}
	// Only files that are in the library, not everything on the disk.
	asset, err := model.Query[models.AssetMeta]().WhereEq("container", container.Handle).WhereEq("path", r.PathValue("path")).First(r)
	if db.IsNotFound(err) {
		return web.Abort(http.StatusNotFound)
	}
	if err != nil {
		return web.Fail(err)
	}
	return web.DiskFile(assets.DiskFor(r, &container), assets.ObjectKey(&container, asset.Path)).
		WithHeader("Cache-Control", "private, no-cache")
}

// address returns what a page uses for a file. Previews for editors can't ask
// the application's rules, so there the address is signed.
func (s *resolver) address(container *models.AssetContainer, path string) string {
	if s.editor() {
		return assets.OpenURL(s.ctx, container, path)
	}
	return assets.URLFor(s.ctx, container, path)
}

// ref returns the address of a "container::path" reference.
func (s *resolver) ref(ref string) string {
	container, path, ok := assets.SplitRef(ref)
	if !ok {
		return ref
	}
	if c := s.container(container); c != nil {
		return s.address(c, path)
	}
	return ""
}

// Allowed reports whether this visitor may open the file. It is true for files
// in containers that aren't protected.
func (a *Asset) Allowed() (bool, error) {
	c := a.s.container(a.Container)
	if c == nil || !c.Protected() {
		return true, nil
	}
	return a.s.allowed(c.Settings.V.Access, nil)
}

// hides reports whether an image is left out of rich text, because this visitor
// would only see that it's broken.
func (s *resolver) hides(ref string) bool {
	container, _, ok := assets.SplitRef(ref)
	if !ok {
		return false
	}
	c := s.container(container)
	if c == nil || !c.Protected() {
		return false
	}
	open, err := s.allowed(c.Settings.V.Access, nil)
	return err != nil || !open
}
