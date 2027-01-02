package cp

import (
	"encoding/json"
	"errors"
	"maps"
	"regexp"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/blueprint"
	"github.com/ekrist1/gocms/field"
	"github.com/ekrist1/gocms/handlers/frontend"
	"github.com/ekrist1/gocms/models"
)

// --- Blueprints & Fieldsets ---

type definition struct {
	ID                             int64
	Kind, Namespace, Handle, Title string
	Data                           map[string]any
}

type BlueprintsPage struct {
	LayoutData
	Kind        string
	Catalog     string
	Containers  string // JSON, for the builder
	Types       string // JSON, for the builder
	ShownSets   string // JSON, the sets that have a template or function
	Collections []models.Collection
	Taxonomies  []models.Taxonomy
}

func (c *Controller) BlueprintsIndex(r *web.Request) *web.Response {
	page := BlueprintsPage{LayoutData: c.layout(r, "Blueprints"), Kind: "Blueprint"}
	switch r.URL.Query().Get("kind") {
	case "fieldset":
		page.Title, page.Kind = "Fieldsets", "Fieldset"
	case "set":
		page.Title, page.Kind = "Sets", "Set"
	}
	var err error
	if page.Collections, err = model.Query[models.Collection]().OrderBy("title").Get(r); err != nil {
		return web.Fail(err)
	}
	if page.Taxonomies, err = model.Query[models.Taxonomy]().OrderBy("title").Get(r); err != nil {
		return web.Fail(err)
	}
	containers, err := model.Query[models.AssetContainer]().OrderBy("title").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	choices := []map[string]string{}
	for _, c := range containers {
		choices = append(choices, map[string]string{"handle": c.Handle, "title": c.Title})
	}
	encoded, err := json.Marshal(choices)
	if err != nil {
		return web.Fail(err)
	}
	page.Containers = string(encoded)
	types := []map[string]any{}
	for _, t := range field.From(r).All() {
		settings := t.Settings
		if settings == nil {
			settings = []field.Setting{}
		}
		types = append(types, map[string]any{"handle": t.Handle, "label": t.Label, "icon": t.Icon, "description": t.Description, "settings": settings})
	}
	if encoded, err = json.Marshal(types); err != nil {
		return web.Fail(err)
	}
	page.Types = string(encoded)
	bps, err := model.Query[models.Blueprint]().OrderBy("namespace").OrderBy("handle").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	sets, err := model.Query[models.Fieldset]().OrderBy("handle").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	items := []definition{}
	namespaces := map[string]bool{}
	for _, bp := range bps {
		namespaces[bp.Namespace] = true
		items = append(items, definition{bp.ID, "Blueprint", bp.Namespace, bp.Handle, bp.Title(), bp.Data.V})
	}
	// Show the same built-in forms that editors see, without writing on a GET.
	for _, col := range page.Collections {
		ns := "collections." + col.Handle
		if !namespaces[ns] {
			items = append(items, definition{0, "Blueprint", ns, col.Handle, col.Title, blueprint.DefaultEntryData(col.Title, col.Settings.V.Taxonomies...)})
		}
	}
	for _, tax := range page.Taxonomies {
		ns := "taxonomies." + tax.Handle
		if !namespaces[ns] {
			items = append(items, definition{0, "Blueprint", ns, tax.Handle, tax.Title, blueprint.DefaultTermData(tax.Title)})
		}
	}
	globals, err := model.Query[models.GlobalSet]().OrderBy("title").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	for _, set := range globals {
		if slices.ContainsFunc(bps, func(bp models.Blueprint) bool { return bp.Namespace == "globals" && bp.Handle == set.Handle }) {
			continue
		}
		row, err := c.globalRow(r, set.Handle)
		if err != nil {
			return web.Fail(err)
		}
		items = append(items, definition{0, "Blueprint", "globals", set.Handle, set.Title, blueprint.DefaultGlobalData(set.Title, row.Data.V)})
	}
	for _, fs := range sets {
		items = append(items, definition{fs.ID, "Fieldset", "", fs.Handle, fs.Title(), fs.Data.V})
	}
	shared, err := model.Query[models.SharedSet]().OrderBy("handle").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	for _, set := range shared {
		items = append(items, definition{set.ID, "Set", "", set.Handle, set.Title(), set.Data.V})
	}
	catalog, err := json.Marshal(items)
	if err != nil {
		return web.Fail(err)
	}
	page.Catalog = string(catalog)
	shown := []string{}
	for _, handle := range setHandles(items) {
		if c.SetRenderers[handle] != nil || frontend.SetView(r, handle) != "" {
			shown = append(shown, handle)
		}
	}
	if encoded, err = json.Marshal(shown); err != nil {
		return web.Fail(err)
	}
	page.ShownSets = string(encoded)
	return web.View("cms::cp.blueprints", page)
}

