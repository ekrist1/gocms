package cp

import (
	"encoding/json"
	"maps"
	"net/http"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/pagination"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/blueprint"
	"github.com/ekrist1/gocms/models"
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
	stats, err := db.Table("taxonomy_terms").SelectRaw("taxonomy as handle, count(*) as total, max(updated_at) as updated").GroupBy("taxonomy").Get[struct {
		Handle  string
		Total   int
		Updated time.Time
	}](r)
	if err != nil {
		return web.Fail(err)
	}
	for _, stat := range stats {
		page.TermCounts[stat.Handle] = stat.Total
		page.Updated[stat.Handle] = stat.Updated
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
	Search string
	Pager  *pagination.Paginator[models.Term]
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
	q := model.Query[models.Term]().WhereEq("taxonomy", tax.Handle)
	if search := r.URL.Query().Get("q"); search != "" {
		q = q.WhereLike("slug", "%"+search+"%", false)
	}
	listing, err := q.OrderBy("slug").OrderBy("id").Paginate(r, r.Page(50))
	if err != nil {
		return web.Fail(err)
	}
	terms := listing.Items()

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
	page := TermsPage{Search: r.URL.Query().Get("q"), Pager: listing.WithQueryString(),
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
