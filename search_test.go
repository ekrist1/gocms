package gocms_test

import (
	"context"
	"net/url"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/db"

	"github.com/ekrist1/gocms"
	"github.com/ekrist1/gocms/content"
	"github.com/ekrist1/gocms/models"
	"github.com/ekrist1/gocms/search"
)

type searchExample struct{}

func (searchExample) Register(app *laravel.Registrar) error {
	return search.For(app).Register(search.Index{Handle: "site", API: true, Collections: []string{"blog"}, Title: "title", Summary: []string{"excerpt"}, Body: []string{"content"}, Vocabulary: []string{"blåbær"}, Synonyms: map[string][]string{"fruit": {"blåbær"}}})
}

func TestSiteSearch(t *testing.T) {
	client := extendedApp(t, searchExample{}, gocms.New(func(c *gocms.Config) { c.APIPublicRead = true }))
	ctx := client.Context()
	create(t, client, models.Collection{Handle: "blog", Title: "Blog", Settings: db.NewJSON(models.CollectionSettings{Routes: map[string]string{"default": "/{slug}"}, Revisions: true})})
	save := func(slug, title, body, site, access string, published bool) models.Entry {
		t.Helper()
		e := models.Entry{Slug: slug, Site: site, Collection: "blog", Access: access, Published: published, Data: db.NewJSON(map[string]any{"title": title, "excerpt": body, "secret": "classified"})}
		if _, err := content.Save(ctx, &e, content.Change{Create: true}); err != nil {
			t.Fatal(err)
		}
		return e
	}
	e := save("berries", "Blåbær", "<script>Blåbær</script>", "default", "", true)
	save("other", "Another", "Blåbær", "default", "", true)
	closed := save("closed", "Private Blåbær", "", "default", "members", true)
	save("draft", "Draft Blåbær", "", "default", "", false)
	save("translation", "French Blåbær", "", "fr", "", true)
	find := func(text string, total int) search.Results {
		t.Helper()
		out, err := search.From(ctx).Search(ctx, "site", search.Query{Text: text, Facets: true, PerPage: 1})
		if err != nil || out.Total != total {
			t.Fatalf("search %q got %+v, %v", text, out, err)
		}
		return out
	}
	out := find("BLÅB", 2)
	if out.Items[0].ID != e.ID || out.Next() != 2 || out.Collections["blog"] != 2 || strings.Contains(string(out.Items[0].Highlight()), "<script>") {
		t.Fatalf("ranking or escaping: %+v", out)
	}
	find("fruit", 2)
	find("blåbær", 2)
	find("blåber", 2)
	find("classified", 0)
	if err := search.From(ctx).Register(search.Index{Handle: "ranked", Title: "title", Collections: []string{"blog"}, Driver: rankedIDs{closed.ID, e.ID}}); err != nil {
		t.Fatal(err)
	}
	if err := content.ReindexSearch(ctx, "ranked", "default"); err != nil {
		t.Fatal(err)
	}
	ranked, err := search.From(ctx).Search(ctx, "ranked", search.Query{Text: "any", Facets: true})
	if err != nil || ranked.Total != 1 || ranked.Items[0].ID != e.ID {
		t.Fatalf("driver %+v, %v", ranked, err)
	}

	find(" '* ", 0)
	find("AND", 0)
	client.Get("/api/cms/search/site?q=fruit").AssertOK().AssertSee("berries").AssertDontSee("Private").AssertDontSee("classified")
	client.Get("/api/cms/search/_panel?q=fruit").AssertStatus(404)
	admin, _ := seedAdminAndToken(t, client)
	cp := client.ActingAs(&admin).WithoutRedirects()
	cp.Get("/cp/finder?q=Draft").AssertOK().AssertSee("Draft")
	cp.Get("/cp/search").AssertOK().AssertSee("Search indexes")
	cp.Post("/cp/search/site/rebuild", url.Values{}).AssertStatus(302)
	client.Command("cms:search:status").AssertSuccessful()
	client.Command("cms:search:clear --index=site").AssertSuccessful()
	find("fruit", 0)
	client.Command("cms:search:reindex --index=site").AssertSuccessful()
	find("fruit", 2)
	if err := content.Reindex(ctx, false); err != nil {
		t.Fatal(err)
	}
	find("fruit", 2)
	e.Data.V["title"] = "Working"
	if _, err := content.Save(ctx, &e, content.Change{Working: true}); err != nil {
		t.Fatal(err)
	}
	find("Working", 0)
	e.Data.V[search.ExclusionKey] = true
	if _, err := content.Save(ctx, &e, content.Change{}); err != nil {
		t.Fatal(err)
	}
	find("fruit", 1)
	if err := models.DeleteEntry(ctx, &e); err != nil {
		t.Fatal(err)
	}
	find("fruit", 1)
}

type rankedIDs []string

