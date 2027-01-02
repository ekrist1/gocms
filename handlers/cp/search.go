package cp

import (
	"net/url"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/content"
	"github.com/ekrist1/gocms/models"
	"github.com/ekrist1/gocms/search"
)

type destination struct {
	Name   string `json:"name"`
	Detail string `json:"detail"`
	Href   string `json:"href"`
}

func (c *Controller) Finder(r *web.Request) *web.Response {
	text, site, _ := c.searched(r)
	out := []destination{}
	if text == "" || len(text) > 512 {
		return web.JSON(out)
	}
	entries, err := search.FilterPanel(r, model.Query[models.Entry]().WhereEq("site", site), text).OrderByDesc("updated_at").Limit(8).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	for _, e := range entries {
		out = append(out, destination{e.Title(), e.Collection + " · " + e.Status, c.CPPrefix + "/collections/" + url.PathEscape(e.Collection) + "/entries/" + url.PathEscape(e.ID)})
	}
	terms, err := matchingTerms(model.Query[models.Term]().WhereEq("site", site), text).OrderBy("slug").Limit(4).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	for _, t := range terms {
		out = append(out, destination{t.Title(), "Term · " + t.Taxonomy, c.CPPrefix + "/taxonomies/" + url.PathEscape(t.Taxonomy) + "?q=" + url.QueryEscape(t.Slug)})
	}
	files, err := model.Query[models.AssetMeta]().WhereContains("basename", text).OrderBy("basename").Limit(4).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	for _, a := range files {
		out = append(out, destination{a.Basename, "Asset · " + a.Container, c.CPPrefix + "/assets?container=" + url.QueryEscape(a.Container) + "&q=" + url.QueryEscape(a.Basename)})
	}
	return web.JSON(out).WithHeader("Cache-Control", "private, no-store")
}

func (c *Controller) SearchIndexes(r *web.Request) *web.Response {
	rows, err := search.Statuses(r, "")
	if err != nil {
		return web.Fail(err)
	}
	return web.View("cms::cp.search", struct {
		LayoutData
		Indexes []search.Status
	}{c.layout(r, "Search indexes"), rows})
}

func (c *Controller) RebuildSearch(r *web.Request) *web.Response {
	if err := content.ReindexSearch(r, r.PathValue("index"), ""); err != nil {
		return web.Fail(err)
	}
	c.flash(r, "Search index rebuilt.")
	return web.Redirect(c.CPPrefix + "/search")
}
