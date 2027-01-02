package gocms_test

import (
	"net/url"
	"strings"
	"testing"
	"testing/fstest"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/ekrist1/gocms"
	"github.com/ekrist1/gocms/models"
)

func TestTemplateAndLayoutSelection(t *testing.T) {
	views := fstest.MapFS{}
	for name, body := range map[string]string{
		"base":         `<html><body>BASE {{block "content" .}}{{.Content}}{{end}}</body></html>`,
		"wide":         `<html><body>WIDE {{.Title}} {{.Content}}</body></html>`,
		"old":          `<html><body>OLD {{block "content" .}}{{end}}</body></html>`,
		"news/show":    `{{template "base" .}}{{define "content"}}show {{.Title}}{{end}}`,
		"news/long":    `{{template "base" .}}{{define "content"}}long {{.Title}}{{end}}`,
		"news/plain":   `plain {{.Title}} & co`,
		"topics/show":  `{{template "base" .}}{{define "content"}}topic {{.Title}}{{end}}`,
		"topics/other": `other topic {{.Title}}`,
	} {
		views["resources/views/"+name+".html"] = &fstest.MapFile{Data: []byte(body)}
	}
	sub, err := views.Sub("resources/views")
	if err != nil {
		t.Fatal(err)
	}
	client := laraveltest.New(t, laravel.Options{
		Drivers: testDrivers,
		Views:   sub,
		Packages: []laravel.Package{gocms.New(func(cfg *gocms.Config) {
			cfg.AssetDisk = "public"
			cfg.Templates = []gocms.View{{Name: "news.plain", Label: "Plain page"}}
			cfg.Layouts = []gocms.View{{Name: "wide", Label: "Wide"}, {Name: "base"}}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabase()}), laraveltest.RefreshDatabase, laraveltest.FakeDisk("public"))
	ctx := client.Context()
	admin, _ := seedAdminAndToken(t, client)

	col := models.Collection{Handle: "news", Title: "News", Settings: db.NewJSON(models.CollectionSettings{Routes: map[string]string{"default": "/news/{slug}"}})}
	if err := model.Create(ctx, &col); err != nil {
		t.Fatal(err)
	}
	uri := "/news/a"
	create(t, client, simpleBlueprint("collections.news", "long", blueprintField("title", "text", nil)))
	entry := models.Entry{ID: "a", Site: "default", Collection: "news", Blueprint: "long", Slug: "a", URI: &uri, Published: true}
	if err := model.Create(ctx, &entry); err != nil {
		t.Fatal(err)
	}

	page := func(name, template, layout string, data map[string]any, want string) {
		t.Helper()
		settings := col.Settings.V
		settings.Template, settings.Layout = template, layout
		stored, err := model.Find[models.Collection](ctx, col.ID)
		if err != nil {
			t.Fatal(err)
		}
		if err := models.UpdateCollection(ctx, &stored, "News", settings); err != nil {
			t.Fatal(err)
		}
		e, err := model.Find[models.Entry](ctx, "a")
		if err != nil {
			t.Fatal(err)
		}
		data["title"] = "Hi"
		if err := model.Update(ctx, &e, db.Values{"data": db.NewJSON(data)}); err != nil {
			t.Fatal(err)
		}
		body := strings.Join(strings.Fields(client.Get("/news/a").AssertOK().Body), " ")
		if want = "<html><body>" + want + "</body></html>"; body != want && body != strings.TrimSuffix(strings.TrimPrefix(want, "<html><body>"), "</body></html>") {
			t.Errorf("%s: got %q, want %q", name, body, want)
		}
	}
	none := func() map[string]any { return map[string]any{} }
	page("nothing chosen", "", "", none(), "BASE show Hi")
	page("by blueprint", "@blueprint", "", none(), "BASE long Hi")
	page("another layout for a template that names its own", "@blueprint", "wide", none(), "WIDE Hi long Hi")
	page("template without a layout", "news/plain", "", none(), "plain Hi & co")
	page("template without a layout, in one", "news/plain", "base", none(), "BASE plain Hi & co")
	page("the entry wins", "@blueprint", "base", map[string]any{"template": "news.plain", "layout": "wide"}, "WIDE Hi plain Hi & co")
	page("missing views fall back", "@blueprint", "base", map[string]any{"template": "gone", "layout": "gone"}, "BASE long Hi")
	page("a layout that can't show content is skipped", "@blueprint", "old", none(), "BASE long Hi")

	// Terms follow their taxonomy.
	tax := models.Taxonomy{Handle: "topics", Title: "Topics", Settings: db.NewJSON(models.TaxonomySettings{Layout: "wide"})}
	termURI := "/topics/go"
	term := models.Term{ID: "t", Site: "default", Taxonomy: "topics", Slug: "go", URI: &termURI, Data: db.NewJSON(map[string]any{"title": "Go"})}
	if err := model.Create(ctx, &tax); err != nil {
		t.Fatal(err)
	}
	if err := model.Create(ctx, &term); err != nil {
		t.Fatal(err)
	}
	client.Get("/topics/go").AssertOK().AssertSee("WIDE Go topic Go")

	// The forms.
	cp := client.ActingAs(&admin)
	settings := "/cp/collections/news/settings"
	form := func(extra ...string) url.Values {
		v := url.Values{"configure": {"true"}, "title": {"News"}, "route": {"/news/{slug}"}}
		for i := 0; i < len(extra); i += 2 {
			v.Set(extra[i], extra[i+1])
		}
		return v
	}
	stored := func() models.CollectionSettings {
		c, err := model.Find[models.Collection](ctx, col.ID)
		if err != nil {
			t.Fatal(err)
		}
		return c.Settings.V
	}
	page("before the form", "@blueprint", "gone", none(), "BASE long Hi")
	cp.Get("/cp/collections/news?settings=1").AssertOK().AssertSee("Match the blueprint").AssertSee("The view “gone” doesn’t exist")
	cp.Post(settings, form())
	if s := stored(); s.Template != "@blueprint" || s.Layout != "gone" {
		t.Errorf("a form without the pickers changed them: %q %q", s.Template, s.Layout)
	}
	cp.WithoutRedirects().Post(settings, form("view[template]", "cms::cp.users")).AssertStatus(422)
	cp.Post(settings, form("view[template]", "", "view[layout]", "wide"))
	if s := stored(); s.Template != "" || s.Layout != "wide" {
		t.Errorf("got %q %q", s.Template, s.Layout)
	}

	save := "/cp/collections/news/entries/a"
	entryForm := func(template string) url.Values {
		return url.Values{"blueprint": {"long"}, "slug": {"a"}, "published": {"true"}, "field[title]": {"Hi"}, "view[template]": {template}, "view[layout]": {""}}
	}
	cp.Get(save).AssertOK().AssertSee("Plain page")
	cp.WithoutRedirects().Post(save, entryForm("cms::cp.users")).AssertStatus(422)
	cp.Post("/cp/collections/news/entries/a/preview", entryForm("news.plain")).AssertOK().AssertSee("WIDE Hi plain Hi")
	for _, choice := range []string{"news.plain", ""} {
		cp.Post(save, entryForm(choice))
		e, err := model.Find[models.Entry](ctx, "a")
		if err != nil {
			t.Fatal(err)
		}
		if _, has := e.Data.V["template"]; e.StringField("template") != choice || has != (choice != "") {
			t.Errorf("chose %q, stored %v", choice, e.Data.V)
		}
	}
}
