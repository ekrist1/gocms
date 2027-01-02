package api

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/blueprint"
	"github.com/ekrist1/gocms/models"
)

// TaxonomiesController handles REST API requests for Statamic taxonomies and terms.
type TaxonomiesController struct {
	DefaultSite string
}

type taxonomyPayload struct {
	Handle   string                  `json:"handle"`
	Title    string                  `json:"title"`
	Settings models.TaxonomySettings `json:"settings"`
}

func (c *TaxonomiesController) IndexTaxonomies(r *web.Request) *web.Response {
	items, err := model.Query[models.Taxonomy]().OrderBy("title").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	return Envelope(items)
}

func (c *TaxonomiesController) ShowTaxonomy(r *web.Request) *web.Response {
	item, err := model.Query[models.Taxonomy]().WhereEq("handle", r.PathValue("taxonomy")).First(r)
	if err != nil {
		return web.Fail(err)
	}
	return Envelope(item)
}

func (c *TaxonomiesController) StoreTaxonomy(r *web.Request) *web.Response {
	in, err := r.Bind[taxonomyPayload]()
	if err != nil {
		return web.Fail(err)
	}
	in.Title = strings.TrimSpace(in.Title)
	in.Handle = ensureHandle(in.Handle, in.Title)
	if in.Handle == "" || in.Title == "" {
		return ErrorJSON(http.StatusUnprocessableEntity, "handle and title are required")
	}
	tax := models.Taxonomy{Handle: in.Handle, Title: in.Title, Settings: db.NewJSON(in.Settings)}
	if err := model.Create(r, &tax); err != nil {
		return web.Fail(err)
	}
	return CreatedEnvelope(tax)
}

func (c *TaxonomiesController) UpdateTaxonomy(r *web.Request) *web.Response {
	tax, err := model.Query[models.Taxonomy]().WhereEq("handle", r.PathValue("taxonomy")).First(r)
	if err != nil {
		return web.Fail(err)
	}
	in, err := r.Bind[taxonomyPayload]()
	if err != nil {
		return web.Fail(err)
	}
	vals := db.Values{"settings": db.NewJSON(in.Settings)}
	if strings.TrimSpace(in.Title) != "" {
		vals["title"] = strings.TrimSpace(in.Title)
	}
	if err := model.Update(r, &tax, vals); err != nil {
		return web.Fail(err)
	}
	return Envelope(tax)
}

