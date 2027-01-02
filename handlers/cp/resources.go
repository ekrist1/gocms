package cp

import (
	"database/sql"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/assets"
	"github.com/ekrist1/gocms/blueprint"
	"github.com/ekrist1/gocms/field"
	"github.com/ekrist1/gocms/handlers/frontend"
	"github.com/ekrist1/gocms/models"
	"github.com/ekrist1/gocms/seo"
)

// --- Taxonomies & Terms ---

type TaxonomiesPage struct {
	LayoutData
	Taxonomies []models.Taxonomy
	TermCounts map[string]int
	// Updated has the time of the latest change to a term, by taxonomy.
	Updated map[string]time.Time
	Form    CreateForm
}

func (c *Controller) TaxonomiesIndex(r *web.Request) *web.Response {
	return c.taxonomiesPage(r, CreateForm{})
}

func (c *Controller) taxonomiesPage(r *web.Request, form CreateForm) *web.Response {
	taxonomies, err := model.Query[models.Taxonomy]().OrderBy("title").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	page := TaxonomiesPage{
		LayoutData: c.layout(r, "Taxonomies"),
		Taxonomies: taxonomies,
		TermCounts: map[string]int{},
		Updated:    map[string]time.Time{},
		Form:       form,
	}
	for _, t := range page.Taxonomies {
		n, err := model.Query[models.Term]().WhereEq("taxonomy", t.Handle).Count(r)
		if err != nil {
			return web.Fail(err)
		}
		page.TermCounts[t.Handle] = n
		if n > 0 {
			latest, err := model.Query[models.Term]().WhereEq("taxonomy", t.Handle).OrderByDesc("updated_at").First(r)
			if err != nil {
				return web.Fail(err)
			}
			page.Updated[t.Handle] = latest.UpdatedAt
		}
	}
	return formPage("cms::cp.taxonomies", page, form.Error)
}

// formPage shows a page again when its form was refused.
func formPage(view string, page any, problem string) *web.Response {
	res := web.View(view, page)
	if problem != "" {
		res = res.WithStatus(http.StatusUnprocessableEntity)
	}
	return res
}

func (c *Controller) TaxonomyStore(r *web.Request) *web.Response {
	var form CreateForm
	if err := r.BindInto(&form); err != nil {
		return web.Fail(err)
	}
	if form.Error = form.prepare(); form.Error != "" {
		return c.taxonomiesPage(r, form)
	}
	tax := models.Taxonomy{Handle: form.Handle, Title: form.Title, Settings: db.NewJSON(models.TaxonomySettings{})}
	if err := model.Create(r, &tax); err != nil {
		if !db.IsUniqueViolation(err) {
			return web.Fail(err)
		}
		form.Error = "A taxonomy with the handle “" + form.Handle + "” already exists."
		return c.taxonomiesPage(r, form)
	}
	c.flash(r, "Taxonomy \""+form.Title+"\" created.")
	return web.Redirect(c.CPPrefix + "/taxonomies/" + form.Handle)
}

// TermForm is what the term dialog holds.
type TermForm struct {
	SEO         formValues `json:"seo"`
	ID          string     `json:"id"`
	Title       string     `json:"title"`
	Slug        string     `json:"slug"`
	Description string     `json:"description"`
}

// JSON returns the form for the dialog's script.
func (f TermForm) JSON() (string, error) { return formJSON(f) }

func formJSON(form any) (string, error) {
	b, err := json.Marshal(form)
	return string(b), err
}

// TermRow is a term in the list.
type TermRow struct {
	models.Term
	Address string
	Form    TermForm
}

func termSEOFields() map[string]string {
	fields := advancedSEOFields()
	fields["title"] = "SEO title"
	fields["description"] = "Meta description"
	fields["image"] = "Sharing image"
	fields["robots"] = "Robots"
	fields["canonical_url"] = "Canonical URL"
	fields["json_ld"] = "Custom JSON-LD"
	return fields
}

func (TermsPage) SEOFields() map[string]string { return termSEOFields() }

type TermsPage struct {
	LayoutData
	// HasBlueprint is set when terms have a page of their own instead of a dialog.
	HasBlueprint bool
	Blueprint    string // address of its form, for those who may change it
	Taxonomy     models.Taxonomy
	Terms        []TermRow
	Form         TermForm
	FormError    string
}

func (c *Controller) TermsIndex(r *web.Request) *web.Response {
	tax, err := model.Query[models.Taxonomy]().WhereEq("handle", r.PathValue("taxonomy")).First(r)
	if err != nil {
		return web.Fail(err)
	}
	return c.termsPage(r, tax, TermForm{}, "")
}

