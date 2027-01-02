package cp

import (
	"context"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/str"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/bard"
	"github.com/ekrist1/gocms/handlers/frontend"
	"github.com/ekrist1/gocms/models"
	"github.com/ekrist1/gocms/panel"
)

// Controller handles all Control Panel (CP) pages rendered with Go html/template,
// Tailwind CSS, Alpine.js, and optional UI-SDK web components.
type Controller struct {
	SEOSites    []string
	Panel       *panel.Panel
	RenderEntry func(*web.Request, models.Entry, models.Collection) *web.Response
	// AssetImage gives the address of an asset in a smaller size.
	AssetImage func(ctx context.Context, container *models.AssetContainer, asset *models.AssetMeta, preset string) string
	// Templates and Layouts can be chosen for collections and entries.
	Templates []frontend.View
	Layouts   []frontend.View
	// Access are the rules that can protect collections and entries.
	Access frontend.Access
	// Session signs people in to the Control Panel, apart from the site's own users.
	Session Session
	// TokenPrefix starts each API token.
	TokenPrefix string
	// SetRenderers are the functions that packages registered to show sets.
	SetRenderers   map[string]bard.SetRenderer
	CPPrefix       string
	APIPrefix      string
	DefaultSite    string
	DefaultDisk    string
	MaxUpload      int64
	SiteName       string
	UISDK          bool
	UISDKScriptURL string
	UISDKStyleURL  string
}

// LayoutData is shared by every Control Panel view.
type LayoutData = panel.Page

func (c *Controller) layout(r *web.Request, title string) LayoutData {
	return panel.NewPage(r, title)
}

func (c *Controller) flash(r *web.Request, msg string) {
	panel.Flash(r, msg)
}

func (c *Controller) flashError(r *web.Request, msg string) {
	panel.FlashError(r, msg)
}

// saveFailed returns to a form page. Duplicate handles are the user's to fix, so
// they get a message. Anything else is reported as an error.
func (c *Controller) saveFailed(r *web.Request, err error, path, duplicate string) *web.Response {
	if !db.IsUniqueViolation(err) {
		return web.Fail(err)
	}
	c.flashError(r, duplicate)
	return web.Redirect(c.CPPrefix + path)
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