func (c *TaxonomiesController) DestroyTaxonomy(r *web.Request) *web.Response {
	handle := r.PathValue("taxonomy")
	tax, err := model.Query[models.Taxonomy]().WhereEq("handle", handle).First(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := db.Transaction(r, func(ctx context.Context) error {
		if _, err := model.Query[models.Term]().WhereEq("taxonomy", handle).Delete(ctx); err != nil {
			return err
		}
		return model.Delete(ctx, &tax)
	}); err != nil {
		return web.Fail(err)
	}
	return web.NoContent()
}

// --- Terms ---

type termPayload struct {
	Site      string         `json:"site"`
	Slug      string         `json:"slug"`
	URI       *string        `json:"uri"`
	Blueprint string         `json:"blueprint"`
	Data      map[string]any `json:"data"`
}

func (c *TaxonomiesController) IndexTerms(r *web.Request) *web.Response {
	handle := r.PathValue("taxonomy")
	if _, err := model.Query[models.Taxonomy]().WhereEq("handle", handle).First(r); err != nil {
		return web.Fail(err)
	}
	q := model.Query[models.Term]().WhereEq("taxonomy", handle).WhereEq("site", querySite(r, c.DefaultSite))
	page, err := q.OrderBy("slug").Paginate(r, r.Page(queryLimit(r, 50)))
	if err != nil {
		return web.Fail(err)
	}
	admin, err := readsAll(r)
	if err != nil {
		return web.Fail(err)
	}
	if !admin {
		schemas := map[string]*blueprint.ResolvedSchema{}
		mapped := page.WithQueryString().Map(func(t models.Term) models.Term {
			if err == nil {
				err = deliverTerm(r, &t, schemas)
			}
			return t
		})
		if err != nil {
			return web.Fail(err)
		}
		return web.JSON(mapped)
	}
	return web.JSON(page.WithQueryString())
}

func (c *TaxonomiesController) ShowTerm(r *web.Request) *web.Response {
	term, err := model.Query[models.Term]().
		WhereEq("taxonomy", r.PathValue("taxonomy")).
		WhereEq("slug", r.PathValue("term")).
		WhereEq("site", querySite(r, c.DefaultSite)).
		First(r)
	if err != nil {
		return web.Fail(err)
	}
	admin, err := readsAll(r)
	if err != nil {
		return web.Fail(err)
	}
	if !admin {
		if err := deliverTerm(r, &term, map[string]*blueprint.ResolvedSchema{}); err != nil {
			return web.Fail(err)
		}
	}
	return Envelope(term)
}

func (c *TaxonomiesController) StoreTerm(r *web.Request) *web.Response {
	handle := r.PathValue("taxonomy")
	tax, err := model.Query[models.Taxonomy]().WhereEq("handle", handle).First(r)
	if err != nil {
		return web.Fail(err)
	}
	in, err := r.Bind[termPayload]()
	if err != nil {
		return web.Fail(err)
	}
	if in.Data == nil {
		in.Data = map[string]any{}
	}
	slug := strings.TrimSpace(in.Slug)
	if slug == "" {
		if t, ok := in.Data["title"].(string); ok {
			slug = slugify(t)
		}
	}
	if slug == "" {
		return ErrorJSON(http.StatusUnprocessableEntity, "slug or data.title is required")
	}
	site := in.Site
	if site == "" {
		site = querySite(r, c.DefaultSite)
	}
	bp := in.Blueprint
	if bp == "" {
		bp = handle
	}
	if schema, err := blueprint.ForTerm(r, handle, bp); errors.Is(err, blueprint.ErrDefinition) {
		return ErrorJSON(422, err.Error())
	} else if err != nil {
		return web.Fail(err)
	} else if schema != nil {
		bp = schema.Handle
		verrs, err := blueprint.ValidateWith(r, schema, in.Data, map[string]any{"slug": slug})
		if err != nil {
			return web.Fail(err)
		}
		if verrs.HasErrors() {
			return ErrorJSON(http.StatusUnprocessableEntity, "The given data failed blueprint validation.", verrs)
		}
	}
	term := models.Term{
		Site:      site,
		Slug:      slug,
		URI:       in.URI,
		Taxonomy:  handle,
		Blueprint: bp,
		Data:      db.NewJSON(in.Data),
	}
	if term.URI == nil {
		term.URI = term.ComputeURI(&tax)
	}
	if err := model.Create(r, &term); err != nil {
		return web.Fail(err)
	}
	return CreatedEnvelope(term)
}

func (c *TaxonomiesController) UpdateTerm(r *web.Request) *web.Response {
	handle := r.PathValue("taxonomy")
	tax, err := model.Query[models.Taxonomy]().WhereEq("handle", handle).First(r)
	if err != nil {
		return web.Fail(err)
	}
	term, err := model.Query[models.Term]().
		WhereEq("taxonomy", handle).
		WhereEq("slug", r.PathValue("term")).
		WhereEq("site", querySite(r, c.DefaultSite)).
		First(r)
	if err != nil {
		return web.Fail(err)
	}
	in, err := r.Bind[termPayload]()
	if err != nil {
		return web.Fail(err)
	}
	merged := map[string]any{}
	maps.Copy(merged, models.CloneData(term.Data.V))
	if in.Data != nil {
		if r.Method == http.MethodPut {
			merged = in.Data
		} else {
			maps.Copy(merged, in.Data)
		}
	}
	// Update writes what differs from the model it gets, so keep the stored term.
	stored := term
	if in.Slug != "" {
		term.Slug = strings.TrimSpace(in.Slug)
	}
	if schema, err := blueprint.ForTerm(r, handle, term.Blueprint); err != nil {
		return web.Fail(err)
	} else if schema != nil {
		verrs, err := blueprint.ValidateWith(r, schema, merged, map[string]any{"slug": term.Slug})
		if err != nil {
			return web.Fail(err)
		}
		if verrs.HasErrors() {
			return ErrorJSON(http.StatusUnprocessableEntity, "The given data failed blueprint validation.", verrs)
		}
	}
	term.Data = db.NewJSON(merged)
	if in.URI != nil {
		term.URI = in.URI
	} else {
		term.URI = term.ComputeURI(&tax)
	}
	if err := model.Update(r, &stored, db.Values{"slug": term.Slug, "uri": term.URI, "data": term.Data}); err != nil {
		return web.Fail(err)
	}
	return Envelope(stored)
}

func (c *TaxonomiesController) DestroyTerm(r *web.Request) *web.Response {
	term, err := model.Query[models.Term]().
		WhereEq("taxonomy", r.PathValue("taxonomy")).
		WhereEq("slug", r.PathValue("term")).
		WhereEq("site", querySite(r, c.DefaultSite)).
		First(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &term); err != nil {
		return web.Fail(err)
	}
	return web.NoContent()
}

func deliverTerm(r *web.Request, t *models.Term, schemas map[string]*blueprint.ResolvedSchema) error {
	schema, ok := schemas[t.Blueprint]
	if !ok {
		var err error
		schema, err = blueprint.ForTerm(r, t.Taxonomy, t.Blueprint)
		if err != nil {
			return err
		}
		schemas[t.Blueprint] = schema
	}
	data, err := blueprint.Deliver(r, schema, t.Data.V)
	t.Data = db.NewJSON(data)
	return err
}