func (c *Controller) termsPage(r *web.Request, tax models.Taxonomy, form TermForm, problem string) *web.Response {
	terms, err := model.Query[models.Term]().WhereEq("taxonomy", tax.Handle).OrderBy("slug").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	rows := make([]TermRow, 0, len(terms))
	for _, term := range terms {
		description, _ := term.Data.V["description"].(string)
		uri := term.URI
		if uri == nil {
			uri = term.ComputeURI(&tax)
		}
		fields := formValues{}
		for key, v := range seoValues(term.Data.V) {
			fields[key] = &v
		}
		rows = append(rows, TermRow{Term: term, Address: *uri, Form: TermForm{
			ID: term.ID, Title: term.Title(), Slug: term.Slug, Description: description, SEO: fields,
		}})
	}
	schema, err := blueprint.ForTerm(r, tax.Handle, tax.Handle)
	if err != nil {
		return web.Fail(err)
	}
	page := TermsPage{
		LayoutData:   c.layout(r, tax.Title),
		HasBlueprint: schema != nil,
		Taxonomy:     tax,
		Terms:        rows,
		Form:         form,
		FormError:    problem,
	}
	if page.Can("configure blueprints") {
		handle := tax.Handle
		if schema != nil {
			handle = schema.Handle
		}
		page.Blueprint = c.blueprintURL("taxonomies."+tax.Handle, handle)
	}
	return formPage("cms::cp.terms", page, problem)
}

func (c *Controller) TermStore(r *web.Request) *web.Response {
	handle := r.PathValue("taxonomy")
	tax, err := model.Query[models.Taxonomy]().WhereEq("handle", handle).First(r)
	if err != nil {
		return web.Fail(err)
	}
	term := models.Term{Blueprint: handle}
	id := r.PathValue("term")
	if id != "" {
		if term, err = model.Find[models.Term](r, id); err != nil {
			return web.Fail(err)
		}
		if term.Taxonomy != handle {
			return web.Abort(404)
		}
	}
	schema, err := blueprint.ForTerm(r, handle, term.Blueprint)
	if err != nil {
		return web.Fail(err)
	}
	if schema != nil {
		return c.saveTerm(r, tax, schema, term)
	}
	var form TermForm
	if err := r.BindInto(&form); err != nil {
		return web.Fail(err)
	}
	form.ID = id
	form.Title, form.Slug = strings.TrimSpace(form.Title), strings.TrimSpace(form.Slug)
	form.Description = strings.TrimSpace(form.Description)
	if form.Slug == "" {
		form.Slug = slugify(form.Title)
	}
	if form.Slug == "" {
		return c.termsPage(r, tax, form, "Enter a title, and a slug if the title has no letters or digits for one.")
	}
	message := "Term saved."
	data := map[string]any{}
	maps.Copy(data, term.Data.V)
	data["title"] = form.Title
	data["description"] = form.Description
	if problem := applySEO(data, form.SEO); problem != "" {
		return c.termsPage(r, tax, form, problem)
	}
	if form.ID != "" {
		// Update writes what differs from the model it gets, so leave term as it is stored.
		next := term
		next.Slug = form.Slug
		err = model.Update(r, &term, db.Values{"data": db.NewJSON(data), "slug": form.Slug, "uri": next.ComputeURI(&tax)})
	} else {
		term = models.Term{
			Site:      c.DefaultSite,
			Slug:      form.Slug,
			Taxonomy:  handle,
			Blueprint: handle,
			Data:      db.NewJSON(data),
		}
		term.URI = term.ComputeURI(&tax)
		err = model.Create(r, &term)
		message = "Term \"" + term.Title() + "\" created."
	}
	if err != nil {
		if !db.IsUniqueViolation(err) {
			return web.Fail(err)
		}
		return c.termsPage(r, tax, form, "A term with the slug “"+form.Slug+"” already exists.")
	}
	c.flash(r, message)
	return web.Redirect(c.CPPrefix + "/taxonomies/" + handle)
}

