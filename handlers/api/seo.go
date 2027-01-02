package api

import (
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/models"
	"github.com/ekrist1/gocms/redirects"
	"github.com/ekrist1/gocms/seo"
)

// SEOController handles REST API requests for SEO defaults and redirects.
type SEOController struct {
	SiteName    string
	DefaultSite string
}

func (c *SEOController) IndexSEO(r *web.Request) *web.Response {
	items, err := model.Query[models.SEODefault]().OrderBy("handle").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	return Envelope(items)
}

func (c *SEOController) ShowSEO(r *web.Request) *web.Response {
	handle := r.PathValue("handle")
	site := querySite(r, c.DefaultSite)
	item, err := model.Query[models.SEODefault]().
		WhereEq("handle", handle).
		WhereEq("site", site).
		First(r)
	if isNotFound(err) {
		return Envelope(models.SEODefault{Handle: handle, Site: site})
	}
	if err != nil {
		return web.Fail(err)
	}
	return Envelope(item)
}

func (c *SEOController) UpdateSEO(r *web.Request) *web.Response {
	handle := r.PathValue("handle")
	site := querySite(r, c.DefaultSite)
	var in struct {
		Data models.SEODefaultData `json:"data"`
	}
	if err := r.BindInto(&in); err != nil {
		return web.Fail(err)
	}
	if problem := seo.Validate(in.Data); problem != "" {
		return ErrorJSON(422, problem)
	}
	existing, err := model.Query[models.SEODefault]().
		WhereEq("handle", handle).
		WhereEq("site", site).
		First(r)
	if err == nil {
		if err := model.Update(r, &existing, db.Values{"data": db.NewJSON(in.Data)}); err != nil {
			return web.Fail(err)
		}
		return Envelope(existing)
	}
	if !db.IsNotFound(err) {
		return web.Fail(err)
	}
	rec := models.SEODefault{
		Handle: handle,
		Site:   site,
		Data:   db.NewJSON(in.Data),
	}
	if err := model.Create(r, &rec); err != nil {
		return web.Fail(err)
	}
	return Envelope(rec)
}

// --- Redirects ---

type redirectPayload struct {
	Source      string  `json:"source"`
	Destination string  `json:"destination"`
	Type        int64   `json:"type"`
	MatchType   string  `json:"match_type"`
	Site        *string `json:"site"`
	Enabled     *bool   `json:"enabled"`
	Description *string `json:"description"`
}

func (c *SEOController) IndexRedirects(r *web.Request) *web.Response {
	page, err := model.Query[models.Redirect]().OrderBy("source").Paginate(r, r.Page(queryLimit(r, 50)))
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(page.WithQueryString())
}

func (c *SEOController) ShowRedirect(r *web.Request) *web.Response {
	item, err := model.Find[models.Redirect](r, r.PathValue("redirect"))
	if err != nil {
		return web.Fail(err)
	}
	return Envelope(item)
}

func (c *SEOController) StoreRedirect(r *web.Request) *web.Response {
	in, err := r.Bind[redirectPayload]()
	if err != nil {
		return web.Fail(err)
	}
	rule := redirects.Form{Source: in.Source, Destination: in.Destination, MatchType: in.MatchType, Type: in.Type}
	if problem := rule.Prepare(); problem != "" {
		return ErrorJSON(422, problem)
	}
	in.Source, in.Destination, in.MatchType, in.Type = rule.Source, rule.Destination, rule.MatchType, rule.Type
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	rec := models.Redirect{
		Source:      in.Source,
		Destination: in.Destination,
		Type:        in.Type,
		MatchType:   in.MatchType,
		Site:        in.Site,
		Enabled:     enabled,
		Description: in.Description,
	}
	if err := model.Create(r, &rec); err != nil {
		return web.Fail(err)
	}
	return CreatedEnvelope(rec)
}

func (c *SEOController) UpdateRedirect(r *web.Request) *web.Response {
	rec, err := model.Find[models.Redirect](r, r.PathValue("redirect"))
	if err != nil {
		return web.Fail(err)
	}
	in, err := r.Bind[redirectPayload]()
	if err != nil {
		return web.Fail(err)
	}
	vals := db.Values{}
	if strings.TrimSpace(in.Source) != "" {
		vals["source"] = strings.TrimSpace(in.Source)
	}
	if in.Destination != "" {
		vals["destination"] = strings.TrimSpace(in.Destination)
	}
	if in.Type != 0 {
		vals["type"] = in.Type
	}
	if in.MatchType != "" {
		vals["match_type"] = in.MatchType
	}
	if in.Enabled != nil {
		vals["enabled"] = *in.Enabled
	}
	if in.Description != nil {
		vals["description"] = in.Description
	}
	if len(vals) > 0 {
		rule := redirects.Form{Source: rec.Source, Destination: rec.Destination, MatchType: rec.MatchType, Type: rec.Type}
		if in.Source != "" {
			rule.Source = in.Source
		}
		if in.Destination != "" {
			rule.Destination = in.Destination
		}
		if in.MatchType != "" {
			rule.MatchType = in.MatchType
		}
		if in.Type != 0 {
			rule.Type = in.Type
		}
		if problem := rule.Prepare(); problem != "" {
			return ErrorJSON(422, problem)
		}
		vals["source"], vals["destination"], vals["type"], vals["match_type"] = rule.Source, rule.Destination, rule.Type, rule.MatchType
		vals["entry_id"] = nil
		if err := model.Update(r, &rec, vals); err != nil {
			return web.Fail(err)
		}
	}
	return Envelope(rec)
}

func (c *SEOController) DestroyRedirect(r *web.Request) *web.Response {
	rec, err := model.Find[models.Redirect](r, r.PathValue("redirect"))
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &rec); err != nil {
		return web.Fail(err)
	}
	return web.NoContent()
}

// EntrySEO and TermSEO use the same read rules as the corresponding detail endpoints.
func (c *SEOController) EntrySEO(r *web.Request) *web.Response {
	entry, err := findEntry(r, r.PathValue("collection"), r.PathValue("entry"), querySite(r, c.DefaultSite))
	if err != nil {
		return web.Fail(err)
	}
	return resolvedSEO(r, seo.ResolveForEntry(r, &entry, c.SiteName), entry.URI)
}

func (c *SEOController) TermSEO(r *web.Request) *web.Response {
	term, err := model.Query[models.Term]().WhereEq("taxonomy", r.PathValue("taxonomy")).WhereEq("slug", r.PathValue("term")).WhereEq("site", querySite(r, c.DefaultSite)).First(r)
	if err != nil {
		return web.Fail(err)
	}
	return resolvedSEO(r, seo.ResolveForTerm(r, &term, c.SiteName), term.URI)
}

func resolvedSEO(r *web.Request, m seo.ResolvedMeta, uri *string) *web.Response {
	if m.Canonical == "" && uri != nil {
		m.Canonical = strings.TrimRight(r.Root(), "/") + m.Path(*uri)
	}
	return Envelope(map[string]any{"title": m.FullTitle(), "description": m.Description, "robots": m.Robots, "canonical_url": m.Canonical,
		"og_title": m.OGTitle, "og_description": m.OGDescription, "og_type": m.OGType, "og_image": m.OGImage, "og_image_alt": m.OGImageAlt,
		"twitter_title": m.TwitterTitle, "twitter_description": m.TwitterDescription, "twitter_image": m.TwitterImage, "twitter_card": m.TwitterCard, "twitter_handle": m.TwitterHandle,
		"site_name": m.SiteName, "json_ld": m.JSONLD})
}
