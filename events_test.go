package gocms_test

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/ekrist1/gocms"
	"github.com/ekrist1/gocms/assets"
	"github.com/ekrist1/gocms/models"
)

// recorder is a package that writes down the CMS events it hears.
type recorder struct {
	heard *[]string
	fail  *bool
}

func (rec recorder) Register(app *laravel.Registrar) error {
	note := func(s string) { *rec.heard = append(*rec.heard, s) }
	app.Listeners(
		laravel.Listen(func(ctx context.Context, e models.EntrySaving) error {
			title, _ := e.Entry.Data.V["title"].(string)
			switch title {
			case "Forbidden":
				e.Entry.Data.V["title"] = "changed by the hook"
				return models.Reject("title", "Pick another title.")
			case "Broken":
				return errors.New("the hook broke")
			case "Rename me":
				e.Entry.Slug, e.Entry.Data.V["added"] = "renamed", "yes"
			}
			return nil
		}),
		laravel.Listen(func(ctx context.Context, e models.EntrySaved) error {
			kind := "created"
			if e.Previous != nil {
				kind = "updated from " + e.Previous.Slug
			}
			note("saved " + e.Entry.Slug + " " + kind + " by " + e.Author)
			if *rec.fail {
				return errors.New("a listener failed")
			}
			return nil
		}),
		laravel.Listen(func(ctx context.Context, e models.EntryPublished) error {
			note("published " + e.Entry.Slug)
			return nil
		}),
		laravel.Listen(func(ctx context.Context, e models.EntryUnpublished) error {
			note("unpublished " + e.Entry.Slug)
			return nil
		}),
		laravel.Listen(func(ctx context.Context, e models.EntryDeleted) error { note("deleted " + e.Entry.Slug); return nil }),
		laravel.Listen(func(ctx context.Context, e models.AssetUploaded) error {
			if e.Replaced {
				note("replaced " + e.Asset.Path)
			} else {
				note("uploaded " + e.Asset.Path)
			}
			return nil
		}),
		laravel.Listen(func(ctx context.Context, e models.AssetMoved) error {
			note("moved " + e.From + " to " + e.Asset.Path)
			return nil
		}),
		laravel.Listen(func(ctx context.Context, e models.AssetDeleted) error { note("removed " + e.Asset.Path); return nil }),
	)
	return nil
}

func expectEvents(t *testing.T, heard *[]string, want ...string) {
	t.Helper()
	if !slices.Equal(*heard, want) {
		t.Errorf("heard %q, want %q", *heard, want)
	}
	*heard = nil
}

