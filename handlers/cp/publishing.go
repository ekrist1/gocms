package cp

import (
	"errors"
	"maps"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/blueprint"
	"github.com/ekrist1/gocms/content"
	"github.com/ekrist1/gocms/models"
	"github.com/ekrist1/gocms/panel"
	"github.com/ekrist1/gocms/search"
)

type revisionSummary struct {
	ID        int64
	Author    string
	Kind      string
	CreatedAt time.Time
}

type EntryFormPage struct {
	ExtraTabs, Sidebar []fragment
	Actions            []panel.Action
	Revisions          []revisionSummary
	RevisionID         string
	LayoutData
	FieldForm
	Collection        models.Collection
	Entry             models.Entry
	IsNew             bool
	ExcludeFromSearch bool
	DateString        string
	Views             []viewPicker
}

func (c *Controller) EntryCreate(r *web.Request) *web.Response {
	handle := r.PathValue("collection")
	col, err := model.Query[models.Collection]().WhereEq("handle", handle).First(r)
	if err != nil {
		return web.Fail(err)
	}
	now := time.Now().UTC()
	entry := models.Entry{
		Site:       c.DefaultSite,
		Published:  col.Settings.V.DefaultPublishState,
		Collection: handle,
		Blueprint:  "",
		Date:       &now,
		Data:       db.NewJSON(map[string]any{}),
	}
	if bp := r.URL.Query().Get("blueprint"); bp != "" {
		entry.Blueprint = bp
	}
	return c.renderEntryForm(r, col, entry, true, nil)
}

func (c *Controller) EntryEdit(r *web.Request) *web.Response {
	handle := r.PathValue("collection")
	col, err := model.Query[models.Collection]().WhereEq("handle", handle).First(r)
	if err != nil {
		return web.Fail(err)
	}
	entry, err := model.Find[models.Entry](r, r.PathValue("entry"))
	if err != nil {
		return web.Fail(err)
	}
	if entry.Collection != handle {
		return web.Abort(404)
	}
	if id := r.URL.Query().Get("revision"); id != "" {
		if !loadRevision(r, col, &entry, id) {
			return web.Abort(404)
		}
	}
	return c.renderEntryForm(r, col, entry, false, nil)
}

func loadRevision(r *web.Request, col models.Collection, e *models.Entry, id string) bool {
	if !col.Settings.V.Revisions {
		return false
	}
	rev, err := model.Query[models.EntryRevision]().WhereEq("entry_id", e.ID).WhereEq("collection", col.Handle).WhereEq("id", id).First(r)
	if err != nil {
		return false
	}
	rev.Apply(e)
	return true
}

func excludedFromSearch(r *web.Request, entry models.Entry) (bool, error) {
	data, err := entry.ResolvedData(r)
	excluded, _ := data[search.ExclusionKey].(bool)
	return excluded, err
}

func (c *Controller) renderEntryForm(r *web.Request, col models.Collection, entry models.Entry, isNew bool, errs blueprint.ValidationErrors) *web.Response {
	schema, err := content.Schema(r, col, entry.Blueprint)
	if errors.Is(err, content.ErrBlueprint) {
		return web.Abort(422)
	}
	if err != nil {
		return web.Fail(err)
	}
	if isNew {
		entry.Blueprint = schema.Handle
	}
	form, err := c.fieldForm(r, schema, entry.Data.V, entry.Field, entry.Site, errs, "slug", "published", "date")
	if err != nil {
		return web.Fail(err)
	}

	dateStr := ""
	if entry.Date != nil {
		dateStr = entry.Date.Format("2006-01-02")
	}
	views, err := c.entryViews(r, col, entry, schema)
	if err != nil {
		return web.Fail(err)
	}
	title := "New " + col.Title + " Entry"
	if !isNew {
		title = "Edit: " + entry.Title()
	}

	var revisions []revisionSummary
	if !isNew && col.Settings.V.Revisions {
		revisions, err = model.Query[models.EntryRevision]().WhereEq("entry_id", entry.ID).OrderByDesc("id").Select("id", "kind", "author", "created_at").Get[revisionSummary](r)
		if err != nil {
			return web.Fail(err)
		}
	}
	layout := c.layout(r, title)
	tabs, err := c.fragments(r, layout, panel.EntryTab, entry)
	if err != nil {
		return web.Fail(err)
	}
	sidebar, err := c.fragments(r, layout, panel.EntrySidebar, entry)
	if err != nil {
		return web.Fail(err)
	}
	excluded, err := excludedFromSearch(r, entry)
	if err != nil {
		return web.Fail(err)
	}
	response := web.View("cms::cp.entry_form", EntryFormPage{
		ExcludeFromSearch: excluded,
		ExtraTabs:         tabs, Sidebar: sidebar, Actions: c.Panel.Actions(layout, false),
		Revisions:  revisions,
		RevisionID: r.URL.Query().Get("revision"),
		LayoutData: layout,
		Collection: col,
		Entry:      entry,
		IsNew:      isNew,
		FieldForm:  form,
		DateString: dateStr,
		Views:      views,
	})
	if errs.HasErrors() {
		return response.WithStatus(422)
	}
	return response
}

