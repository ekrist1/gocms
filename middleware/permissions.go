package middleware

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/models"
)

// RequirePermission enforces that the authenticated CMS user holds the given
// Statamic permission string (or is a super admin).
type RequirePermission struct {
	Permission string
}

func (m RequirePermission) Handle(r *web.Request, next web.Next) *web.Response {
	user := auth.User[models.User](r)
	if user == nil {
		return web.Fail(auth.ErrUnauthenticated)
	}
	if m.Permission != "" {
		ok, err := user.HasPermission(r, m.Permission)
		if err != nil {
			return web.Fail(err)
		}
		if !ok {
			if r.ExpectsJSON() {
				return web.JSON(map[string]any{
					"error":      "forbidden",
					"message":    "You do not have permission to perform this action.",
					"permission": m.Permission,
				}).WithStatus(http.StatusForbidden)
			}
			return web.Abort(http.StatusForbidden)
		}
	}
	return next(r)
}

// Authorize checks a Statamic permission inside a handler and returns a 403 error response if denied.
func Authorize(r *web.Request, permission string) *web.Response {
	user := auth.User[models.User](r)
	if user == nil {
		return web.Fail(auth.ErrUnauthenticated)
	}
	ok, err := user.HasPermission(r, permission)
	if err != nil {
		return web.Fail(err)
	}
	if !ok {
		if r.ExpectsJSON() {
			return web.JSON(map[string]any{
				"error":      "forbidden",
				"message":    "Missing permission: " + permission,
				"permission": permission,
			}).WithStatus(http.StatusForbidden)
		}
		return web.Abort(http.StatusForbidden)
	}
	return nil
}
