// Package panel lets other packages add to the GoCMS Control Panel: items in
// the sidebar, pages behind its sign-in, and permissions for roles.
//
//	func (Forms) Register(app *laravel.Registrar) error {
//		cp := panel.For(app)
//		cp.Permissions("Forms", panel.Permission{Handle: "view forms", Label: "View submissions"})
//		cp.Nav("Tools", panel.Item{Title: "Forms", Icon: "Inbox", Path: "/forms", Permission: "view forms"})
//		cp.Routes(func(r *routing.Router) {
//			r.Get("/forms", index)
//		})
//		return nil
//	}
//
// Packages can register before or after GoCMS. GoCMS's own pages use the same API.
package panel

import (
	"cmp"
	"context"
	"math"
	"slices"

	laravel "go.laravel.com"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/middleware"
)

// Sections of the sidebar that GoCMS uses. Any other name adds a section below them.
const (
	Main    = ""
	Content = "Content"
	Fields  = "Fields"
	Tools   = "Tools"
)

// Item is a link in the sidebar.
type Item struct {
	Title string
	// Icon is one of the names in docs/extending.md. Others show a plain page.
	Icon string
	// Path is relative to the Control Panel, such as "/forms". It may have a query.
	Path string
	// Permission is needed to see the item. Requests to Path, and to addresses
	// below it, are refused without it. Leave it empty for every panel user.
	Permission string
	// Order places the item among the others in its section, lowest first.
	// GoCMS's items use 10, 20, 30 and so on. Without an order, it comes last.
	Order int
	// Children returns links shown below the item. Their Icon, Order and Children
	// are not used, and a Permission only hides them: protect their routes yourself.
	Children func(r *web.Request) ([]Item, error)
}

// Permission is something a role can allow.
type Permission struct {
	Handle string
	Label  string
}

// PermissionGroup is a heading with permissions on the role screen.
type PermissionGroup struct {
	Title       string
	Permissions []Permission
}

type section struct {
	title string
	items []Item
}

// Settings are the parts of GoCMS's configuration that pages need.
type Settings struct {
	SiteName       string
	DefaultSite    string
	CPPrefix       string
	APIPrefix      string
	UISDK          bool
	UISDKScriptURL string
	UISDKStyleURL  string
}

// Panel collects what packages add to the Control Panel while the application starts.
type Panel struct {
	components  []Component
	actions     []Action
	settings    Settings
	sections    []section
	permissions []PermissionGroup
	routes      []func(r *routing.Router)
}

// For returns the application's panel. Call it in Register.
func For(app *laravel.Registrar) *Panel {
	return laravel.Builder[Panel](app)
}

// From returns the panel during a request, command or job.
func From(ctx context.Context) *Panel {
	return laravel.ServicesOf[*Panel](ctx)
}

// Nav adds items to a section of the sidebar.
func (p *Panel) Nav(title string, items ...Item) *Panel {
	for i := range p.sections {
		if p.sections[i].title == title {
			p.sections[i].items = append(p.sections[i].items, items...)
			return p
		}
	}
	p.sections = append(p.sections, section{title, slices.Clone(items)})
	return p
}

// Permissions adds permissions to the role screen, below a heading.
func (p *Panel) Permissions(title string, permissions ...Permission) *Panel {
	for i := range p.permissions {
		if p.permissions[i].Title == title {
			p.permissions[i].Permissions = append(p.permissions[i].Permissions, permissions...)
			return p
		}
	}
	p.permissions = append(p.permissions, PermissionGroup{title, slices.Clone(permissions)})
	return p
}

// Routes adds pages to the Control Panel. The router already has the panel's
// prefix, and only lets in users who may use the panel. Use Require for actions
// that need more than the permission of the page's sidebar item.
func (p *Panel) Routes(register func(r *routing.Router)) *Panel {
	p.routes = append(p.routes, register)
	return p
}

// Require is middleware that refuses users without a permission.
func Require(permission string) web.Middleware {
	return middleware.RequirePermission{Permission: permission}
}

// PermissionGroups returns every registered permission, GoCMS's own first.
func (p *Panel) PermissionGroups() []PermissionGroup {
	return slices.Clone(p.permissions)
}

// Configure is called by GoCMS with its settings.
func (p *Panel) Configure(settings Settings) { p.settings = settings }

// Mount is called by GoCMS to add the registered routes to its own router.
func (p *Panel) Mount(r *routing.Router) {
	for _, register := range p.routes {
		register(r)
	}
}

// ordered returns the sections in display order. Packages may register before
// GoCMS, so the order can't depend on which came first.
func (p *Panel) ordered() []section {
	known := []string{Main, Content, Fields, Tools}
	sections := slices.Clone(p.sections)
	rank := func(s section) int {
		if i := slices.Index(known, s.title); i >= 0 {
			return i
		}
		return len(known)
	}
	slices.SortStableFunc(sections, func(a, b section) int { return cmp.Compare(rank(a), rank(b)) })
	for i := range sections {
		sections[i].items = slices.Clone(sections[i].items)
		slices.SortStableFunc(sections[i].items, func(a, b Item) int {
			return cmp.Compare(cmp.Or(a.Order, math.MaxInt), cmp.Or(b.Order, math.MaxInt))
		})
	}
	return sections
}