func (c *Controller) EntrySave(r *web.Request) *web.Response {
	return c.submitEntry(r, false)
}

func (c *Controller) EntryPreview(r *web.Request) *web.Response {
	return c.submitEntry(r, true)
}

func (c *Controller) submitEntry(r *web.Request, preview bool) *web.Response {
	handle := r.PathValue("collection")
	entryID := r.PathValue("entry")

	col, err := model.Query[models.Collection]().WhereEq("handle", handle).First(r)
	if err != nil {
		return web.Fail(err)
	}

	var form struct {
		Intent    string `json:"intent"`
		Version   *int64 `json:"version"`
		Slug      string `json:"slug"`
		Published bool   `json:"published"`
		Exclude   bool   `json:"exclude_from_search"`
		Date      string `json:"date"`
		Blueprint string `json:"blueprint"`
		FieldInput
		Extensions map[string]formValues `json:"extension"`
		Views      formValues            `json:"view"`
	}
	if err := r.BindInto(&form); err != nil {
		// Avoid flashing the full editor payload into a cookie on malformed submissions.
		return web.Text("Invalid entry form. Check the field values and try again.").WithStatus(422)
	}

	var existing models.Entry
	isUpdate := entryID != ""
	data := map[string]any{}
	if isUpdate {
		existing, err = model.Find[models.Entry](r, entryID)
		if err != nil {
			return web.Fail(err)
		}
		if existing.Collection != handle {
			return web.Abort(404)
		}
		if id := r.URL.Query().Get("revision"); id != "" {
			if !loadRevision(r, col, &existing, id) {
				return web.Abort(404)
			}
		}
		maps.Copy(data, models.CloneData(existing.Data.V))
	}

	errs := form.fill(data)
	if existing.OriginID != nil {
		// Keep inheriting on unrelated edits. An explicit false overrides an excluded origin.
		excluded, err := excludedFromSearch(r, existing)
		if err != nil {
			return web.Fail(err)
		}
		if form.Exclude != excluded {
			data[search.ExclusionKey] = form.Exclude
		}
	} else if form.Exclude {
		data[search.ExclusionKey] = true
	} else {
		delete(data, search.ExclusionKey)
	}
	if len(form.Extensions) > 0 {
		layout := c.layout(r, "")
		for _, at := range []panel.Placement{panel.EntryTab, panel.EntrySidebar} {
			for _, component := range c.Panel.Components(layout, at) {
				if values, ok := form.Extensions[component.Handle]; ok && component.Apply != nil {
					if err := component.Apply(r, data, values); err != nil {
						errs[component.Handle] = []string{err.Error()}
						raw := map[string]any{}
						for k, v := range values.strings() {
							raw[k] = v
						}
						data[component.Handle] = raw
					}
				}
			}
		}
	}
	slug := strings.TrimSpace(form.Slug)
	if slug == "" {
		if t, ok := data["title"].(string); ok {
			slug = slugify(t)
		}
	}
	if slug == "" {
		slug = "untitled"
	}

	var entryDate *time.Time
	if strings.TrimSpace(form.Date) != "" {
		if isUpdate && existing.Date != nil && existing.Date.Format("2006-01-02") == form.Date {
			entryDate = existing.Date
		} else if t, err := time.Parse("2006-01-02", strings.TrimSpace(form.Date)); err == nil {
			entryDate = &t
		} else {
			errs["date"] = []string{"Enter a valid publish date."}
		}
	} else if col.Settings.V.Dated {
		now := time.Now().UTC()
		entryDate = &now
	}

	bpHandle := form.Blueprint
	if bpHandle == "" && isUpdate {
		bpHandle = existing.Blueprint
	}

	schema, err := content.Schema(r, col, bpHandle)
	if errors.Is(err, content.ErrBlueprint) {
		return web.Abort(422)
	}
	if err != nil {
		return web.Fail(err)
	}
	if !isUpdate && form.Blueprint != "" && bpHandle != schema.Handle {
		return web.Abort(422)
	}
	if isUpdate && existing.Blueprint != "" && existing.Blueprint != bpHandle {
		return web.Abort(422)
	}
	bpHandle = schema.Handle
	if isUpdate && existing.Blueprint != "" {
		bpHandle = existing.Blueprint
	}
	form.convert(schema, data, errs)
	access := existing.Access
	pickers, err := c.entryViews(r, col, existing, schema)
	if err != nil {
		return web.Fail(err)
	}
	for key, name := range form.Views.strings() {
		picker, ok := findPicker(pickers, key)
		if !ok || !picker.allows(name) {
			return web.Abort(422)
		}
		if key == "access" {
			access = strings.Join(models.ParseAccess(name), ",")
		} else if name == "" {
			delete(data, key)
		} else {
			data[key] = name
		}
	}
	badInput := errs.HasErrors()
	if preview {
		if err := blueprint.Check(r, schema, data, errs); err != nil {
			return web.Fail(err)
		}
	}
	entry := existing
	if form.Version != nil {
		entry.Version = *form.Version
	}
	if !isUpdate {
		entry.ID = uuid.NewString()
		entry.Site = c.DefaultSite
		entry.Collection = handle
	}
	entry.Data = db.NewJSON(data)
	entry.Blueprint = bpHandle
	entry.Access = access
	entry.Date = entryDate
	entry.Slug = slug
	entry.Published = form.Published
	entry.Status = entry.ComputeStatus(&col, time.Now().UTC())
	entry.URI = entry.ComputeURI(&col)
	if preview {
		if badInput {
			return web.Abort(422)
		}
		// Leave refused values out, so that templates only get checked ones.
		errs.Remove(data)
		if name := r.URL.Query().Get("component"); name != "" {
			layout := c.layout(r, "")
			for _, at := range []panel.Placement{panel.EntryTab, panel.EntrySidebar} {
				for _, component := range c.Panel.Components(layout, at) {
					if component.Handle == name && component.Preview != nil {
						return component.Preview(r, entry).WithHeader("Cache-Control", "private, no-store")
					}
				}
			}
			return web.Abort(404)
		}
		return c.RenderEntry(r, entry, col).WithHeader("Cache-Control", "private, no-store").WithHeader("X-Robots-Tag", "noindex")
	}
	if errs.HasErrors() {
		entry.Slug = form.Slug
		return c.renderEntryForm(r, col, entry, !isUpdate, errs)
	}
	working := form.Intent == "working"
	if working && (!isUpdate || !col.Settings.V.Revisions) {
		return web.Abort(422)
	}
	rev, err := content.Save(r, &entry, content.Change{Create: !isUpdate, Working: working, Author: auth.User[models.User](r).Name})
	if errors.Is(err, models.ErrConflict) {
		return web.Text(err.Error()).WithStatus(409)
	}
	if rejected, ok := errors.AsType[models.Rejection](err); ok {
		entry.Slug = form.Slug
		return c.renderEntryForm(r, col, entry, !isUpdate, blueprint.ValidationErrors(rejected))
	}
	if errors.Is(err, models.ErrRouteConflict) || errors.Is(err, models.ErrInvalidRoute) {
		errs["slug"] = []string{err.Error()}
		return c.renderEntryForm(r, col, entry, !isUpdate, errs)
	}
	if err != nil {
		return web.Fail(err)
	}
	path := c.CPPrefix + "/collections/" + handle + "/entries/" + entry.ID
	if working {
		c.flash(r, "Working copy saved. The current entry is unchanged.")
		return web.Redirect(path + "?revision=" + strconv.FormatInt(rev.ID, 10))
	}
	c.flash(r, "Entry saved.")
	return web.Redirect(path)
}

func (c *Controller) EntryDelete(r *web.Request) *web.Response {
	handle := r.PathValue("collection")
	entry, err := model.Find[models.Entry](r, r.PathValue("entry"))
	if err != nil {
		return web.Fail(err)
	}
	if entry.Collection != handle {
		return web.Abort(404)
	}
	if err := models.DeleteEntry(r, &entry); err != nil {
		if errors.Is(err, models.ErrRouteConflict) || errors.Is(err, models.ErrInvalidRoute) {
			c.flashError(r, "Cannot promote the child entries: "+err.Error())
			return web.Redirect(c.CPPrefix + "/collections/" + handle)
		}
		return web.Fail(err)
	}
	c.flash(r, "Entry deleted.")
	return web.Redirect(c.CPPrefix + "/collections/" + handle)
}
