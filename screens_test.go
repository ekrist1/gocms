package gocms_test

import (
	"net/url"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/ekrist1/gocms/models"
)

func TestRedirectFormIsChecked(t *testing.T) {
	client := newTestApp(t, nil)
	admin, _ := seedAdminAndToken(t, client)
	cp := client.ActingAs(&admin).WithoutRedirects()
	for message, form := range map[string]url.Values{
		"Enter where to send visitors": {"source": {"/old"}},
		"isn’t valid":                  {"source": {"^/p/("}, "destination": {"/x"}, "match_type": {"regex"}},
		"Put a * in the address":       {"source": {"/old"}, "destination": {"/x"}, "match_type": {"wildcard"}},
		"redirect the page to itself":  {"source": {"old/"}, "destination": {"/Old"}},
		"Enter only the path":          {"source": {"https://example.com/old"}, "destination": {"/x"}},
	} {
		cp.Post("/cp/redirects", form).AssertStatus(422).AssertSee(message).AssertSee(form.Get("source"))
	}
	if n, _ := model.Query[models.Redirect]().Count(client.Context()); n != 0 {
		t.Fatalf("%d redirects were stored", n)
	}

	cp.Post("/cp/redirects", url.Values{"source": {"gone"}, "destination": {"/ignored"}, "type": {"410"}}).AssertStatus(302)
	rec, err := model.Query[models.Redirect]().First(client.Context())
	if err != nil || rec.Source != "/gone" || rec.Destination != "" || !rec.Enabled {
		t.Fatalf("stored %+v, %v", rec, err)
	}
	cp.Post("/cp/redirects/"+rec.ID, url.Values{"source": {"/gone"}, "destination": {"/here"}, "type": {"302"}, "enabled": {"false"}}).AssertStatus(302)
	rec, _ = model.Query[models.Redirect]().First(client.Context())
	if rec.Destination != "/here" || rec.Type != 302 || rec.Enabled {
		t.Fatalf("updated to %+v", rec)
	}
	cp.Get("/gone").AssertStatus(404)
}

func TestSEOFormKeepsOtherSettings(t *testing.T) {
	client := newTestApp(t, nil)
	admin, _ := seedAdminAndToken(t, client)
	rec := models.SEODefault{Handle: "site", Site: "default", Data: db.NewJSON(models.SEODefaultData{
		TitleTemplate: "%s | Old", SitemapChangeFreq: "daily", JSONLD: map[string]any{"@type": "Organization"},
	})}
	if err := model.Create(client.Context(), &rec); err != nil {
		t.Fatal(err)
	}
	cp := client.ActingAs(&admin).WithoutRedirects()
	cp.Get("/cp/seo").AssertOK().AssertSee("%s | Old")
	cp.Post("/cp/seo", url.Values{"site_name": {"New"}, "template[title]": {"%s | New"}}).AssertStatus(302)
	rec, err := model.Query[models.SEODefault]().First(client.Context())
	data := rec.Data.V
	if err != nil || data.SiteName != "New" || data.TitleTemplate != "%s | New" || data.SitemapChangeFreq != "daily" || data.JSONLD["@type"] != "Organization" {
		t.Fatalf("stored %+v, %v", data, err)
	}
}

func TestGlobalSetPage(t *testing.T) {
	client := newTestApp(t, nil)
	admin, _ := seedAdminAndToken(t, client)
	cp := client.ActingAs(&admin).WithoutRedirects()
	cp.Post("/cp/globals", url.Values{"title": {"Contact"}}).AssertStatus(302).AssertHeader("Location", "/cp/globals/contact")
	cp.Post("/cp/globals/contact", url.Values{"data_json": {`{"phone":"123"}`}}).AssertStatus(302)
	cp.Get("/cp/globals/contact").AssertOK().AssertSee("phone")
	cp.Get("/cp/globals").AssertOK().AssertSee("phone")
	cp.Get("/cp/globals/missing").AssertStatus(404)
	cp.Post("/cp/globals/missing", url.Values{"data_json": {`{}`}}).AssertStatus(404)
}
