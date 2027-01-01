package cp

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/str"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/bard"
	"github.com/ekrist1/gocms/blueprint"
	"github.com/ekrist1/gocms/handlers/frontend"
	"github.com/ekrist1/gocms/models"
	"github.com/ekrist1/gocms/panel"
)

// Controller handles all Control Panel (CP) pages rendered with Go html/template,
// Tailwind CSS, Alpine.js, and optional UI-SDK web components.
type Controller struct {
	Panel       *panel.Panel
	RenderEntry func(*web.Request, models.Entry, models.Collection) *web.Response
	// AssetImage gives the address of an asset in a smaller size.
	AssetImage func(ctx context.Context, container *models.AssetContainer, asset *models.AssetMeta, preset string) string
	// Templates and Layouts can be chosen for collections and entries.
	Templates []frontend.View
	Layouts   []frontend.View
	// SetRenderers are the functions that packages registered to show sets.
	SetRenderers   map[string]bard.SetRenderer
	CPPrefix       string
	APIPrefix      string
	DefaultSite    string
	DefaultDisk    string
	MaxUpload      int64
	SiteName       string
	UISDK          bool
	UISDKScriptURL string
	UISDKStyleURL  string
}

// LayoutData is shared by every Control Panel view.
type LayoutData = panel.Page

func (c *Controller) layout(r *web.Request, title string) LayoutData {
	return panel.NewPage(r, title)
}

func (c *Controller) flash(r *web.Request, msg string) {
	panel.Flash(r, msg)
}

func (c *Controller) flashError(r *web.Request, msg string) {
	panel.FlashError(r, msg)
}

// saveFailed returns to a form page. Duplicate handles are the user's to fix, so
// they get a message. Anything else is reported as an error.
func (c *Controller) saveFailed(r *web.Request, err error, path, duplicate string) *web.Response {
	if !db.IsUniqueViolation(err) {
		return web.Fail(err)
	}
	c.flashError(r, duplicate)
	return web.Redirect(c.CPPrefix + path)
}

// --- Auth ---

func (c *Controller) LoginForm(r *web.Request) *web.Response {
	if auth.Check(r) {
		return web.Redirect(c.CPPrefix)
	}
	return web.View("cms::cp.login", map[string]any{
		"SiteName":       c.SiteName,
		"CPPrefix":       c.CPPrefix,
		"UISDK":          c.UISDK,
		"UISDKScriptURL": c.UISDKScriptURL,
		"UISDKStyleURL":  c.UISDKStyleURL,
		"ErrorMsg":       func() string { v, _ := r.Session().Value[string]("cms_error"); return v }(),
	})
}

func (c *Controller) Login(r *web.Request) *web.Response {
	var form struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		Remember bool   `json:"remember"`
	}
	if err := r.BindInto(&form); err != nil {
		c.flashError(r, "Please enter a valid email and password.")
		return web.Redirect(c.CPPrefix + "/login")
	}

	if err := auth.Attempt(r, strings.ToLower(strings.TrimSpace(form.Email)), form.Password, form.Remember); err != nil {
		c.flashError(r, "Invalid credentials. Please try again.")
		return web.Redirect(c.CPPrefix + "/login")
	}

	if u := auth.User[models.User](r); u != nil {
		now := time.Now().UTC()
		_ = model.Update(r, u, db.Values{"last_login": &now})
	}
	return web.Redirect(c.CPPrefix)
}

func (c *Controller) Logout(r *web.Request) *web.Response {
	_ = auth.Logout(r)
	return web.Redirect(c.CPPrefix + "/login")
}

// --- Dashboard ---

type DashboardPage struct {
	LayoutData
	Counts struct {
		Collections int
		Entries     int
		Taxonomies  int
		Terms       int
		Assets      int
		Users       int
		Redirects   int
		Blueprints  int
	}
	RecentEntries []models.Entry
}

