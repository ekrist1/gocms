package cp

import (
	"errors"
	"maps"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/blueprint"
	"github.com/ekrist1/gocms/models"
)

// --- Collections & Entries ---

// CreateForm is what was typed in a dialog that creates something. With an Error
// the dialog is open when the page loads.
type CreateForm struct {
	Error     string `json:"-"`
	Title     string `json:"title"`
	Handle    string `json:"handle"`
	Route     string `json:"route"`
	Template  string `json:"template"`
	Revisions bool   `json:"revisions"`
	Dated     bool   `json:"dated"`
}

// prepare tidies the title and handle, and returns what is wrong with them.
func (f *CreateForm) prepare() string {
	f.Title = strings.TrimSpace(f.Title)
	f.Handle = strings.ToLower(strings.TrimSpace(f.Handle))
	if f.Handle == "" {
		f.Handle = slugify(f.Title)
	}
	switch {
	case f.Title == "":
		return "Enter a title."
	case !definitionHandle.MatchString(f.Handle):
		return "Use letters, digits, hyphens or underscores for the handle."
	}
	return ""
}

type CollectionsPage struct {
	LayoutData
	Collections []models.Collection
	EntryCounts map[string]int
	// Updated has the time of the latest change to an entry, by collection.
	Updated map[string]time.Time
	Form    CreateForm
}

func (c *Controller) CollectionsIndex(r *web.Request) *web.Response {
	return c.collectionsPage(r, CreateForm{})
}

func (c *Controller) collectionsPage(r *web.Request, form CreateForm) *web.Response {
	collections, err := model.Query[models.Collection]().OrderBy("title").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	page := CollectionsPage{
		LayoutData:  c.layout(r, "Collections"),
		Collections: collections,
		EntryCounts: map[string]int{},
		Updated:     map[string]time.Time{},
		Form:        form,
	}
	stats, err := db.Table("entries").SelectRaw("collection as handle, count(*) as total, max(updated_at) as updated").GroupBy("collection").Get[struct {
		Handle  string
		Total   int
		Updated time.Time
	}](r)
	if err != nil {
		return web.Fail(err)
	}
	for _, stat := range stats {
		page.EntryCounts[stat.Handle] = stat.Total
		page.Updated[stat.Handle] = stat.Updated
	}
	return formPage("cms::cp.collections", page, form.Error)
}

func (c *Controller) CollectionStore(r *web.Request) *web.Response {
	var form CreateForm
	if err := r.BindInto(&form); err != nil {
		return web.Fail(err)
	}
	form.Error = form.prepare()
	title, handle, route := form.Title, form.Handle, strings.TrimSpace(form.Route)
	if route == "" {
		route = "/" + handle + "/{slug}"
	}
	if form.Error == "" && !models.ValidRoute(route) {
		form.Error = models.ErrInvalidRoute.Error()
	}
	if form.Error != "" {
		return c.collectionsPage(r, form)
	}
	col := models.Collection{
		Handle: handle,
		Title:  title,
		Settings: db.NewJSON(models.CollectionSettings{
			Routes:              map[string]string{c.DefaultSite: route},
			Revisions:           form.Revisions,
			Dated:               form.Dated,
			Template:            strings.TrimSpace(form.Template),
			DefaultPublishState: true,
			SortField:           "date",
			SortDir:             "desc",
		}),
	}
	if err := model.Create(r, &col); err != nil {
		if !db.IsUniqueViolation(err) {
			return web.Fail(err)
		}
		form.Error = "A collection with the handle “" + handle + "” already exists."
		return c.collectionsPage(r, form)
	}

	// Create a default Statamic blueprint with Title + Bard Content + SEO fields
	bp := models.Blueprint{
		Namespace: "collections." + handle,
		Handle:    handle,
		Data:      db.NewJSON(blueprint.DefaultEntryData(title)),
	}
	if err := model.Create(r, &bp); err != nil {
		return web.Fail(err)
	}

	c.flash(r, "Collection \""+title+"\" created.")
	return web.Redirect(c.CPPrefix + "/collections/" + handle)
}

func (c *Controller) CollectionSettings(r *web.Request) *web.Response {
	handle := r.PathValue("collection")
	col, err := model.Query[models.Collection]().WhereEq("handle", handle).First(r)
	if err != nil {
		return web.Fail(err)
	}
	var form struct {
		Route          string `json:"route"`
		Revisions      bool   `json:"revisions"`
		Title          string `json:"title"`
		Dated          bool   `json:"dated"`
		DefaultPublish bool   `json:"default_publish"`
		Configure      bool   `json:"configure"`
		Orderable      bool   `json:"orderable"`
		MaxDepth       int    `json:"max_depth"`
		ExpectRoot     bool   `json:"expect_root"`
		// Blank values arrive as null, so a map tells "Default" from "not on the form".
		Views formValues `json:"view"`
	}
	if err := r.BindInto(&form); err != nil {
		return web.Fail(err)
	}
	settings := col.Settings.V
	settings.Routes = maps.Clone(settings.Routes)
	if settings.Routes == nil {
		settings.Routes = map[string]string{}
	}
	settings.Routes[c.DefaultSite] = strings.TrimSpace(form.Route)
	settings.Revisions = form.Revisions
	title := col.Title
	if form.Configure {
		title = strings.TrimSpace(form.Title)
		if title == "" {
			c.flashError(r, "Enter a collection title.")
			return web.Redirect(c.CPPrefix + "/collections/" + handle + "?settings=1")
		}
		settings.Structure = nil
		if form.Orderable {
			settings.Structure = &models.CollectionStructure{MaxDepth: form.MaxDepth, ExpectsRoot: form.ExpectRoot}
		}
		settings.Dated = form.Dated
		settings.DefaultPublishState = form.DefaultPublish
		pickers, err := c.collectionViews(r, col)
		if err != nil {
			return web.Fail(err)
		}
		for key, name := range form.Views.strings() {
			picker, ok := findPicker(pickers, key)
			if !ok || !picker.allows(name) {
				return web.Abort(422)
			}
			switch key {
			case "template":
				settings.Template = name
			case "layout":
				settings.Layout = name
			case "access":
				settings.Access = strings.Join(models.ParseAccess(name), ",")
			}
		}
	}
	if err := models.UpdateCollection(r, &col, title, settings); err != nil {
		if !errors.Is(err, models.ErrStructure) && !errors.Is(err, models.ErrRouteConflict) && !errors.Is(err, models.ErrInvalidRoute) {
			return web.Fail(err)
		}
		c.flashError(r, err.Error())
	} else {
		c.flash(r, "Collection settings saved.")
	}
	return web.Redirect(c.CPPrefix + "/collections/" + handle)
}