func (ids rankedIDs) Candidates(context.Context, string, search.Query) ([]string, error) {
	return ids, nil
}

func TestSearchPublicationAndTranslations(t *testing.T) {
	client := extendedApp(t, gocms.New(), searchExample{})
	ctx := client.Context()
	create(t, client, models.Collection{Handle: "blog", Title: "Blog", Settings: db.NewJSON(models.CollectionSettings{
		Routes: map[string]string{"default": "/{slug}", "no": "/no/{slug}"}, Dated: true, FutureDateBehavior: "private",
	})})
	now := time.Now().UTC()
	future := now.Add(24 * time.Hour)
	e := models.Entry{Collection: "blog", Slug: "origin", Date: &future, Published: true, Data: db.NewJSON(map[string]any{"title": "English", "excerpt": "Sunrise"})}
	save := func(e *models.Entry, create bool) {
		t.Helper()
		if _, err := content.Save(ctx, e, content.Change{Create: create}); err != nil {
			t.Fatal(err)
		}
	}
	find := func(site, word string, n int) {
		t.Helper()
		result, err := search.From(ctx).Search(ctx, "site", search.Query{Site: site, Text: word})
		if err != nil || result.Total != n {
			t.Fatalf("site %s search %q: %+v, %v", site, word, result, err)
		}
	}
	save(&e, true)
	find("default", "sunrise", 0)
	e.Date = &now
	save(&e, false)
	find("default", "sunrise", 1)
	child := models.Entry{Collection: "blog", Slug: "child", Site: "no", OriginID: &e.ID, Published: true, Date: &now, Data: db.NewJSON(map[string]any{"title": "Norsk"})}
	save(&child, true)
	find("no", "sunrise", 1)
	e.Data.V["excerpt"] = "Sunset"
	save(&e, false)
	find("no", "sunrise", 0)
	find("no", "sunset", 1)
	if err := models.DeleteEntry(ctx, &e); err != nil {
		t.Fatal(err)
	}
	find("no", "sunset", 0)
	find("no", "norsk", 1)
	find("default", "sunset", 0)
}

func TestSearchBardExtraction(t *testing.T) {
	value := []any{
		map[string]any{"type": "paragraph", "content": []any{map[string]any{"type": "text", "text": "Welcome"}}},
		map[string]any{"type": "set", "attrs": map[string]any{"values": map[string]any{"private": "hidden"}}},
	}
	if got := search.PlainText(value); got != "Welcome" {
		t.Fatalf("unexpected text %q", got)
	}
}

func TestTranslatedSearchExclusion(t *testing.T) {
	client := extendedApp(t, gocms.New(func(c *gocms.Config) { c.APIPublicRead = true }), searchExample{})
	ctx := client.Context()
	admin, _ := seedAdminAndToken(t, client)
	create(t, client, models.Collection{Handle: "blog", Title: "Blog", Settings: db.NewJSON(models.CollectionSettings{
		Routes: map[string]string{"default": "/{slug}", "fr": "/fr/{slug}"},
	})})
	origin := models.Entry{Collection: "blog", Slug: "house", Published: true, Data: db.NewJSON(map[string]any{"title": "House", search.ExclusionKey: true})}
	if _, err := content.Save(ctx, &origin, content.Change{Create: true}); err != nil {
		t.Fatal(err)
	}
	child := models.Entry{Collection: "blog", Slug: "maison", Site: "fr", OriginID: &origin.ID, Published: true, Data: db.NewJSON(map[string]any{"title": "Maison"})}
	if _, err := content.Save(ctx, &child, content.Change{Create: true}); err != nil {
		t.Fatal(err)
	}
	cp := client.ActingAs(&admin).WithoutRedirects()
	edit := "/cp/collections/blog/entries/" + child.ID
	const checked = `name="exclude_from_search" value="true" checked`
	const api = "/api/cms/search/site?q=maison"
	cp.Get(edit).AssertOK().AssertSee(checked)
	client.Get(api + "&site=fr").AssertOK().AssertDontSee("Maison")
	form := url.Values{"field[title]": {"Maison"}, "slug": {"maison"}, "published": {"true"}, "exclude_from_search": {"true"}}
	cp.Post(edit, form).AssertStatus(302)
	stored, err := db.Table("entries").WhereEq("id", child.ID).Value[db.JSON[map[string]any]](ctx, "data")
	if err != nil || stored.V[search.ExclusionKey] != nil {
		t.Fatalf("unchanged setting should still inherit: %v %v", stored, err)
	}
	form.Del("exclude_from_search")
	cp.Post(edit, form).AssertStatus(302)
	cp.Get(edit).AssertOK().AssertDontSee(checked)
	client.Get(api + "&site=fr").AssertOK().AssertSee("Maison")
	client.Get(api).AssertOK().AssertDontSee("Maison")
}