func (c *Controller) TermDelete(r *web.Request) *web.Response {
	handle := r.PathValue("taxonomy")
	term, err := model.Find[models.Term](r, r.PathValue("term"))
	if err != nil {
		return web.Fail(err)
	}
	if term.Taxonomy != handle {
		return web.Abort(404)
	}
	if err := model.Delete(r, &term); err != nil {
		return web.Fail(err)
	}
	c.flash(r, "Term deleted.")
	return web.Redirect(c.CPPrefix + "/taxonomies/" + handle)
}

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
	rows, err := model.Query[models.GlobalVariables]().WhereEq("site", c.DefaultSite).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	items := make([]GlobalItem, 0, len(sets))
	for _, set := range sets {
		item := GlobalItem{Set: set, Updated: set.UpdatedAt}
		for _, row := range rows {
			if row.Handle == set.Handle {
				item.Names = slices.Sorted(maps.Keys(row.Data.V))
				item.Updated = row.UpdatedAt
			}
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
	if err := model.Create(r, &gs); err != nil {
		if !db.IsUniqueViolation(err) {
			return web.Fail(err)
		}
		form.Error = "A global set with the handle “" + form.Handle + "” already exists."
		return c.globalsPage(r, form)
	}
	gv := models.GlobalVariables{Handle: gs.Handle, Site: c.DefaultSite, Data: db.NewJSON(map[string]any{})}
	_ = model.Create(r, &gv)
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
		maps.Copy(data, row.Data.V)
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
	if err := c.storeGlobal(r, row, data); err != nil {
		return web.Fail(err)
	}
	c.flash(r, set.Title+" saved.")
	return web.Redirect(page)
}

func isNotFound(err error) bool { return errors.Is(err, sql.ErrNoRows) }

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
		bp := models.Blueprint{Handle: handle, Namespace: ns, Data: db.NewJSON(data)}
		if form.ID > 0 {
			bp, err = model.Find[models.Blueprint](r, form.ID)
			if err != nil {
				return web.Fail(err)
			}
			bp.Data = db.NewJSON(data)
		}
		if bp.Namespace == "" {
			return web.Abort(422)
		}
		resolved, errResolve := blueprint.Resolve(r, &bp)
		if errResolve != nil || len(resolved.Tabs) == 0 {
			return web.Abort(422)
		}
		seen := map[string]bool{}
		for _, field := range resolved.Fields {
			if seen[field.Handle] {
				return web.Abort(422)
			}
			seen[field.Handle] = true
		}
		if form.ID > 0 {
			err = model.Update(r, &bp, db.Values{"data": bp.Data})
		} else {
			err = model.Create(r, &bp)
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

func (c *Controller) TokenStore(r *web.Request) *web.Response {
	user := auth.User[models.User](r)
	if user == nil {
		return web.Fail(auth.ErrUnauthenticated)
	}
	var form struct {
		Name string `json:"name"`
	}
	_ = r.BindInto(&form)
	name := strings.TrimSpace(form.Name)
	if name == "" {
		name = "CP API Token"
	}
	_, plain, err := models.CreateToken(r, user, c.TokenPrefix, name)
	if err != nil {
		return web.Fail(err)
	}
	r.Session().Flash("cms_new_token", plain)
	c.flash(r, "API token created. Copy it now — it will only be shown once.")
	return web.Redirect(c.CPPrefix + "/users")
}

// --- SEO & Redirects ---

type SEOPage struct {
	LayoutData
	SiteSEO                                   models.SEODefaultData
	Scope, Locale, Query, Structured, Sitemap string
	Scopes                                    map[string]string
	Locales                                   []string
	ImageURL                                  string // of the sharing image
	Root                                      string
}

// RobotsChoices are the usual instructions for search engines.
func (SEOPage) RobotsChoices() map[string]string {
	return map[string]string{
		"index, follow":     "Show pages and follow their links",
		"index, nofollow":   "Show pages, don’t follow links",
		"noindex, follow":   "Leave pages out, follow their links",
		"noindex, nofollow": "Leave pages out, don’t follow links",
	}
}

func (c *Controller) SEOIndex(r *web.Request) *web.Response {
	rec, err := c.siteSEO(r)
	if err != nil {
		return web.Fail(err)
	}
	return c.seoPage(r, rec, "", "")
}
func (c *Controller) seoPage(r *web.Request, rec models.SEODefault, problem, raw string) *web.Response {
	scopes := map[string]string{"site": "Entire site"}
	cols, err := model.Query[models.Collection]().Get(r)
	if err != nil {
		return web.Fail(err)
	}
	taxes, err := model.Query[models.Taxonomy]().Get(r)
	if err != nil {
		return web.Fail(err)
	}
	locales := append([]string{c.DefaultSite, rec.Site}, c.SEOSites...)
	for _, col := range cols {
		scopes["collections::"+col.Handle] = "Collection · " + col.Title
		locales = append(locales, col.Settings.V.Sites...)
	}
	for _, tax := range taxes {
		scopes["taxonomies::"+tax.Handle] = "Taxonomy · " + tax.Title
		locales = append(locales, tax.Settings.V.Sites...)
	}
	sites, err := model.Query[models.Entry]().Distinct().Pluck[string](r, "site")
	if err != nil {
		return web.Fail(err)
	}
	locales = append(locales, sites...)
	slices.Sort(locales)
	structured := ""
	if rec.Data.V.JSONLD != nil {
		b, _ := json.MarshalIndent(rec.Data.V.JSONLD, "", "  ")
		structured = string(b)
	}
	enabled := ""
	if v := rec.Data.V.SitemapEnabled; v != nil {
		if *v {
			enabled = "true"
		} else {
			enabled = "false"
		}
	}
	layout := c.layout(r, "SEO defaults")
	if problem != "" {
		layout.ErrorMsg = problem
		structured = raw
	}
	return formPage("cms::cp.seo", SEOPage{
		Scopes: scopes, Locales: slices.Compact(locales), Scope: rec.Handle, Locale: rec.Site, Query: c.seoQuery(rec), Structured: structured, Sitemap: enabled,
		LayoutData: layout,
		SiteSEO:    rec.Data.V,
		ImageURL:   assets.OpenRef(r, rec.Data.V.OGImage),
		Root:       r.Root(),
	}, problem)
}

func (c *Controller) seoQuery(rec models.SEODefault) string {
	if rec.Site == c.DefaultSite && rec.Handle == "site" {
		return ""
	}
	return "?" + url.Values{"site": {rec.Site}, "scope": {rec.Handle}}.Encode()
}

// siteSEO returns the site's SEO defaults, which have no ID until they are saved.
func (c *Controller) siteSEO(r *web.Request) (models.SEODefault, error) {
	scope, site := r.URL.Query().Get("scope"), r.URL.Query().Get("site")
	if scope == "" {
		scope = "site"
	}
	if site == "" {
		site = c.DefaultSite
	}
	if scope != "site" && !strings.HasPrefix(scope, "collections::") && !strings.HasPrefix(scope, "taxonomies::") {
		return models.SEODefault{}, sql.ErrNoRows
	}
	rec, err := model.Query[models.SEODefault]().WhereEq("handle", scope).WhereEq("site", site).First(r)
	if errors.Is(err, sql.ErrNoRows) {
		return models.SEODefault{Handle: scope, Site: site}, nil
	}
	return rec, err
}

func (c *Controller) SEOSave(r *web.Request) *web.Response {
	var form struct {
		SiteName       string     `json:"site_name"`
		TitleSeparator string     `json:"title_separator"`
		Description    string     `json:"description"`
		Robots         string     `json:"robots"`
		OGImage        string     `json:"og_image"`
		TwitterCard    string     `json:"twitter_card"`
		TwitterHandle  string     `json:"twitter_handle"`
		RobotsTxt      string     `json:"robots_txt"`
		Extra          formValues `json:"extra"`
		Template       formValues `json:"template"`
	}
	if err := r.BindInto(&form); err != nil {
		return web.Fail(err)
	}
	rec, err := c.siteSEO(r)
	if err != nil {
		return web.Fail(err)
	}
	// Keep the settings that aren't on the form, such as structured data.
	data := rec.Data.V
	data.SiteName = strings.TrimSpace(form.SiteName)
	data.TitleSeparator = strings.TrimSpace(form.TitleSeparator)
	data.Description = strings.TrimSpace(form.Description)
	data.Robots = strings.TrimSpace(form.Robots)
	data.OGImage = strings.TrimSpace(form.OGImage)
	data.TwitterCard = strings.TrimSpace(form.TwitterCard)
	data.TwitterHandle = strings.TrimSpace(form.TwitterHandle)
	data.RobotsTxt = form.RobotsTxt
	if title, ok := form.Template.strings()["title"]; ok {
		data.TitleTemplate = strings.TrimSpace(title)
	}
	extra := form.Extra.strings()
	var problem string
	for k, v := range extra {
		v = strings.TrimSpace(v)
		switch k {
		case "title":
			data.Title = v
		case "title_field":
			data.TitleField = v
		case "description_field":
			data.DescriptionField = v
		case "image_field":
			data.ImageField = v
		case "og_title":
			data.OGTitle = v
		case "og_description":
			data.OGDescription = v
		case "og_image_alt":
			data.OGImageAlt = v
		case "twitter_title":
			data.TwitterTitle = v
		case "twitter_description":
			data.TwitterDescription = v
		case "twitter_image":
			data.TwitterImage = v
		case "google_verification":
			data.GoogleVerification = v
		case "bing_verification":
			data.BingVerification = v
		case "yandex_verification":
			data.YandexVerification = v
		case "humans_txt":
			data.HumansTxt = v
		case "trailing_slash":
			data.TrailingSlash = v
		case "identity_type":
			data.IdentityType = v
		case "identity_name":
			data.IdentityName = v
		case "identity_logo":
			data.IdentityLogo = v
		case "breadcrumbs":
			data.Breadcrumbs = v == "true"
		case "auto_redirects":
			data.AutoRedirects = v == "true"
		case "track404":
			data.Track404 = v == "true"
		case "canonical_mode":
			data.CanonicalMode = v
		case "sitemap_priority":
			data.SitemapPriority = v
		case "sitemap_changefreq":
			data.SitemapChangeFreq = v
		case "og_type":
			data.OGType = v

		case "sitemap_enabled":
			data.SitemapEnabled = nil
			if v != "" {
				enabled := v == "true"
				data.SitemapEnabled = &enabled
			}
		case "json_ld":
			data.JSONLD = nil
			if v != "" && (json.Unmarshal([]byte(v), &data.JSONLD) != nil || data.JSONLD == nil) {
				problem = "Enter one JSON-LD object."
			}
		}
	}
	if problem == "" {
		problem = seo.Validate(data)
	}
	if problem != "" {
		rec.Data = db.NewJSON(data)
		return c.seoPage(r, rec, problem, extra["json_ld"])
	}
	if rec.ID != 0 {
		err = model.Update(r, &rec, db.Values{"data": db.NewJSON(data)})
	} else {
		rec.Data = db.NewJSON(data)
		err = model.Create(r, &rec)
	}
	if err != nil {
		return web.Fail(err)
	}
	c.flash(r, "SEO defaults saved.")
	return web.Redirect(c.CPPrefix + "/seo" + c.seoQuery(rec))
}

// RedirectForm is what the redirect dialog holds.
type RedirectForm struct {
	ID          string `json:"id"`
	Source      string `json:"source"`
	Destination string `json:"destination"`
	Type        int64  `json:"type"`
	MatchType   string `json:"match_type"`
	Description string `json:"description"`
	Enabled     *bool  `json:"enabled"`
}

// JSON returns the form for the dialog's script.
func (f RedirectForm) JSON() (string, error) { return formJSON(f) }

// prepare tidies the form and returns what is wrong with it.
func (f *RedirectForm) prepare() string {
	f.Source, f.Destination = strings.TrimSpace(f.Source), strings.TrimSpace(f.Destination)
	f.Description = strings.TrimSpace(f.Description)
	if f.Type == 0 {
		f.Type = http.StatusMovedPermanently
	}
	if f.MatchType == "" {
		f.MatchType = "exact"
	}
	if f.Type == http.StatusGone {
		f.Destination = ""
	}
	switch {
	case redirectTypes[f.Type] == "":
		return "Choose one of the types in the list."
	case !slices.Contains([]string{"exact", "wildcard", "regex"}, f.MatchType):
		return "Choose one of the matches in the list."
	case f.Source == "":
		return "Enter the address to redirect from."
	case f.Destination == "" && f.Type != http.StatusGone:
		return "Enter where to send visitors, or choose “Gone” as the type."
	}
	if f.MatchType == "regex" {
		if _, err := regexp.Compile(f.Source); err != nil {
			return "The pattern isn’t valid: " + strings.TrimPrefix(err.Error(), "error parsing regexp: ") + "."
		}
		return ""
	}
	if strings.Contains(f.Source, "://") {
		return "Enter only the path to redirect from, such as /old-page."
	}
	if !strings.HasPrefix(f.Source, "/") {
		f.Source = "/" + f.Source
	}
	if f.MatchType == "wildcard" && !strings.Contains(f.Source, "*") {
		return "Put a * in the address, or choose “Exactly this address”."
	}
	if f.MatchType == "exact" && f.Type != http.StatusGone && strings.EqualFold(strings.TrimRight(f.Source, "/"), strings.TrimRight(f.Destination, "/")) {
		return "This would redirect the page to itself."
	}
	return ""
}

var redirectTypes = map[int64]string{
	301: "Permanent", 302: "Temporary", 307: "Temporary, keeps the method", 308: "Permanent, keeps the method", 410: "Gone",
}

// RedirectRow is a redirect in the list.
type RedirectRow struct {
	models.Redirect
	Kind string
	Form RedirectForm
}

type RedirectsPage struct {
	LayoutData
	Redirects []RedirectRow
	Form      RedirectForm
	FormError string
}

func (c *Controller) RedirectsIndex(r *web.Request) *web.Response {
	return c.redirectsPage(r, RedirectForm{Source: r.URL.Query().Get("source")}, "")
}

func (c *Controller) redirectsPage(r *web.Request, form RedirectForm, problem string) *web.Response {
	items, err := model.Query[models.Redirect]().OrderBy("source").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	rows := make([]RedirectRow, 0, len(items))
	for _, item := range items {
		f := RedirectForm{
			ID: item.ID, Source: item.Source, Destination: item.Destination, Type: item.Type,
			MatchType: item.MatchType, Enabled: new(item.Enabled),
		}
		if item.Description != nil {
			f.Description = *item.Description
		}
		rows = append(rows, RedirectRow{Redirect: item, Kind: redirectTypes[item.Type], Form: f})
	}
	return formPage("cms::cp.redirects", RedirectsPage{
		LayoutData: c.layout(r, "Redirects"),
		Redirects:  rows,
		Form:       form,
		FormError:  problem,
	}, problem)
}

func (c *Controller) RedirectStore(r *web.Request) *web.Response {
	var form RedirectForm
	if err := r.BindInto(&form); err != nil {
		return web.Fail(err)
	}
	form.ID = r.PathValue("redirect")
	var old models.Redirect
	if form.ID != "" {
		var err error
		if old, err = model.Find[models.Redirect](r, form.ID); err != nil {
			return web.Fail(err)
		}
	}
	if problem := form.prepare(); problem != "" {
		return c.redirectsPage(r, form, problem)
	}
	var desc *string
	if form.Description != "" {
		desc = &form.Description
	}
	if form.ID != "" {
		values := db.Values{"entry_id": nil, "source": form.Source, "destination": form.Destination, "type": form.Type, "match_type": form.MatchType, "description": desc}
		if form.Enabled != nil {
			values["enabled"] = *form.Enabled
		}
		if err := model.Update(r, &old, values); err != nil {
			return web.Fail(err)
		}
		c.flash(r, "Redirect saved.")
		return web.Redirect(c.CPPrefix + "/redirects")
	}
	rec := models.Redirect{
		Source: form.Source, Destination: form.Destination, Type: form.Type, MatchType: form.MatchType,
		Enabled: form.Enabled == nil || *form.Enabled, Description: desc,
	}
	if err := model.Create(r, &rec); err != nil {
		return web.Fail(err)
	}
	c.flash(r, "Redirect created.")
	return web.Redirect(c.CPPrefix + "/redirects")
}

func (c *Controller) RedirectDelete(r *web.Request) *web.Response {
	rec, err := model.Find[models.Redirect](r, r.PathValue("redirect"))
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &rec); err != nil {
		return web.Fail(err)
	}
	c.flash(r, "Redirect deleted.")
	return web.Redirect(c.CPPrefix + "/redirects")
}

type ReportPage struct {
	LayoutData
	Reports []seo.Report
	Misses  []seo.Miss
	Locale  string
}

func (c *Controller) SEOReports(r *web.Request) *web.Response {
	site := r.URL.Query().Get("site")
	if site == "" {
		site = c.DefaultSite
	}
	reports, err := model.Query[seo.Report]().WhereEq("site", site).OrderByDesc("id").Limit(10).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	misses, err := model.Query[seo.Miss]().WhereEq("site", site).OrderByDesc("updated_at").Limit(100).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	return web.View("cms::cp.seo_reports", ReportPage{LayoutData: c.layout(r, "SEO reports"), Reports: reports, Misses: misses, Locale: site})
}
func (c *Controller) RunSEO(r *web.Request) *web.Response {
	site := r.URL.Query().Get("site")
	if site == "" {
		site = c.DefaultSite
	}
	job := seo.Audit{Site: site, Root: r.Root(), Brand: c.SiteName}
	var err error
	if r.URL.Query().Get("queue") == "1" {
		_, err = queue.Dispatch(r, job)
	} else {
		err = job.Handle(r)
	}
	if err != nil {
		return web.Fail(err)
	}
	c.flash(r, "Report submitted. Refresh to see completed runs.")
	return web.Redirect(c.CPPrefix + "/seo/reports?site=" + url.QueryEscape(site))
}
