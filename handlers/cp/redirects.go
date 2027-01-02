package cp

import (
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/pagination"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/models"
	"github.com/ekrist1/gocms/redirects"
)

// RedirectForm is what the redirect dialog holds.
type RedirectForm = redirects.Form

var redirectTypes = redirects.Types

// RedirectRow is a redirect in the list.
type RedirectRow struct {
	models.Redirect
	Kind string
	Form RedirectForm
}

type RedirectsPage struct {
	Search string
	Pager  *pagination.Paginator[models.Redirect]
	LayoutData
	Redirects []RedirectRow
	Form      RedirectForm
	FormError string
}

func (c *Controller) RedirectsIndex(r *web.Request) *web.Response {
	return c.redirectsPage(r, RedirectForm{Source: r.URL.Query().Get("source")}, "")
}

func (c *Controller) redirectsPage(r *web.Request, form RedirectForm, problem string) *web.Response {
	q := model.Query[models.Redirect]()
	if search := r.URL.Query().Get("q"); search != "" {
		q = q.WhereLike("source", "%"+search+"%", false)
	}
	listing, err := q.OrderBy("source").OrderBy("id").Paginate(r, r.Page(50))
	if err != nil {
		return web.Fail(err)
	}
	items := listing.Items()

	rows := make([]RedirectRow, 0, len(items))
	for _, item := range items {
		f := RedirectForm{
			ID: item.ID, Source: item.Source, Destination: item.Destination, Type: item.Type,
			MatchType: item.MatchType, Enabled: new(item.Enabled),
		}
		if item.Description != nil {
			f.Description = *item.Description
		}
		rows = append(rows, RedirectRow{Redirect: item, Kind: redirectTypes[item.Type], Form: f})
	}
	return formPage("cms::cp.redirects", RedirectsPage{Search: r.URL.Query().Get("q"), Pager: listing.WithQueryString(),
		LayoutData: c.layout(r, "Redirects"),
		Redirects:  rows,
		Form:       form,
		FormError:  problem,
	}, problem)
}

func (c *Controller) RedirectStore(r *web.Request) *web.Response {
	var form RedirectForm
	if err := r.BindInto(&form); err != nil {
		return web.Fail(err)
	}
	form.ID = r.PathValue("redirect")
	var old models.Redirect
	if form.ID != "" {
		var err error
		if old, err = model.Find[models.Redirect](r, form.ID); err != nil {
			return web.Fail(err)
		}
	}
	if problem := form.Prepare(); problem != "" {
		return c.redirectsPage(r, form, problem)
	}
	var desc *string
	if form.Description != "" {
		desc = &form.Description
	}
	if form.ID != "" {
		values := db.Values{"entry_id": nil, "source": form.Source, "destination": form.Destination, "type": form.Type, "match_type": form.MatchType, "description": desc}
		if form.Enabled != nil {
			values["enabled"] = *form.Enabled
		}
		if err := model.Update(r, &old, values); err != nil {
			return web.Fail(err)
		}
		c.flash(r, "Redirect saved.")
		return web.Redirect(c.CPPrefix + "/redirects")
	}
	rec := models.Redirect{
		Source: form.Source, Destination: form.Destination, Type: form.Type, MatchType: form.MatchType,
		Enabled: form.Enabled == nil || *form.Enabled, Description: desc,
	}
	if err := model.Create(r, &rec); err != nil {
		return web.Fail(err)
	}
	c.flash(r, "Redirect created.")
	return web.Redirect(c.CPPrefix + "/redirects")
}

func (c *Controller) RedirectDelete(r *web.Request) *web.Response {
	rec, err := model.Find[models.Redirect](r, r.PathValue("redirect"))
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &rec); err != nil {
		return web.Fail(err)
	}
	c.flash(r, "Redirect deleted.")
	return web.Redirect(c.CPPrefix + "/redirects")
}
