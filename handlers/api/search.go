package api

import (
	"strconv"

	"go.laravel.com/web"

	"github.com/ekrist1/gocms/search"
)

func searchIndex(r *web.Request) *web.Response {
	reg := search.From(r)
	handle := r.PathValue("index")
	if !reg.PublicAPI(handle) {
		return web.Abort(404)
	}
	params := r.URL.Query()
	page, _ := strconv.Atoi(params.Get("page"))
	size, _ := strconv.Atoi(params.Get("per_page"))
	if len(params["collection"]) > 32 || len(params.Get("q")) > 512 {
		return web.Abort(422)
	}
	result, err := reg.Search(r, handle, search.Query{
		Text: params.Get("q"), Site: querySite(r, reg.DefaultSite),
		Page: page, PerPage: size, Collections: params["collection"], Facets: params.Get("facets") == "1",
	})
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(result)
}