func (c *Controller) Dashboard(r *web.Request) *web.Response {
	page := DashboardPage{LayoutData: c.layout(r, "Dashboard")}
	page.Counts.Collections, _ = model.Query[models.Collection]().Count(r)
	page.Counts.Entries, _ = model.Query[models.Entry]().Count(r)
	page.Counts.Taxonomies, _ = model.Query[models.Taxonomy]().Count(r)
	page.Counts.Terms, _ = model.Query[models.Term]().Count(r)
	page.Counts.Assets, _ = model.Query[models.AssetMeta]().Count(r)
	page.Counts.Users, _ = model.Query[models.User]().Count(r)
	page.Counts.Redirects, _ = model.Query[models.Redirect]().Count(r)
	page.Counts.Blueprints, _ = model.Query[models.Blueprint]().Count(r)
	page.RecentEntries, _ = model.Query[models.Entry]().OrderByDesc("updated_at").Limit(8).Get(r)

	return web.View("cms::cp.dashboard", page)
}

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
	for _, col := range page.Collections {
		n, _ := model.Query[models.Entry]().WhereEq("collection", col.Handle).Count(r)
		page.EntryCounts[col.Handle] = n
		if n > 0 {
			if latest, err := model.Query[models.Entry]().WhereEq("collection", col.Handle).OrderByDesc("updated_at").First(r); err == nil {
				page.Updated[col.Handle] = latest.UpdatedAt
			}
		}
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
		for key, name := range form.Views.strings() {
			picker, ok := findPicker(c.collectionViews(r, col), key)
			if !ok || !picker.allows(name) {
				return web.Abort(422)
			}
			if key == "template" {
				settings.Template = name
			} else {
				settings.Layout = name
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

type EntriesPage struct {
	Site                     string
	Sites                    []string
	Depth                    map[string]int
	OrderItems, OrderEntries string
	Configure                bool
	LayoutData
	Collection models.Collection
	Entries    []models.Entry
	Blueprints []models.Blueprint
	Views      []viewPicker
}

func (c *Controller) EntriesIndex(r *web.Request) *web.Response {
	handle := r.PathValue("collection")
	col, err := model.Query[models.Collection]().WhereEq("handle", handle).First(r)
	if err != nil {
		return web.Fail(err)
	}
	page := EntriesPage{Configure: r.URL.Query().Get("settings") == "1", LayoutData: c.layout(r, col.Title), Collection: col, Site: c.DefaultSite}
	if col.Settings.V.Structure != nil {
		page.Sites, err = model.Query[models.Entry]().WhereEq("collection", handle).Distinct().Pluck[string](r, "site")
		if err != nil {
			return web.Fail(err)
		}
		if !slices.Contains(page.Sites, c.DefaultSite) {
			page.Sites = append(page.Sites, c.DefaultSite)
		}
		slices.Sort(page.Sites)
		if site := r.URL.Query().Get("site"); site != "" && slices.Contains(page.Sites, site) {
			page.Site = site
		}
		order, err := models.ReadOrder(r, &col, page.Site)
		if err != nil {
			return web.Fail(err)
		}
		page.Entries, page.Depth = order.Entries, order.Depth
		if r.URL.Query().Get("reorder") == "1" && page.Can("reorder entries") {
			items, err := json.Marshal(order.Items)
			if err != nil {
				return web.Fail(err)
			}
			page.OrderItems = string(items)
		}
	} else {
		page.Entries, err = model.Query[models.Entry]().WhereEq("collection", handle).OrderByDesc("updated_at").Get(r)
		if err != nil {
			return web.Fail(err)
		}
	}
	bps, err := model.Query[models.Blueprint]().WhereEq("namespace", "collections."+handle).OrderBy("handle").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	page.Blueprints = bps
	for i := range page.Entries {
		page.Entries[i].Status = page.Entries[i].ComputeStatus(&col, time.Now())
	}
	if page.OrderItems != "" {
		entries, err := json.Marshal(relatedEntries(page.Entries))
		if err != nil {
			return web.Fail(err)
		}
		page.OrderEntries = string(entries)
	}
	if page.Configure {
		page.Views = c.collectionViews(r, col)
	}
	return web.View("cms::cp.entries", page)
}

type revisionSummary struct {
	ID        int64
	Author    string
	Kind      string
	CreatedAt time.Time
}

type EntryFormPage struct {
	Revisions  []revisionSummary
	RevisionID string
	LayoutData
	FieldForm
	Collection models.Collection
	Entry      models.Entry
	IsNew      bool
	DateString string
	Views      []viewPicker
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
		Blueprint:  handle,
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

func entrySchema(r *web.Request, col models.Collection, handle string) (*blueprint.ResolvedSchema, error) {
	ns := "collections." + col.Handle
	bps, err := model.Query[models.Blueprint]().WhereEq("namespace", ns).OrderBy("id").Get(r)
	if err != nil {
		return nil, err
	}
	if len(bps) == 0 {
		return blueprint.Resolve(r, &models.Blueprint{Namespace: ns, Handle: col.Handle, Data: db.NewJSON(blueprint.DefaultEntryData(col.Title, col.Settings.V.Taxonomies...))})
	}
	for i := range bps {
		if bps[i].Handle == handle {
			return blueprint.Resolve(r, &bps[i])
		}
	}
	return blueprint.Resolve(r, &bps[0])
}

func (c *Controller) renderEntryForm(r *web.Request, col models.Collection, entry models.Entry, isNew bool, errs blueprint.ValidationErrors) *web.Response {
	schema, err := entrySchema(r, col, entry.Blueprint)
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
	response := web.View("cms::cp.entry_form", EntryFormPage{
		Revisions:  revisions,
		RevisionID: r.URL.Query().Get("revision"),
		LayoutData: c.layout(r, title),
		Collection: col,
		Entry:      entry,
		IsNew:      isNew,
		FieldForm:  form,
		DateString: dateStr,
		Views:      c.entryViews(r, entry, schema),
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
		Slug      string `json:"slug"`
		Published bool   `json:"published"`
		Date      string `json:"date"`
		Blueprint string `json:"blueprint"`
		FieldInput
		SEO   formValues `json:"seo"`
		Views formValues `json:"view"`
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
		maps.Copy(data, existing.Data.V)
	}

	errs := form.fill(data)
	if len(form.SEO) > 0 {
		seoMap := map[string]any{}
		if prev, ok := data["seo"].(map[string]any); ok {
			maps.Copy(seoMap, prev)
		}
		for k, v := range form.SEO.strings() {
			if strings.TrimSpace(v) != "" {
				seoMap[k] = strings.TrimSpace(v)
			} else {
				delete(seoMap, k)
			}
		}
		if len(seoMap) > 0 {
			data["seo"] = seoMap
		} else {
			delete(data, "seo")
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
	if bpHandle == "" {
		bpHandle = handle
	}

	schema, err := entrySchema(r, col, bpHandle)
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
	for key, name := range form.Views.strings() {
		picker, ok := findPicker(c.entryViews(r, existing, schema), key)
		if !ok || !picker.allows(name) {
			return web.Abort(422)
		}
		if name == "" {
			delete(data, key)
		} else {
			data[key] = name
		}
	}
	badInput := errs.HasErrors()
	if err := blueprint.Check(r, schema, data, errs); err != nil {
		return web.Fail(err)
	}
	entry := existing
	if !isUpdate {
		entry.ID = uuid.NewString()
		entry.Site = c.DefaultSite
		entry.Collection = handle
	}
	entry.Data = db.NewJSON(data)
	entry.Blueprint = bpHandle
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
		return c.RenderEntry(r, entry, col).WithHeader("Cache-Control", "private, no-store").WithHeader("X-Robots-Tag", "noindex")
	}
	validationData := maps.Clone(data)
	validationData["slug"] = slug
	validationData["published"] = form.Published
	validationData["date"] = form.Date
	errs.Add(blueprint.ValidateData(schema, validationData))
	if errs.HasErrors() {
		entry.Slug = form.Slug
		return c.renderEntryForm(r, col, entry, !isUpdate, errs)
	}
	working := form.Intent == "working"
	if working && (!isUpdate || !col.Settings.V.Revisions) {
		return web.Abort(422)
	}
	rev, err := models.SaveEntry(r, &col, &entry, !isUpdate, working, auth.User[models.User](r).Name)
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

func slugify(s string) string {
	s = strings.ToLower(str.ASCII(strings.TrimSpace(s)))
	var sb strings.Builder
	prevDash := false
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			sb.WriteRune(r)
			prevDash = false
		} else if !prevDash && sb.Len() > 0 {
			sb.WriteByte('-')
			prevDash = true
		}
	}
	return strings.Trim(sb.String(), "-")
}

// EntryOrder saves one site's complete entry hierarchy.
func (c *Controller) EntryOrder(r *web.Request) *web.Response {
	var in struct {
		Site  string            `json:"site"`
		Items []models.TreeNode `json:"items"`
	}
	if err := r.BindInto(&in); err != nil || in.Items == nil {
		return web.Abort(422)
	}
	if in.Site == "" {
		in.Site = c.DefaultSite
	}
	if _, err := models.SaveOrder(r, r.PathValue("collection"), in.Site, in.Items); err != nil {
		if errors.Is(err, models.ErrStructure) || errors.Is(err, models.ErrRouteConflict) || errors.Is(err, models.ErrInvalidRoute) {
			return web.JSON(map[string]string{"message": err.Error()}).WithStatus(422)
		}
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"items": in.Items})
}
