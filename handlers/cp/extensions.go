package cp

import (
	"context"
	"errors"
	"html/template"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/view"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/models"
	"github.com/ekrist1/gocms/panel"
)

type fragment struct {
	Handle, Label string
	Index         int
	HTML          template.HTML
}

func (c *Controller) fragments(r *web.Request, page panel.Page, at panel.Placement, e models.Entry) ([]fragment, error) {
	var out []fragment
	for i, component := range c.Panel.Components(page, at) {
		var data any = e
		if component.Data != nil {
			v, err := component.Data(r, e)
			if err != nil {
				return nil, err
			}
			data = v
		}
		html, err := view.Render(r, component.View, data)
		if err != nil {
			return nil, err
		}
		out = append(out, fragment{component.Handle, component.Label, -1 - i, template.HTML(html)})
	}
	return out, nil
}

func (c *Controller) EntryAction(r *web.Request) *web.Response {
	var form struct {
		IDs    []string `json:"ids"`
		Action string   `json:"action"`
	}
	if r.BindInto(&form) != nil {
		return web.Abort(422)
	}
	id := r.PathValue("entry")
	if id != "" {
		form.IDs = []string{id}
	}
	if len(form.IDs) == 0 || len(form.IDs) > 100 {
		return web.Abort(422)
	}
	handle := r.PathValue("collection")
	for _, a := range c.Panel.Actions(c.layout(r, ""), id == "") {
		if a.Handle != form.Action {
			continue
		}
		err := db.Transaction(r, func(ctx context.Context) error {
			// Acquire locks in publishing order to avoid deadlocks with ordinary saves.
			if _, err := model.Query[models.Collection]().WhereEq("handle", handle).LockForUpdate().First(ctx); err != nil {
				return err
			}
			entries, err := model.Query[models.Entry]().WhereEq("collection", handle).WhereIn("id", form.IDs).OrderBy("id").LockForUpdate().Get(ctx)
			if err != nil {
				return err
			}
			if len(entries) != len(form.IDs) {
				return errSelection
			}
			return a.Run(ctx, entries)
		})
		if err == errSelection {
			return web.Abort(422)
		}
		if err != nil {
			return web.Fail(err)
		}
		return web.Redirect(c.CPPrefix + "/collections/" + handle)
	}
	return web.Abort(403)
}

var errSelection = errors.New("invalid entry selection")
