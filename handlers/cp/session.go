package cp

import (
	"cmp"
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/session"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/models"
)

const (
	sessionCookie  = "cms_session"
	rememberCookie = "cms_remember"
	// laravelRemember is the name that auth.Session uses.
	laravelRemember = "remember_web"
	xsrfCookie      = "XSRF-TOKEN"
	intendedKey     = "cms_intended"
)

// Session gives the Control Panel a session and a sign-in of its own. The
// application can then use Laravel's for its customers or members, and nobody is
// signed out of one by leaving the other.
//
// It runs Laravel's own session and authentication once more, with other
// cookies, so two-factor authentication and "remember me" work as they do there.
type Session struct {
	// Store keeps the sessions, or is nil if the application keeps them in cookies.
	Store session.Store
	// Prefix is the address that the cookies are sent to.
	Prefix string
}

func (m Session) Handle(r *web.Request, next web.Next) *web.Response {
	name := config.From(r).Session.Cookie
	inside := map[string]string{sessionCookie: name, rememberCookie: laravelRemember}
	outside := map[string]string{name: sessionCookie, laravelRemember: rememberCookie}

	var cookies []*http.Cookie
	for _, c := range r.Cookies() {
		if to, ok := inside[c.Name]; ok {
			own := *c
			own.Name = to
			cookies = append(cookies, &own)
		} else if _, theirs := outside[c.Name]; !theirs {
			cookies = append(cookies, c)
		}
	}
	r.SetCookies(cookies)

	// The application's check ran out of reach of this session, so it is left
	// out of these routes and runs here.
	stack := web.Stack{middleware.StartSession{Store: m.Store}, middleware.ValidateCSRFToken{}, auth.Session[models.User]{}}
	res := web.Handler(next).Through(stack...).Respond(r)

	path := cmp.Or(m.Prefix, "/")
	for _, c := range res.Cookies() {
		if to, ok := outside[c.Name]; ok {
			c.Name, c.Path = to, path
		} else if c.Name == xsrfCookie {
			// Forms carry the token. This cookie would replace the application's.
			c.Name, c.Path = "cms_xsrf", path
		}
	}
	return res
}

// requireUser sends visitors to the Control Panel's own sign-in page.
func (c *Controller) requireUser(r *web.Request, next web.Next) *web.Response {
	if auth.Check(r) {
		return next(r)
	}
	if r.ExpectsJSON() {
		return web.Fail(auth.ErrUnauthenticated)
	}
	if r.Method == http.MethodGet && !r.IsAJAX() && !r.IsPrefetch() {
		r.Session().Put(intendedKey, r.URL.RequestURI())
	}
	return web.Redirect(c.CPPrefix + "/login")
}