func TestEntryEvents(t *testing.T) {
	heard, fail := []string{}, false
	client := extendedApp(t, gocms.New(), recorder{&heard, &fail})
	admin, token := seedAdminAndToken(t, client)
	ctx := client.Context()
	col := models.Collection{Handle: "news", Title: "News", Settings: db.NewJSON(models.CollectionSettings{
		Routes: map[string]string{"default": "/news/{slug}"}, Revisions: true})}
	if err := model.Create(ctx, &col); err != nil {
		t.Fatal(err)
	}
	api := client.WithToken(token)
	const entries = "/api/cms/collections/news/entries"
	find := func(slug string) models.Entry {
		t.Helper()
		e, err := model.Query[models.Entry]().WhereEq("collection", "news").WhereEq("slug", slug).First(ctx)
		if err != nil {
			t.Fatalf("%s: %v", slug, err)
		}
		return e
	}
	count := func() int {
		n, err := model.Query[models.Entry]().WhereEq("collection", "news").Count(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}

	api.PostJSON(entries, map[string]any{"data": map[string]any{"title": "One"}, "published": false}).AssertStatus(201)
	expectEvents(t, &heard, "saved one created by "+admin.Name)
	one := find("one")
	api.PatchJSON(entries+"/"+one.ID, map[string]any{"published": true}).AssertOK()
	expectEvents(t, &heard, "saved one updated from one by "+admin.Name, "published one")
	api.PatchJSON(entries+"/"+one.ID, map[string]any{"slug": "uno"}).AssertOK()
	expectEvents(t, &heard, "saved uno updated from one by "+admin.Name)
	api.PatchJSON(entries+"/"+one.ID, map[string]any{"published": false}).AssertOK()
	expectEvents(t, &heard, "saved uno updated from uno by "+admin.Name, "unpublished uno")

	// A refused entry is not stored, in the API or the control panel.
	api.PostJSON(entries, map[string]any{"data": map[string]any{"title": "Forbidden"}}).AssertStatus(422).AssertSee("Pick another title.")
	api.PatchJSON(entries+"/"+one.ID, map[string]any{"data": map[string]any{"title": "Forbidden"}}).AssertStatus(422)
	api.PostJSON(entries, map[string]any{"data": map[string]any{"title": "Broken"}}).AssertStatus(500)
	cp := client.ActingAs(&admin).WithoutRedirects()
	form := func(title, intent string) url.Values {
		return url.Values{"slug": {"from-cp"}, "blueprint": {"news"}, "intent": {intent}, "published": {"true"}, "field[title]": {title}}
	}
	body := cp.Post("/cp/collections/news/entries", form("Forbidden", "")).Body
	if !strings.Contains(body, "Pick another title.") || !strings.Contains(body, "Forbidden") || strings.Contains(body, "changed by the hook") {
		t.Error("the form should show the message and keep what was written")
	}
	if count() != 1 || find("uno").Data.V["title"] != "One" {
		t.Error("a refused entry was stored")
	}
	expectEvents(t, &heard)

	// Listeners can change the entry. Its address follows.
	api.PostJSON(entries, map[string]any{"data": map[string]any{"title": "Rename me"}, "published": true}).AssertStatus(201).AssertSee("/news/renamed")
	renamed := find("renamed")
	if *renamed.URI != "/news/renamed" || renamed.Data.V["added"] != "yes" {
		t.Errorf("got %s %v", *renamed.URI, renamed.Data.V)
	}
	expectEvents(t, &heard, "saved renamed created by "+admin.Name, "published renamed")

	// A conflict undoes the save, and a working copy is not a save.
	api.PatchJSON(entries+"/"+one.ID, map[string]any{"slug": "renamed"}).AssertStatus(422)
	cp.Post("/cp/collections/news/entries/"+one.ID, form("Draft", "working")).AssertStatus(302)
	cp.Post("/cp/collections/news/entries/"+one.ID, form("Forbidden", "working")).AssertSee("Pick another title.")
	expectEvents(t, &heard)

	// A failing listener doesn't undo or fail the save.
	fail = true
	api.PatchJSON(entries+"/"+one.ID, map[string]any{"slug": "still-saved"}).AssertOK()
	find("still-saved")
	fail, heard = false, nil

	api.Delete(entries + "/" + one.ID).AssertStatus(204)
	expectEvents(t, &heard, "deleted still-saved")
	api.Delete("/api/cms/collections/news").AssertStatus(204)
	expectEvents(t, &heard, "deleted renamed")
	if count() != 0 {
		t.Error("entries were left behind")
	}
}

func TestAssetEvents(t *testing.T) {
	heard, fail := []string{}, false
	client := extendedApp(t, gocms.New(), recorder{&heard, &fail})
	ctx := client.Context()
	c := models.AssetContainer{Handle: "files", Title: "Files", Disk: "public"}
	if err := model.Create(ctx, &c); err != nil {
		t.Fatal(err)
	}
	upload := func(folder, name string) models.AssetMeta {
		t.Helper()
		view, err := assets.Upload(ctx, &c, folder, name, strings.NewReader("hello"), "text/plain", nil)
		if err != nil {
			t.Fatal(err)
		}
		return view.AssetMeta
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	a := upload("docs", "a.txt")
	upload("docs", "a.txt")
	expectEvents(t, &heard, "uploaded docs/a.txt", "replaced docs/a.txt")
	check(assets.Rename(ctx, &c, &a, "b"))
	expectEvents(t, &heard, "moved docs/a.txt to docs/b.txt")
	_, err := assets.MoveFolder(ctx, &c, "docs", "", "papers")
	check(err)
	expectEvents(t, &heard, "moved docs/b.txt to papers/b.txt")
	check(assets.DeleteFolder(ctx, &c, "papers"))
	check(assets.Delete(ctx, &c, "papers/b.txt"))
	expectEvents(t, &heard, "removed papers/b.txt")
}

func TestEventsAreDocumented(t *testing.T) {
	source, err := os.ReadFile("models/events.go")
	if err != nil {
		t.Fatal(err)
	}
	docs, err := os.ReadFile("docs/extending.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range regexp.MustCompile(`type ((?:Entry|Asset)\w+) struct`).FindAllStringSubmatch(string(source), -1) {
		if !strings.Contains(string(docs), "| `"+m[1]+"` |") {
			t.Errorf("%s is not documented", m[1])
		}
	}
}

// model.Update skips values that equal the model's fields, so changing the model
// first would lose the change.
func TestSlugChangesAreStored(t *testing.T) {
	client := newTestApp(t, nil)
	admin, token := seedAdminAndToken(t, client)
	ctx := client.Context()
	tax := models.Taxonomy{Handle: "topics", Title: "Topics"}
	if err := model.Create(ctx, &tax); err != nil {
		t.Fatal(err)
	}
	term := models.Term{Taxonomy: "topics", Site: "default", Slug: "one", Data: db.NewJSON(map[string]any{"title": "One"})}
	if err := model.Create(ctx, &term); err != nil {
		t.Fatal(err)
	}
	slug := func() string {
		stored, err := model.Query[models.Term]().WhereEq("taxonomy", "topics").First(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return stored.Slug
	}
	client.WithToken(token).PatchJSON("/api/cms/taxonomies/topics/terms/one", map[string]any{"slug": "two"}).AssertOK().AssertSee(`"two"`)
	if got := slug(); got != "two" {
		t.Errorf("API: the slug is %q, want two", got)
	}
	client.ActingAs(&admin).WithoutRedirects().Post(fmt.Sprintf("/cp/taxonomies/topics/terms/%v", term.ID),
		url.Values{"title": {"Three"}, "slug": {"three"}}).AssertStatus(302)
	if got := slug(); got != "three" {
		t.Errorf("control panel: the slug is %q, want three", got)
	}
}
