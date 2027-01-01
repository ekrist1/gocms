package api

import (
	"net/http"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/blueprint"
	"github.com/ekrist1/gocms/models"
)

// BlueprintsController handles REST API requests for blueprints and fieldsets.
type BlueprintsController struct{}

type blueprintPayload struct {
	Namespace string         `json:"namespace"`
	Handle    string         `json:"handle"`
	Data      map[string]any `json:"data"`
}

func (c *BlueprintsController) IndexBlueprints(r *web.Request) *web.Response {
	q := model.Query[models.Blueprint]()
	if ns := strings.TrimSpace(r.URL.Query().Get("namespace")); ns != "" {
		q = q.WhereEq("namespace", ns)
	}
	items, err := q.OrderBy("namespace").OrderBy("handle").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	return Envelope(items)
}

func (c *BlueprintsController) ShowBlueprint(r *web.Request) *web.Response {
	id, err := r.PathInt("blueprint")
	if err != nil {
		return web.Fail(err)
	}
	bp, err := model.Find[models.Blueprint](r, id)
	if err != nil {
		return web.Fail(err)
	}
	if r.URL.Query().Get("resolve") == "true" {
		resolved, err := blueprint.Resolve(r, &bp)
		if err != nil {
			return web.Fail(err)
		}
		return Envelope(map[string]any{
			"blueprint": bp,
			"resolved":  resolved,
		})
	}
	return Envelope(bp)
}

func (c *BlueprintsController) StoreBlueprint(r *web.Request) *web.Response {
	in, err := r.Bind[blueprintPayload]()
	if err != nil {
		return web.Fail(err)
	}
	in.Handle = strings.TrimSpace(in.Handle)
	if in.Handle == "" {
		return ErrorJSON(http.StatusUnprocessableEntity, "handle is required")
	}
	if in.Data == nil {
		in.Data = map[string]any{}
	}
	bp := models.Blueprint{
		Namespace: strings.TrimSpace(in.Namespace),
		Handle:    in.Handle,
		Data:      db.NewJSON(in.Data),
	}
	if err := model.Create(r, &bp); err != nil {
		return web.Fail(err)
	}
	return CreatedEnvelope(bp)
}

func (c *BlueprintsController) UpdateBlueprint(r *web.Request) *web.Response {
	id, err := r.PathInt("blueprint")
	if err != nil {
		return web.Fail(err)
	}
	bp, err := model.Find[models.Blueprint](r, id)
	if err != nil {
		return web.Fail(err)
	}
	in, err := r.Bind[blueprintPayload]()
	if err != nil {
		return web.Fail(err)
	}
	vals := db.Values{}
	if in.Data != nil {
		vals["data"] = db.NewJSON(in.Data)
	}
	if strings.TrimSpace(in.Handle) != "" {
		vals["handle"] = strings.TrimSpace(in.Handle)
	}
	if in.Namespace != "" {
		vals["namespace"] = strings.TrimSpace(in.Namespace)
	}
	if err := model.Update(r, &bp, vals); err != nil {
		return web.Fail(err)
	}
	return Envelope(bp)
}

func (c *BlueprintsController) DestroyBlueprint(r *web.Request) *web.Response {
	id, err := r.PathInt("blueprint")
	if err != nil {
		return web.Fail(err)
	}
	bp, err := model.Find[models.Blueprint](r, id)
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &bp); err != nil {
		return web.Fail(err)
	}
	return web.NoContent()
}

// --- Fieldsets ---

type fieldsetPayload struct {
	Handle string         `json:"handle"`
	Data   map[string]any `json:"data"`
}

func (c *BlueprintsController) IndexFieldsets(r *web.Request) *web.Response {
	items, err := model.Query[models.Fieldset]().OrderBy("handle").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	return Envelope(items)
}

func (c *BlueprintsController) ShowFieldset(r *web.Request) *web.Response {
	fs, err := model.Query[models.Fieldset]().WhereEq("handle", r.PathValue("fieldset")).First(r)
	if err != nil {
		return web.Fail(err)
	}
	return Envelope(fs)
}

func (c *BlueprintsController) StoreFieldset(r *web.Request) *web.Response {
	in, err := r.Bind[fieldsetPayload]()
	if err != nil {
		return web.Fail(err)
	}
	in.Handle = strings.TrimSpace(in.Handle)
	if in.Handle == "" {
		return ErrorJSON(http.StatusUnprocessableEntity, "handle is required")
	}
	if in.Data == nil {
		in.Data = map[string]any{}
	}
	fs := models.Fieldset{Handle: in.Handle, Data: db.NewJSON(in.Data)}
	if err := model.Create(r, &fs); err != nil {
		return web.Fail(err)
	}
	return CreatedEnvelope(fs)
}

func (c *BlueprintsController) UpdateFieldset(r *web.Request) *web.Response {
	fs, err := model.Query[models.Fieldset]().WhereEq("handle", r.PathValue("fieldset")).First(r)
	if err != nil {
		return web.Fail(err)
	}
	in, err := r.Bind[fieldsetPayload]()
	if err != nil {
		return web.Fail(err)
	}
	if in.Data == nil {
		in.Data = map[string]any{}
	}
	if err := model.Update(r, &fs, db.Values{"data": db.NewJSON(in.Data)}); err != nil {
		return web.Fail(err)
	}
	return Envelope(fs)
}

func (c *BlueprintsController) DestroyFieldset(r *web.Request) *web.Response {
	fs, err := model.Query[models.Fieldset]().WhereEq("handle", r.PathValue("fieldset")).First(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &fs); err != nil {
		return web.Fail(err)
	}
	return web.NoContent()
}
