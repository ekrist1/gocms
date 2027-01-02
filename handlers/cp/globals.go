package cp

import (
	"encoding/json"
	"maps"
	"slices"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/blueprint"
	"github.com/ekrist1/gocms/content"
	"github.com/ekrist1/gocms/models"
)

// --- Globals ---

type GlobalItem struct {
	Set     models.GlobalSet
	Names   []string // of its values
	Updated time.Time
}

type GlobalsPage struct {
	LayoutData
	Items []GlobalItem
	Form  CreateForm
}

func (c *Controller) GlobalsIndex(r *web.Request) *web.Response {
	return c.globalsPage(r, CreateForm{})
}

func (c *Controller) globalsPage(r *web.Request, form CreateForm) *web.Response {
	sets, err := model.Query[models.GlobalSet]().OrderBy("title").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	rows, err := content.GlobalsBySite(r, c.DefaultSite)
	if err != nil {
		return web.Fail(err)
	}
	items := make([]GlobalItem, 0, len(sets))
	for _, set := range sets {
		item := GlobalItem{Set: set, Updated: set.UpdatedAt}
		if row, ok := rows[set.Handle]; ok {
			item.Names = slices.Sorted(maps.Keys(row.Data.V))
			item.Updated = row.UpdatedAt
		}
		items = append(items, item)
	}
	return formPage("cms::cp.globals", GlobalsPage{LayoutData: c.layout(r, "Globals"), Items: items, Form: form}, form.Error)
}

func (c *Controller) GlobalStore(r *web.Request) *web.Response {
	var form CreateForm
	if err := r.BindInto(&form); err != nil {
		return web.Fail(err)
	}
	if form.Error = form.prepare(); form.Error != "" {
		return c.globalsPage(r, form)
	}
	gs := models.GlobalSet{Handle: form.Handle, Title: form.Title, Settings: db.NewJSON(map[string]any{})}
	if err := content.CreateGlobal(r, gs, c.DefaultSite, map[string]any{}); err != nil {
		if !db.IsUniqueViolation(err) {
			return web.Fail(err)
		}
		form.Error = "A global set with the handle “" + form.Handle + "” already exists."
		return c.globalsPage(r, form)
	}
	c.flash(r, "Global set \""+gs.Title+"\" created.")
	return web.Redirect(c.CPPrefix + "/globals/" + gs.Handle)
}

type GlobalEditPage struct {
	LayoutData
	Set       models.GlobalSet
	DataJSON  string
	Blueprint string // address of its form, for those who may change it
}

func (c *Controller) GlobalEdit(r *web.Request) *web.Response {
	set, err := model.Query[models.GlobalSet]().WhereEq("handle", r.PathValue("global")).First(r)
	if err != nil {
		return web.Fail(err)
	}
	row, err := c.globalRow(r, set.Handle)
	if err != nil {
		return web.Fail(err)
	}
	schema, err := blueprint.ForGlobal(r, set.Handle)
	if err != nil {
		return web.Fail(err)
	}
	if schema != nil {
		return c.globalPage(r, set, schema, row.Data.V, nil)
	}
	b, err := json.MarshalIndent(row.Data.V, "", "  ")
	if err != nil {
		return web.Fail(err)
	}
	page := GlobalEditPage{LayoutData: c.layout(r, set.Title), Set: set, DataJSON: string(b)}
	if page.Can("configure blueprints") {
		page.Blueprint = c.blueprintURL("globals", set.Handle)
	}
	return web.View("cms::cp.global_edit", page)
}

func (c *Controller) GlobalSave(r *web.Request) *web.Response {
	set, err := model.Query[models.GlobalSet]().WhereEq("handle", r.PathValue("global")).First(r)
	if err != nil {
		return web.Fail(err)
	}
	row, err := c.globalRow(r, set.Handle)
	if err != nil {
		return web.Fail(err)
	}
	schema, err := blueprint.ForGlobal(r, set.Handle)
	if err != nil {
		return web.Fail(err)
	}
	var form struct {
		FieldInput
		DataJSON string `json:"data_json"`
	}
	if err := r.BindInto(&form); err != nil {
		return web.Text("Invalid form. Check the field values and try again.").WithStatus(422)
	}
	data := map[string]any{}
	page := c.CPPrefix + "/globals/" + set.Handle
	if schema != nil {
		maps.Copy(data, models.CloneData(row.Data.V))
		errs, err := readRecord(r, form.FieldInput, schema, data, nil)
		if err != nil {
			return web.Fail(err)
		}
		if errs.HasErrors() {
			return c.globalPage(r, set, schema, data, errs)
		}
	} else if err := json.Unmarshal([]byte(form.DataJSON), &data); err != nil || data == nil {
		c.flashError(r, "The values must be a JSON object.")
		return web.Redirect(page)
	}
	if err := content.UpdateGlobal(r, set, row, "", data); err != nil {
		return web.Fail(err)
	}
	c.flash(r, set.Title+" saved.")
	return web.Redirect(page)
}
