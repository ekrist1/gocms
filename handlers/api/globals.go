package api

import (
	"maps"
	"net/http"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/blueprint"
	"github.com/ekrist1/gocms/content"
	"github.com/ekrist1/gocms/models"
)

// GlobalsController handles REST API requests for Statamic global sets and localized variables.
type GlobalsController struct {
	DefaultSite string
}

type globalPayload struct {
	Handle   string         `json:"handle"`
	Title    string         `json:"title"`
	Site     string         `json:"site"`
	Settings map[string]any `json:"settings"`
	Data     map[string]any `json:"data"`
}

func (c *GlobalsController) IndexGlobals(r *web.Request) *web.Response {
	sets, err := model.Query[models.GlobalSet]().OrderBy("title").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	site := querySite(r, c.DefaultSite)
	values, err := content.GlobalsBySite(r, site)
	if err != nil {
		return web.Fail(err)
	}
	out := make([]map[string]any, 0, len(sets))
	for _, s := range sets {
		data := values[s.Handle].Data.V
		if data == nil {
			data = map[string]any{}
		}
		out = append(out, map[string]any{
			"handle":     s.Handle,
			"title":      s.Title,
			"site":       site,
			"settings":   s.Settings.V,
			"data":       data,
			"created_at": s.CreatedAt,
			"updated_at": s.UpdatedAt,
		})
	}
	return Envelope(out)
}

func (c *GlobalsController) ShowGlobal(r *web.Request) *web.Response {
	handle := r.PathValue("global")
	set, err := model.Query[models.GlobalSet]().WhereEq("handle", handle).First(r)
	if err != nil {
		return web.Fail(err)
	}
	site := querySite(r, c.DefaultSite)
	vars, err := model.Query[models.GlobalVariables]().
		WhereEq("handle", handle).
		WhereEq("site", site).
		First(r)
	if err != nil && !db.IsNotFound(err) {
		return web.Fail(err)
	}
	data := vars.Data.V
	if data == nil {
		data = map[string]any{}
	}
	return Envelope(map[string]any{
		"handle":     set.Handle,
		"title":      set.Title,
		"site":       site,
		"settings":   set.Settings.V,
		"data":       data,
		"created_at": set.CreatedAt,
		"updated_at": set.UpdatedAt,
	})
}

func (c *GlobalsController) StoreGlobal(r *web.Request) *web.Response {
	in, err := r.Bind[globalPayload]()
	if err != nil {
		return web.Fail(err)
	}
	in.Title = strings.TrimSpace(in.Title)
	in.Handle = ensureHandle(in.Handle, in.Title)
	if in.Handle == "" || in.Title == "" {
		return ErrorJSON(http.StatusUnprocessableEntity, "handle and title are required")
	}
	if in.Settings == nil {
		in.Settings = map[string]any{}
	}
	if in.Data == nil {
		in.Data = map[string]any{}
	}
	site := in.Site
	if site == "" {
		site = querySite(r, c.DefaultSite)
	}
	if refused := checkGlobal(r, in.Handle, in.Data); refused != nil {
		return refused
	}
	set := models.GlobalSet{Handle: in.Handle, Title: in.Title, Settings: db.NewJSON(in.Settings)}
	if err := content.CreateGlobal(r, set, site, in.Data); err != nil {
		return web.Fail(err)
	}
	return CreatedEnvelope(map[string]any{
		"handle": set.Handle,
		"title":  set.Title,
		"site":   site,
		"data":   in.Data,
	})
}

func (c *GlobalsController) UpdateGlobal(r *web.Request) *web.Response {
	handle := r.PathValue("global")
	set, err := model.Query[models.GlobalSet]().WhereEq("handle", handle).First(r)
	if err != nil {
		return web.Fail(err)
	}
	in, err := r.Bind[globalPayload]()
	if err != nil {
		return web.Fail(err)
	}
	site := in.Site
	if site == "" {
		site = querySite(r, c.DefaultSite)
	}
	vars, err := model.Query[models.GlobalVariables]().
		WhereEq("handle", handle).
		WhereEq("site", site).
		First(r)
	if err != nil && !isNotFound(err) {
		return web.Fail(err)
	}
	if isNotFound(err) {
		vars = models.GlobalVariables{Handle: handle, Site: site}
	}
	merged := map[string]any{}
	if r.Method != http.MethodPut || in.Data == nil {
		maps.Copy(merged, models.CloneData(vars.Data.V))
	}
	maps.Copy(merged, in.Data)
	if in.Data != nil {
		if refused := checkGlobal(r, handle, merged); refused != nil {
			return refused
		}
	}
	title := strings.TrimSpace(in.Title)
	if err := content.UpdateGlobal(r, set, vars, title, merged); err != nil {
		return web.Fail(err)
	}
	if title != "" {
		set.Title = title
	}
	return Envelope(map[string]any{
		"handle": set.Handle,
		"title":  set.Title,
		"site":   site,
		"data":   merged,
	})
}

func (c *GlobalsController) DestroyGlobal(r *web.Request) *web.Response {
	handle := r.PathValue("global")
	set, err := model.Query[models.GlobalSet]().WhereEq("handle", handle).First(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := content.DeleteGlobal(r, set); err != nil {
		return web.Fail(err)
	}
	return web.NoContent()
}

// checkGlobal checks the values of a global set against its blueprint. It
// returns nothing if they are fine or the set has none.
func checkGlobal(r *web.Request, handle string, data map[string]any) *web.Response {
	schema, err := blueprint.ForGlobal(r, handle)
	if err != nil {
		return web.Fail(err)
	}
	if schema == nil {
		return nil
	}
	problems, err := blueprint.Validate(r, schema, data)
	if err != nil {
		return web.Fail(err)
	}
	if problems.HasErrors() {
		return ErrorJSON(http.StatusUnprocessableEntity, "The given data failed blueprint validation.", problems)
	}
	return nil
}
