package bootstrap

import (
	"strconv"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/search"
)

type siteSearch struct{}

func (siteSearch) Register(app *laravel.Registrar) error {
	app.Web(func(routes *routing.Router, _ *config.Config) {
		routes.Get("/search", func(r *web.Request) *web.Response {
			page, _ := strconv.Atoi(r.URL.Query().Get("page"))
			return web.View("search", struct {
				Query string
				Page  int
			}{r.URL.Query().Get("q"), page})
		}).Middleware(middleware.ThrottlePerMinute(60)).Name("demo.search")
	})
	return search.For(app).Register(search.Index{
		Handle: "site", Collections: []string{"pages", "blog"}, Title: "title",
		Summary: []string{"excerpt"}, Body: []string{"content"}, API: true,
	})
}
