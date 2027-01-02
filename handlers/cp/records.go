package cp

import (
	"maps"
	"net/http"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/blueprint"
	"github.com/ekrist1/gocms/models"
)

// RecordPage is the form of a term or global set that has a blueprint.
type RecordPage struct {
	LayoutData
	FieldForm
	Heading   string
	Action    string
	Back      string
	BackTitle string
	Editable  bool
	// Template shows how a template reads the values.
	Template string
	// Blueprint is the address of its form in the blueprint editor.
	Blueprint string
	// Kept has the stored values that aren't on the form.
	Kept []string
	// The rest is for terms.
	IsTerm    bool
	SEOValues map[string]string
	SEOFields map[string]string
	Slug      string
	Address   string
}

func (c *Controller) recordPage(r *web.Request, schema *blueprint.ResolvedSchema, data map[string]any, errs blueprint.ValidationErrors, page RecordPage, skip ...string) *web.Response {
	form, err := c.fieldForm(r, schema, data, func(handle string) any { return data[handle] }, c.DefaultSite, errs, skip...)
	if err != nil {
		return web.Fail(err)
	}
	page.LayoutData = c.layout(r, page.Heading)
	page.FieldForm = form
	if page.Can("configure blueprints") {
		page.Blueprint = c.blueprintURL(schema.Namespace, schema.Handle)
	}
	for _, name := range slices.Sorted(maps.Keys(data)) {
		if !slices.ContainsFunc(schema.Fields, func(f blueprint.ResolvedField) bool { return f.Handle == name }) {
			page.Kept = append(page.Kept, name)
		}
	}
	res := web.View("cms::cp.record_form", page)
	if errs.HasErrors() {
		res = res.WithStatus(http.StatusUnprocessableEntity)
	}
	return res
}

func (c *Controller) blueprintURL(namespace, handle string) string {
	return c.CPPrefix + "/blueprints?edit=" + namespace + "/" + handle
}

// readRecord reads a submitted form into data, which holds the stored values,
// and checks the result. Columns are values the form has beside the blueprint.
func readRecord(r *web.Request, form FieldInput, schema *blueprint.ResolvedSchema, data, columns map[string]any) (blueprint.ValidationErrors, error) {
	errs := form.fill(data)
	form.convert(schema, data, errs)
	if err := blueprint.Check(r, schema, data, errs); err != nil {
		return nil, err
	}
	all := maps.Clone(data)
	maps.Copy(all, columns)
	errs.Add(blueprint.ValidateData(schema, all))
	return errs, nil
}

// --- Terms ---

func (c *Controller) TermCreate(r *web.Request) *web.Response { return c.termEditor(r, false) }

func (c *Controller) TermEdit(r *web.Request) *web.Response { return c.termEditor(r, true) }

func (c *Controller) termEditor(r *web.Request, stored bool) *web.Response {
	tax, err := model.Query[models.Taxonomy]().WhereEq("handle", r.PathValue("taxonomy")).First(r)
	if err != nil {
		return web.Fail(err)
	}
	term := models.Term{Taxonomy: tax.Handle, Blueprint: tax.Handle, Data: db.NewJSON(map[string]any{})}
	if stored {
		if term, err = model.Find[models.Term](r, r.PathValue("term")); err != nil {
			return web.Fail(err)
		}
		if term.Taxonomy != tax.Handle {
			return web.Abort(404)
		}
	}
	schema, err := blueprint.ForTerm(r, tax.Handle, term.Blueprint)
	if err != nil {
		return web.Fail(err)
	}
	if schema == nil {
		// Terms without a blueprint are edited in the list.
		return web.Redirect(c.CPPrefix + "/taxonomies/" + tax.Handle)
	}
	return c.termPage(r, tax, schema, term, term.Slug, nil)
}