// setHandles returns the handles of every set in the definitions.
func setHandles(items []definition) []string {
	found := map[string]bool{}
	var walk func(v any)
	walk = func(v any) {
		switch v := v.(type) {
		case map[string]any:
			if sets, ok := v["sets"].(map[string]any); ok {
				for handle := range sets {
					found[handle] = true
				}
			}
			for _, inner := range v {
				walk(inner)
			}
		case []any:
			for _, inner := range v {
				walk(inner)
			}
		}
	}
	for _, item := range items {
		if item.Kind == "Set" {
			found[item.Handle] = true
		}
		walk(item.Data)
	}
	return slices.Sorted(maps.Keys(found))
}

var definitionHandle = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

func (c *Controller) BlueprintSave(r *web.Request) *web.Response {
	var form struct {
		ID        int64  `json:"id"`
		Kind      string `json:"kind"`
		Namespace string `json:"namespace"`
		Handle    string `json:"handle"`
		DataJSON  string `json:"data_json"`
	}
	if err := r.BindInto(&form); err != nil {
		return web.Fail(err)
	}
	var data map[string]any
	if json.Unmarshal([]byte(form.DataJSON), &data) != nil || data == nil {
		return web.Abort(422)
	}
	handle := strings.TrimSpace(form.Handle)
	ns := strings.TrimSpace(form.Namespace)
	if form.ID == 0 && !definitionHandle.MatchString(handle) {
		return web.Abort(422)
	}
	var err error
	if form.Kind == "Set" {
		set := models.SharedSet{Handle: handle, Data: db.NewJSON(data)}
		if form.ID > 0 {
			if set, err = model.Find[models.SharedSet](r, form.ID); err != nil {
				return web.Fail(err)
			}
		}
		if blueprint.CheckSharedSet(set.Handle, data) != "" {
			return web.Abort(422)
		}
		if form.ID > 0 {
			err = model.Update(r, &set, db.Values{"data": db.NewJSON(data)})
		} else if err = model.Create(r, &set); db.IsUniqueViolation(err) {
			// The editor may be about to use it in place of a set of the same name.
			return web.Abort(422)
		}
	} else if form.Kind == "Fieldset" {
		if _, ok := data["fields"].([]any); !ok {
			return web.Abort(422)
		}
		fs := models.Fieldset{Handle: handle, Data: db.NewJSON(data)}
		if form.ID > 0 {
			fs, err = model.Find[models.Fieldset](r, form.ID)
			if err == nil {
				err = model.Update(r, &fs, db.Values{"data": db.NewJSON(data)})
			}
		} else {
			err = model.Create(r, &fs)
		}
	} else {
		bp := models.Blueprint{Handle: handle, Namespace: ns}
		if form.ID > 0 {
			bp, err = model.Find[models.Blueprint](r, form.ID)
			if err != nil {
				return web.Fail(err)
			}
		}
		candidate := bp
		candidate.Data = db.NewJSON(data)
		if problem := blueprint.CheckDefinition(r, candidate); problem != nil {
			if errors.Is(problem, blueprint.ErrDefinition) {
				return web.Text(problem.Error()).WithStatus(422)
			}
			return web.Fail(problem)
		}
		if form.ID > 0 {
			err = model.Update(r, &bp, db.Values{"data": candidate.Data})
		} else {
			err = model.Create(r, &candidate)
		}
	}
	if err != nil {
		return c.saveFailed(r, err, "/blueprints", "A "+strings.ToLower(form.Kind)+" with the handle “"+handle+"” already exists.")
	}
	c.flash(r, "Changes saved.")
	return web.Redirect(c.CPPrefix + "/blueprints")
}

// SharedSetDelete removes a shared set that nothing uses.
func (c *Controller) SharedSetDelete(r *web.Request) *web.Response {
	set, err := model.Query[models.SharedSet]().WhereEq("handle", r.PathValue("set")).First(r)
	if err != nil {
		return web.Fail(err)
	}
	uses, err := blueprint.SharedSetUses(r, set.Handle)
	if err != nil {
		return web.Fail(err)
	}
	if len(uses) > 0 {
		c.flashError(r, "“"+set.Title()+"” is used in "+strings.Join(uses, ", ")+". Remove it there first.")
	} else {
		if err := model.Delete(r, &set); err != nil {
			return web.Fail(err)
		}
		c.flash(r, "Set deleted.")
	}
	return web.Redirect(c.CPPrefix + "/blueprints?kind=set")
}
