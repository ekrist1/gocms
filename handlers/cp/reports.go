package cp

import (
	"net/url"
	"strconv"

	"go.laravel.com/model"
	"go.laravel.com/pagination"
	"go.laravel.com/queue"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/seo"
)

type ReportPage struct {
	Selected int64
	Results  *pagination.Paginator[seo.ReportPage]
	LayoutData
	Reports []seo.Report
	Misses  []seo.Miss
	Locale  string
}

func (c *Controller) SEOReports(r *web.Request) *web.Response {
	site := r.URL.Query().Get("site")
	if site == "" {
		site = c.DefaultSite
	}
	reports, err := model.Query[seo.Report]().WhereEq("site", site).OrderByDesc("id").Limit(10).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	misses, err := model.Query[seo.Miss]().WhereEq("site", site).OrderByDesc("updated_at").Limit(100).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	page := ReportPage{LayoutData: c.layout(r, "SEO reports"), Reports: reports, Misses: misses, Locale: site}
	if len(reports) > 0 {
		page.Selected = reports[0].ID
		for _, report := range reports {
			if strconv.FormatInt(report.ID, 10) == r.URL.Query().Get("report") {
				page.Selected = report.ID
			}
		}
		results, err := model.Query[seo.ReportPage]().WhereEq("report_id", page.Selected).OrderBy("id").Paginate(r, r.Page(50))
		if err != nil {
			return web.Fail(err)
		}
		page.Results = results.WithQueryString()
	}
	return web.View("cms::cp.seo_reports", page)
}

func (c *Controller) RunSEO(r *web.Request) *web.Response {
	site := r.URL.Query().Get("site")
	if site == "" {
		site = c.DefaultSite
	}
	job := seo.Audit{Site: site, Root: r.Root(), Brand: c.SiteName}
	var err error
	if r.URL.Query().Get("queue") == "1" {
		_, err = queue.Dispatch(r, job)
	} else {
		err = job.Handle(r)
	}
	if err != nil {
		return web.Fail(err)
	}
	c.flash(r, "Report submitted. Refresh to see completed runs.")
	return web.Redirect(c.CPPrefix + "/seo/reports?site=" + url.QueryEscape(site))
}
