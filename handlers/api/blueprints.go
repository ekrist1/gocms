package api

import (
	"errors"
	"net/http"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/blueprint"
	"github.com/ekrist1/gocms/models"
)

// BlueprintsController handles REST API requests for blueprints, fieldsets and shared sets.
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

func validateDefinition(r *web.Request, bp models.Blueprint) *web.Response {
	if err := blueprint.CheckDefinition(r, bp); err != nil {
		if errors.Is(err, blueprint.ErrDefinition) {
			return ErrorJSON(422, err.Error())
		}
		return web.Fail(err)
	}
	return nil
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
	if refused := validateDefinition(r, bp); refused != nil {
		return refused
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
	candidate := bp
	if in.Data != nil {
		candidate.Data = db.NewJSON(in.Data)
	}
	if handle := strings.TrimSpace(in.Handle); handle != "" {
		candidate.Handle = handle
	}
	if in.Namespace != "" {
		candidate.Namespace = strings.TrimSpace(in.Namespace)
	}
	if refused := validateDefinition(r, candidate); refused != nil {
		return refused
	}
	vals := db.Values{"data": candidate.Data, "namespace": candidate.Namespace, "handle": candidate.Handle}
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

// --- Shared sets ---

func sharedSet(r *web.Request) (models.SharedSet, error) {
	return model.Query[models.SharedSet]().WhereEq("handle", r.PathValue("set")).First(r)
}

func (c *BlueprintsController) IndexSets(r *web.Request) *web.Response {
	items, err := model.Query[models.SharedSet]().OrderBy("handle").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	return Envelope(items)
}

func (c *BlueprintsController) ShowSet(r *web.Request) *web.Response {
	set, err := sharedSet(r)
	if err != nil {
		return web.Fail(err)
	}
	return Envelope(set)
}

func (c *BlueprintsController) StoreSet(r *web.Request) *web.Response {
	in, err := r.Bind[fieldsetPayload]()
	if err != nil {
		return web.Fail(err)
	}
	in.Handle = strings.TrimSpace(in.Handle)
	if problem := blueprint.CheckSharedSet(in.Handle, in.Data); problem != "" {
		return ErrorJSON(http.StatusUnprocessableEntity, problem)
	}
	set := models.SharedSet{Handle: in.Handle, Data: db.NewJSON(in.Data)}
	if err := model.Create(r, &set); db.IsUniqueViolation(err) {
		return ErrorJSON(http.StatusUnprocessableEntity, "A set with the handle “"+in.Handle+"” already exists.")
	} else if err != nil {
		return web.Fail(err)
	}
	return CreatedEnvelope(set)
}

func (c *BlueprintsController) UpdateSet(r *web.Request) *web.Response {
	set, err := sharedSet(r)
	if err != nil {
		return web.Fail(err)
	}
	in, err := r.Bind[fieldsetPayload]()
	if err != nil {
		return web.Fail(err)
	}
	if problem := blueprint.CheckSharedSet(set.Handle, in.Data); problem != "" {
		return ErrorJSON(http.StatusUnprocessableEntity, problem)
	}
	if err := model.Update(r, &set, db.Values{"data": db.NewJSON(in.Data)}); err != nil {
		return web.Fail(err)
	}
	return Envelope(set)
}

func (c *BlueprintsController) DestroySet(r *web.Request) *web.Response {
	set, err := sharedSet(r)
	if err != nil {
		return web.Fail(err)
	}
	uses, err := blueprint.SharedSetUses(r, set.Handle)
	if err != nil {
		return web.Fail(err)
	}
	if len(uses) > 0 {
		return ErrorJSON(http.StatusUnprocessableEntity, "The set is used in "+strings.Join(uses, ", ")+".")
	}
	if err := model.Delete(r, &set); err != nil {
		return web.Fail(err)
	}
	return web.NoContent()
}
