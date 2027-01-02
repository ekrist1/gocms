package gocms_test

import (
	"net/url"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/model"

	"github.com/ekrist1/gocms/commands"
	"github.com/ekrist1/gocms/models"
)

func TestPreviewFullForm(t *testing.T) {
	client := newTestApp(t, nil)
	admin, _ := seedAdminAndToken(t, client)
	ctx := client.Context()
	if err := commands.SeedDemoData(ctx, "default", "public"); err != nil {
		t.Fatal(err)
	}
	cp := client.ActingAs(&admin).WithoutRedirects()
	e, err := model.Query[models.Entry]().WhereEq("collection", "blog").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	path := "/cp/collections/blog/entries/" + e.ID
	cp.Get(path).AssertOK()
	form := url.Values{
		"blueprint":                     {"blog"},
		"field[title]":                  {"Preview post"},
		"field[excerpt]":                {""},
		"json_field[content]":           {`[{"type":"paragraph","content":[{"type":"text","text":"` + strings.Repeat("Hello World ", 500) + `"}]}]`},
		"json_field[tags]":              {`["golang"]`},
		"extension[seo][title]":         {""},
		"extension[seo][description]":   {""},
		"extension[seo][canonical_url]": {""},
		"extension[seo][robots]":        {""},
		"extension[seo][image]":         {""},
		"published":                     {"true"},
		"slug":                          {e.Slug},
		"date":                          {"2027-01-01"},
	}
	res := cp.Post(path+"/preview", form)
	res.AssertOK().AssertSee("Preview post").AssertSee("Hello World")
	cp.Get(path).AssertOK().AssertDontSee("Preview post")
	cp.Post(path, form).AssertStatus(302)
	cp.Get(path).AssertOK().AssertSee("Preview post")
	form.Set("field[title]", "")
	cp.Post(path, form).AssertStatus(422).AssertSee("The Title field is required.").AssertSee("Hello World")
}

func TestCollectionRoutesAndRevisions(t *testing.T) {
	client := newTestApp(t, nil)
	admin, _ := seedAdminAndToken(t, client)
	ctx := client.Context()
	if err := commands.SeedDemoData(ctx, "default", "public"); err != nil {
		t.Fatal(err)
	}
	cp := client.ActingAs(&admin).WithoutRedirects()
	entry, err := model.Query[models.Entry]().WhereEq("collection", "blog").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	path := "/cp/collections/blog/entries/" + entry.ID
	settings := "/cp/collections/blog/settings"
	cp.Post(settings, url.Values{"route": {"/news/{{slug}}"}, "revisions": {"true"}}).AssertStatus(302)
	cp.Get("/cp/collections/blog").AssertOK().AssertSee("/news/")
	cp.Get("/news/" + entry.Slug).AssertOK()
	cp.Get(*entry.URI).AssertStatus(404)
	cp.Get(path).AssertOK().AssertSee("Save working copy")
	form := url.Values{"field[title]": {"Working title"}, "published": {"true"}, "blueprint": {"blog"}, "slug": {entry.Slug}, "intent": {"working"}}
	response := cp.Post(path, form)
	response.AssertStatus(302)
	cp.Get("/news/" + entry.Slug).AssertOK().AssertDontSee("Working title")
	versions, err := model.Query[models.EntryRevision]().WhereEq("entry_id", entry.ID).OrderBy("id").Get(ctx)
	if err != nil || len(versions) != 2 {
		t.Fatalf("expected original and working copy, got %d: %v", len(versions), err)
	}
	original := path + "?revision=" + strconv.FormatInt(versions[0].ID, 10)
	working := response.Header.Get("Location")
	cp.Get(working).AssertOK().AssertSee("Working title").AssertSee("Working copy")
	form.Set("intent", "apply")
	cp.Post(working, form).AssertStatus(302)
	cp.Get("/news/" + entry.Slug).AssertOK().AssertSee("Working title")
	cp.Get(original).AssertOK().AssertDontSee("Working title")
	form.Set("field[title]", entry.Title())
	cp.Post(original, form).AssertStatus(302)
	cp.Get("/news/" + entry.Slug).AssertOK().AssertDontSee("Working title")
	cp.Post(settings, url.Values{"route": {"/"}}).AssertStatus(302)
	cp.Get("/news/" + entry.Slug).AssertOK()
	cp.Post(settings, url.Values{"route": {""}}).AssertStatus(302)
	cp.Get("/news/" + entry.Slug).AssertStatus(404)
	cp.Get(path).AssertOK().AssertDontSee("Save working copy")
	cp.Get(working).AssertStatus(404)
}

func TestAPIRoutingAndRevisionHistory(t *testing.T) {
	client := newTestApp(t, nil)
	_, token := seedAdminAndToken(t, client)
	api := client.WithHeader("Authorization", "Bearer "+token)
	path := "/api/cms/collections/books"
	settings := map[string]any{"routes": map[string]string{"default": "/books/{category}/{{ slug }}"}, "revisions": true}
	api.PostJSON("/api/cms/collections", map[string]any{"title": "Books", "handle": "books", "settings": settings}).AssertStatus(201)
	api.PostJSON(path+"/entries", map[string]any{"data": map[string]any{"title": "First", "category": "fiction"}, "published": true}).AssertStatus(201)
	client.Get("/books/fiction/first").AssertOK()
	settings["routes"] = map[string]string{"default": "/read/{slug}"}
	api.PutJSON(path, map[string]any{"settings": settings}).AssertOK()
	client.Get("/read/first").AssertOK()
	api.PatchJSON(path+"/entries/first", map[string]any{"data": map[string]any{"title": "Next"}}).AssertOK()
	list, err := model.Query[models.EntryRevision]().OrderBy("id").Get(client.Context())
	if err != nil || len(list) != 2 || list[0].Snapshot.V.Data["title"] != "First" || list[1].Snapshot.V.Data["title"] != "Next" {
		t.Fatalf("unexpected revisions %#v, %v", list, err)
	}
}
