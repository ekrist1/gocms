package panel

import (
	"net/url"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/middleware"
	"github.com/ekrist1/gocms/models"
)

// Page is the data that the Control Panel's layout needs. Embed it in the data
// of your own page, and start the view with {{template "cms::cp.layout" .}}:
//
//	type indexPage struct {
//		panel.Page
//		Submissions []Submission
//	}
type Page struct {
	Settings
	Title    string
	Icon     string
	Nav      []NavSection
	User     *models.User
	Flash    string
	ErrorMsg string

	permissions map[string]bool
}

// NavSection is a heading in the sidebar with the links this user may see.
type NavSection struct {
	Title string
	Items []NavItem
}

// NavItem is a link ready to display.
type NavItem struct {
	Title    string
	Icon     string
	URL      string
	Active   bool
	Children []NavItem
}

// NewPage prepares a page for the signed-in user. The sidebar item that matches
// the request is marked, and gives the page its icon.
func NewPage(r *web.Request, title string) Page {
	p := From(r)
	page := Page{Settings: p.settings, Title: title, Icon: "PanelsTopLeft", permissions: map[string]bool{}}
	if auth.Check(r) {
		page.User = auth.User[models.User](r)
	}
	if page.User != nil && !page.User.Super {
		granted, err := page.User.Permissions(r)
		if err != nil {
			laravel.Report(r, err)
		}
		for _, permission := range granted {
			page.permissions[permission] = true
		}
	}
	page.Flash, _ = r.Session().Value[string]("cms_flash")
	page.ErrorMsg, _ = r.Session().Value[string]("cms_error")
	page.buildNav(r, p)
	return page
}

// Can reports whether the user has a permission. Use it to hide actions. Routes
// enforce access separately.
func (p Page) Can(permission string) bool {
	return p.User != nil && (p.User.Super || p.permissions["*"] || p.permissions["super"] || p.permissions[permission])
}

// Link returns the address of a Control Panel page, such as "/forms".
func (p Page) Link(path string) string { return p.Settings.link(path) }

func (s Settings) link(path string) string {
	if s.CPPrefix+path == "" {
		return "/"
	}
	return s.CPPrefix + path
}

func (p *Page) buildNav(r *web.Request, panel *Panel) {
	best := 0
	var active, parent *NavItem
	consider := func(item, in *NavItem, path string) {
		if score := matchScore(r.URL, p.Link(path), path == ""); score > best {
			best, active, parent = score, item, in
		}
	}
	for _, s := range panel.ordered() {
		out := NavSection{Title: s.title}
		for _, item := range s.items {
			if item.Permission != "" && !p.Can(item.Permission) {
				continue
			}
			link := NavItem{Title: item.Title, Icon: item.Icon, URL: p.Link(item.Path)}
			if item.Children != nil {
				children, err := item.Children(r)
				if err != nil {
					// A failing child list must not take every page down with it.
					laravel.Report(r, err)
				}
				for _, child := range children {
					if child.Permission == "" || p.Can(child.Permission) {
						link.Children = append(link.Children, NavItem{Title: child.Title, URL: p.Link(child.Path)})
					}
				}
			}
			out.Items = append(out.Items, link)
		}
		if len(out.Items) > 0 {
			p.Nav = append(p.Nav, out)
		}
	}
	for s := range p.Nav {
		for i := range p.Nav[s].Items {
			item := &p.Nav[s].Items[i]
			path := strings.TrimPrefix(item.URL, p.CPPrefix)
			if item.URL == p.Link("") {
				path = ""
			}
			consider(item, item, path)
			for c := range item.Children {
				consider(&item.Children[c], item, strings.TrimPrefix(item.Children[c].URL, p.CPPrefix))
			}
		}
	}
	if active != nil {
		active.Active = true
		if parent.Icon != "" {
			p.Icon = parent.Icon
		}
	}
}

// matchScore tells how closely a link matches the current address. Zero is no match.
// Links match pages below them, except the dashboard, which would match everything.
func matchScore(current *url.URL, link string, exact bool) int {
	path, query, hasQuery := strings.Cut(link, "?")
	if !pathWithin(current.Path, path) || exact && strings.TrimRight(current.Path, "/") != strings.TrimRight(path, "/") {
		return 0
	}
	score := 2*len(path) + 1
	if hasQuery {
		want, err := url.ParseQuery(query)
		if err != nil {
			return 0
		}
		for key := range want {
			if current.Query().Get(key) != want.Get(key) {
				return 0
			}
		}
		score++
	}
	return score
}

func pathWithin(path, parent string) bool {
	parent = strings.TrimRight(parent, "/")
	return path == parent || strings.HasPrefix(path, parent+"/")
}

// Guard is middleware that enforces the permissions of sidebar items on their
// pages. The item with the longest matching path decides.
func (p *Panel) Guard() web.Middleware {
	return web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
		longest := 0
		var needed []string
		for _, s := range p.sections {
			for _, item := range s.items {
				path, _, _ := strings.Cut(item.Path, "?")
				if path == "" || !pathWithin(r.URL.Path, p.settings.CPPrefix+path) || len(path) < longest {
					continue
				}
				if len(path) > longest {
					longest, needed = len(path), nil
				}
				if item.Permission != "" {
					needed = append(needed, item.Permission)
				}
			}
		}
		for _, permission := range needed {
			if denied := middleware.Authorize(r, permission); denied != nil {
				return denied
			}
		}
		// The session middleware ages flash data even on speculative GETs.
		// Leave it for the next actual visit and never prefetch a one-time message.
		if r.Method == "GET" && r.IsPrefetch() {
			session := r.Session()
			session.Reflash()
			if session.Has("cms_flash") || session.Has("cms_error") || session.Has("cms_new_token") || session.Has(ShowCodes) {
				return web.NoContent().WithHeader("Cache-Control", "no-store")
			}
		}
		return next(r)
	})
}

// ShowCodes is the one-time session value that lets the account page show
// recovery codes.
const ShowCodes = "cms_show_codes"

// Flash shows a message on the next page.
func Flash(r *web.Request, message string) { r.Session().Flash("cms_flash", message) }

// FlashError shows a problem on the next page.
func FlashError(r *web.Request, message string) { r.Session().Flash("cms_error", message) }

// Redirect sends the user to a Control Panel page, such as "/forms".
func Redirect(r *web.Request, path string) *web.Response {
	return web.Redirect(From(r).settings.link(path))
}
