package cp

import (
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/models"
	"github.com/ekrist1/gocms/panel"
)

// --- Dashboard ---

type DashboardPage struct {
	LayoutData
	Counts struct {
		Collections int
		Entries     int
		Taxonomies  int
		Terms       int
		Assets      int
		Users       int
		Redirects   int
		Blueprints  int
	}
	RecentEntries []models.Entry
	Widgets       []fragment
}

func (c *Controller) Dashboard(r *web.Request) *web.Response {
	page := DashboardPage{LayoutData: c.layout(r, "Dashboard")}
	var err error
	page.Counts.Collections, err = model.Query[models.Collection]().Count(r)
	if err != nil {
		return web.Fail(err)
	}
	page.Counts.Entries, err = model.Query[models.Entry]().Count(r)
	if err != nil {
		return web.Fail(err)
	}
	page.Counts.Taxonomies, err = model.Query[models.Taxonomy]().Count(r)
	if err != nil {
		return web.Fail(err)
	}
	page.Counts.Terms, err = model.Query[models.Term]().Count(r)
	if err != nil {
		return web.Fail(err)
	}
	page.Counts.Assets, err = model.Query[models.AssetMeta]().Count(r)
	if err != nil {
		return web.Fail(err)
	}
	page.Counts.Users, err = model.Query[models.User]().Count(r)
	if err != nil {
		return web.Fail(err)
	}
	page.Counts.Redirects, err = model.Query[models.Redirect]().Count(r)
	if err != nil {
		return web.Fail(err)
	}
	page.Counts.Blueprints, err = model.Query[models.Blueprint]().Count(r)
	if err != nil {
		return web.Fail(err)
	}
	page.RecentEntries, err = model.Query[models.Entry]().OrderByDesc("updated_at").Limit(8).Get(r)
	if err != nil {
		return web.Fail(err)
	}

	widgets, err := c.fragments(r, page.LayoutData, panel.Dashboard, models.Entry{})
	if err != nil {
		return web.Fail(err)
	}
	page.Widgets = widgets
	return web.View("cms::cp.dashboard", page)
}
