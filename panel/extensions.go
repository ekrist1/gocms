package panel

import (
	"context"
	"regexp"
	"slices"

	"go.laravel.com/web"

	"github.com/ekrist1/gocms/models"
)

type Placement string

const (
	Dashboard    Placement = "dashboard"
	EntryTab     Placement = "tab"
	EntrySidebar Placement = "sidebar"
)

// Component renders a registered view with the entry or the result of Data.
// Apply receives only extension[handle][key] inputs for this component.
type Component struct {
	Preview                         func(*web.Request, models.Entry) *web.Response
	Handle, Label, Permission, View string
	Placement                       Placement
	Data                            func(*web.Request, models.Entry) (any, error)
	Apply                           func(context.Context, map[string]any, map[string]*string) error
}

// Action executes once for the selected entries, inside a transaction.
type Action struct {
	Handle, Label, Permission string
	Bulk                      bool
	Run                       func(context.Context, []models.Entry) error
}

var validHandle = regexp.MustCompile("^[a-z][a-z0-9_-]*$")

func (p *Panel) Component(c Component) *Panel {
	if !validHandle.MatchString(c.Handle) || c.View == "" || c.Label == "" || !slices.Contains([]Placement{Dashboard, EntryTab, EntrySidebar}, c.Placement) || slices.ContainsFunc(p.components, func(v Component) bool { return v.Handle == c.Handle }) {
		panic("invalid or duplicate panel component " + c.Handle)
	}
	p.components = append(p.components, c)
	return p
}

func (p *Panel) Action(a Action) *Panel {
	if !validHandle.MatchString(a.Handle) || a.Label == "" || a.Permission == "" || a.Run == nil || slices.ContainsFunc(p.actions, func(v Action) bool { return v.Handle == a.Handle }) {
		panic("invalid or duplicate panel action " + a.Handle)
	}
	p.actions = append(p.actions, a)
	return p
}

func (p *Panel) Components(page Page, at Placement) []Component {
	return slices.DeleteFunc(slices.Clone(p.components), func(c Component) bool { return c.Placement != at || c.Permission != "" && !page.Can(c.Permission) })
}

func (p *Panel) Actions(page Page, bulk bool) []Action {
	return slices.DeleteFunc(slices.Clone(p.actions), func(a Action) bool { return a.Bulk != bulk || !page.Can(a.Permission) })
}