func (c *Controller) termPage(r *web.Request, tax models.Taxonomy, schema *blueprint.ResolvedSchema, term models.Term, slug string, errs blueprint.ValidationErrors) *web.Response {
	back := c.CPPrefix + "/taxonomies/" + tax.Handle
	page := RecordPage{
		Heading: "New term", Action: back + "/terms", Back: back, BackTitle: tax.Title,
		Editable: true, IsTerm: true, Slug: slug, SEOValues: seoValues(term.Data.V), SEOFields: termSEOFields(),
	}
	if term.ID != "" {
		page.Heading, page.Action = term.Title(), back+"/terms/"+term.ID
		if term.URI != nil {
			page.Address = *term.URI
		}
	}
	return c.recordPage(r, schema, term.Data.V, errs, page, "slug")
}

// saveTerm stores the form of a term with a blueprint. A new term has no ID.
func (c *Controller) saveTerm(r *web.Request, tax models.Taxonomy, schema *blueprint.ResolvedSchema, term models.Term) *web.Response {
	var form struct {
		FieldInput
		Slug string     `json:"slug"`
		SEO  formValues `json:"seo"`
	}
	if err := r.BindInto(&form); err != nil {
		return web.Text("Invalid form. Check the field values and try again.").WithStatus(422)
	}
	data := map[string]any{}
	maps.Copy(data, term.Data.V)
	slug := strings.TrimSpace(form.Slug)
	errs, err := readRecord(r, form.FieldInput, schema, data, map[string]any{"slug": slug})
	if err != nil {
		return web.Fail(err)
	}
	if problem := applySEO(data, form.SEO); problem != "" {
		errs["seo"] = []string{problem}
	}
	if title, _ := data["title"].(string); slug == "" {
		slug = slugify(title)
	}
	if slug == "" && !errs.HasErrors() {
		errs["slug"] = []string{"Enter a slug, because the title has no letters or digits for one."}
	}
	next := term
	next.Data = db.NewJSON(data)
	if errs.HasErrors() {
		return c.termPage(r, tax, schema, next, strings.TrimSpace(form.Slug), errs)
	}
	next.Slug = slug
	if term.ID != "" {
		// Update writes what differs from the model it gets, so leave term as it is stored.
		err = model.Update(r, &term, db.Values{"data": next.Data, "slug": slug, "uri": next.ComputeURI(&tax)})
	} else {
		next.Site, next.Taxonomy, next.Blueprint = c.DefaultSite, tax.Handle, schema.Handle
		next.URI = next.ComputeURI(&tax)
		err = model.Create(r, &next)
	}
	if db.IsUniqueViolation(err) {
		next.ID = term.ID
		return c.termPage(r, tax, schema, next, slug, blueprint.ValidationErrors{"slug": {"A term with the slug “" + slug + "” already exists."}})
	}
	if err != nil {
		return web.Fail(err)
	}
	c.flash(r, "Term saved.")
	return web.Redirect(c.CPPrefix + "/taxonomies/" + tax.Handle + "/terms/" + next.ID)
}

// --- Globals ---

func (c *Controller) globalPage(r *web.Request, set models.GlobalSet, schema *blueprint.ResolvedSchema, data map[string]any, errs blueprint.ValidationErrors) *web.Response {
	return c.recordPage(r, schema, data, errs, RecordPage{
		Heading: set.Title, Action: c.CPPrefix + "/globals/" + set.Handle, Back: c.CPPrefix + "/globals", BackTitle: "globals",
		Editable: c.layout(r, "").Can("edit globals"),
		Template: `{{(cmsGlobalFields "` + set.Handle + `").name}}`,
	})
}

// globalRow returns the values of a set for the default site. They have no ID
// until they are saved.
func (c *Controller) globalRow(r *web.Request, handle string) (models.GlobalVariables, error) {
	row, err := model.Query[models.GlobalVariables]().WhereEq("handle", handle).WhereEq("site", c.DefaultSite).First(r)
	if isNotFound(err) {
		row, err = models.GlobalVariables{Handle: handle, Site: c.DefaultSite}, nil
	}
	if row.Data.V == nil {
		row.Data = db.NewJSON(map[string]any{})
	}
	return row, err
}

func (c *Controller) storeGlobal(r *web.Request, row models.GlobalVariables, data map[string]any) error {
	if row.ID != 0 {
		return model.Update(r, &row, db.Values{"data": db.NewJSON(data)})
	}
	row.Data = db.NewJSON(data)
	return model.Create(r, &row)
}
