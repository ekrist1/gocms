package gocms_test

import (
	"bytes"
	"encoding/json"
	"html/template"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/ekrist1/gocms"
	"github.com/ekrist1/gocms/assets"
	"github.com/ekrist1/gocms/bard"
	"github.com/ekrist1/gocms/blueprint"
	"github.com/ekrist1/gocms/commands"
	"github.com/ekrist1/gocms/importer"
	"github.com/ekrist1/gocms/models"
)

func newTestApp(t testing.TB, configure func(*gocms.Config), with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()

	pkg := gocms.New(func(cfg *gocms.Config) {
		cfg.AssetDisk = "public"
		cfg.APIPublicRead = true // delivery tests explicitly enable public reads
		if configure != nil {
			configure(cfg)
		}
	})

	opts := append([]laraveltest.Option{
		laraveltest.Env(map[string]string{
			"DATABASE_URL": testDatabase(),
		}),
		laraveltest.RefreshDatabase,
		laraveltest.FakeDisk("public"),
	}, with...)

	return laraveltest.New(t, laravel.Options{
		Drivers:  testDrivers,
		Packages: []laravel.Package{pkg},
	}, opts...)
}

func seedAdminAndToken(t testing.TB, client *laraveltest.Client) (models.User, string) {
	t.Helper()
	ctx := client.Context()
	hashed, err := hash.Make(ctx, "secretpass123")
	if err != nil {
		t.Fatalf("hash.Make: %v", err)
	}
	admin := models.User{
		Name:        "Super Admin",
		Email:       "super@example.com",
		Password:    hashed,
		Super:       true,
		Roles:       db.NewJSON([]string{}),
		Groups:      db.NewJSON([]string{}),
		Preferences: db.NewJSON(map[string]any{}),
		Data:        db.NewJSON(map[string]any{}),
	}
	if err := model.Create(ctx, &admin); err != nil {
		t.Fatalf("create admin: %v", err)
	}
	_, token, err := models.CreateToken(ctx, &admin, "cms_", "test-suite")
	if err != nil {
		t.Fatalf("create token: %v", err)
	}
	return admin, token
}

func TestBardRenderAndPlainText(t *testing.T) {
	doc := []any{
		map[string]any{
			"type":    "heading",
			"attrs":   map[string]any{"level": 2},
			"content": []any{map[string]any{"type": "text", "text": "Hello Bard"}},
		},
		map[string]any{
			"type": "paragraph",
			"content": []any{
				map[string]any{"type": "text", "text": "Visit "},
				map[string]any{
					"type": "text",
					"text": "Laravel Go",
					"marks": []any{
						map[string]any{"type": "bold"},
						map[string]any{"type": "link", "attrs": map[string]any{"href": "https://go.laravel.com", "target": "_blank"}},
					},
				},
				map[string]any{
					"type": "text",
					"text": " bad",
					"marks": []any{
						map[string]any{"type": "link", "attrs": map[string]any{"href": "javascript:alert(1)"}},
					},
				},
			},
		},
		map[string]any{
			"type": "set",
			"attrs": map[string]any{
				"id":      "s1",
				"enabled": true,
				"values": map[string]any{
					"type":    "callout",
					"tone":    "warning",
					"heading": "Heads up",
					"body":    "Statamic sets work seamlessly.",
				},
			},
		},
		map[string]any{
			"type": "set",
			"attrs": map[string]any{
				"id":      "s2",
				"enabled": false,
				"values":  map[string]any{"type": "callout", "heading": "Hidden Set"},
			},
		},
		map[string]any{
			"type": "set",
			"attrs": map[string]any{
				"id":      "s3",
				"enabled": true,
				"values":  map[string]any{"type": "hero_custom", "label": "Custom Rendered"},
			},
		},
	}

	rendered := string(bard.Render(doc, bard.RenderOptions{
		SetRenderers: map[string]bard.SetRenderer{
			"hero_custom": func(_ string, values map[string]any) template.HTML {
				return template.HTML("<section class=\"custom-hero\">" + values["label"].(string) + "</section>")
			},
		},
	}))

	for _, want := range []string{
		"<h2>Hello Bard</h2>",
		`href="https://go.laravel.com"`,
		"<strong>Laravel Go</strong>",
		"Heads up",
		"Statamic sets work seamlessly.",
		`<section class="custom-hero">Custom Rendered</section>`,
	} {
		if !strings.Contains(rendered, want) {
			t.Errorf("rendered Bard HTML missing %q:\n%s", want, rendered)
		}
	}
	if strings.Contains(rendered, "javascript:") {
		t.Errorf("unsafe javascript: URL was not stripped:\n%s", rendered)
	}
	if strings.Contains(rendered, "Hidden Set") {
		t.Errorf("disabled set should not render:\n%s", rendered)
	}

	plain := bard.PlainText(doc)
	if !strings.Contains(plain, "Hello Bard") || !strings.Contains(plain, "Statamic sets work seamlessly.") {
		t.Errorf("unexpected PlainText: %q", plain)
	}
}

func TestBlueprintFieldsetImportAndValidation(t *testing.T) {
	client := newTestApp(t, nil)
	ctx := client.Context()

	fs := models.Fieldset{
		Handle: "seo_fields",
		Data: db.NewJSON(map[string]any{
			"title": "SEO Fields",
			"fields": []any{
				map[string]any{
					"handle": "title",
					"field":  map[string]any{"type": "text", "display": "SEO Title", "validate": "max:60"},
				},
			},
		}),
	}
	if err := model.Create(ctx, &fs); err != nil {
		t.Fatalf("create fieldset: %v", err)
	}

	bp := models.Blueprint{
		Namespace: "collections.blog",
		Handle:    "article",
		Data: db.NewJSON(map[string]any{
			"title": "Article",
			"tabs": map[string]any{
				"main": map[string]any{
					"display": "Main",
					"sections": []any{
						map[string]any{
							"display": "Content",
							"fields": []any{
								map[string]any{"handle": "title", "field": map[string]any{"type": "text", "display": "Title", "validate": []any{"required", "min:3"}}},
								map[string]any{"handle": "contact_email", "field": map[string]any{"type": "text", "display": "Email", "validate": "email"}},
								map[string]any{"import": "seo_fields", "prefix": "seo_"},
							},
						},
					},
				},
			},
		}),
	}
	if err := model.Create(ctx, &bp); err != nil {
		t.Fatalf("create blueprint: %v", err)
	}

	resolved, err := blueprint.FindAndResolve(ctx, "collections.blog", "article")
	if err != nil {
		t.Fatalf("FindAndResolve: %v", err)
	}
	if len(resolved.Fields) != 3 {
		t.Fatalf("got %d resolved fields, want 3", len(resolved.Fields))
	}
	if resolved.Fields[2].Handle != "seo_title" {
		t.Errorf("got imported field handle %q, want seo_title", resolved.Fields[2].Handle)
	}

	verrs := blueprint.ValidateData(resolved, map[string]any{
		"title":         "Hi",
		"contact_email": "not-an-email",
	})
	if !verrs.HasErrors() {
		t.Fatal("expected blueprint validation errors, got none")
	}
	if len(verrs["title"]) == 0 || len(verrs["contact_email"]) == 0 {
		t.Errorf("expected errors on title and contact_email, got %v", verrs)
	}
}

func TestRESTAPICRUDAndPermissions(t *testing.T) {
	client := newTestApp(t, nil)
	_, token := seedAdminAndToken(t, client)
	authHeader := "Bearer " + token

	// 1. Unauthenticated write is rejected with 401
	client.PostJSON("/api/cms/collections", map[string]any{"handle": "news", "title": "News"}).
		AssertStatus(http.StatusUnauthorized)

	// 2. Create collection via API
	client.WithHeader("Authorization", authHeader).
		PostJSON("/api/cms/collections", map[string]any{
			"handle": "articles",
			"title":  "Articles",
			"settings": map[string]any{
				"routes":                map[string]string{"default": "/articles/{slug}"},
				"dated":                 true,
				"default_publish_state": true,
			},
		}).
		AssertStatus(http.StatusCreated)

	// 3. Create published and draft entries with Bard JSON
	client.WithHeader("Authorization", authHeader).
		PostJSON("/api/cms/collections/articles/entries", map[string]any{
			"slug":      "first-post",
			"published": true,
			"data": map[string]any{
				"title": "First GoCMS Article",
				"content": []any{
					map[string]any{"type": "paragraph", "content": []any{map[string]any{"type": "text", "text": "Hello API"}}},
				},
			},
		}).
		AssertStatus(http.StatusCreated)

	client.WithHeader("Authorization", authHeader).
		PostJSON("/api/cms/collections/articles/entries", map[string]any{
			"slug":      "secret-draft",
			"published": false,
			"data":      map[string]any{"title": "Secret Draft"},
		}).
		AssertStatus(http.StatusCreated)

	// 4. Public read sees only published entries & supports filtering
	client.Get("/api/cms/collections/articles/entries?filter[slug:contains]=first").
		AssertOK().
		AssertSee("First GoCMS Article").
		AssertDontSee("Secret Draft")

	// 5. Taxonomies, Terms, Globals, SEO, Redirects via API
	client.WithHeader("Authorization", authHeader).
		PostJSON("/api/cms/taxonomies", map[string]any{"handle": "topics", "title": "Topics"}).
		AssertStatus(http.StatusCreated)
	client.WithHeader("Authorization", authHeader).
		PostJSON("/api/cms/taxonomies/topics/terms", map[string]any{"slug": "golang", "data": map[string]any{"title": "Golang"}}).
		AssertStatus(http.StatusCreated)
	client.Get("/api/cms/taxonomies/topics/terms/golang").AssertOK().AssertSee("Golang")

	client.WithHeader("Authorization", authHeader).
		PostJSON("/api/cms/globals", map[string]any{"handle": "footer", "title": "Footer", "data": map[string]any{"copyright": "2027 GoCMS"}}).
		AssertStatus(http.StatusCreated)
	client.WithHeader("Authorization", authHeader).Get("/api/cms/globals/footer").AssertOK().AssertSee("2027 GoCMS")

	// 6. Verify /api/cms/users requires authentication
	client.Get("/api/cms/users").AssertStatus(http.StatusUnauthorized)
	client.WithHeader("Authorization", authHeader).Get("/api/cms/users").AssertOK().AssertSee("super@example.com")
}

func TestFrontendRenderingSEOAndRedirects(t *testing.T) {
	client := newTestApp(t, nil)
	if err := commands.SeedDemoData(client.Context(), "default", "public"); err != nil {
		t.Fatalf("SeedDemoData: %v", err)
	}

	// Home page resolves "/" and renders Bard Sets
	client.Get("/").
		AssertOK().
		AssertSee("Welcome to GoCMS").
		AssertSee("Statamic Data Parity, Database-First")

	// Blog post resolves "/blog/hello-laravel-go" with SEO tags
	client.Get("/blog/hello-laravel-go").
		AssertOK().
		AssertSee("Hello Laravel Go & Bard Sets").
		AssertSee("Single binary speed meets Statamic-grade editorial ergonomics.")

	// Sitemap & Robots
	client.Get("/sitemap.xml").
		AssertOK().
		AssertSee("/blog/hello-laravel-go")
	client.Get("/robots.txt").
		AssertOK().
		AssertSee("Sitemap:")

	// Exact redirect /welcome -> / (301) and hit count increment
	client.WithoutRedirects().Get("/welcome").
		AssertStatus(http.StatusMovedPermanently).
		AssertHeader("Location", "/")

	redir, err := model.Query[models.Redirect]().WhereEq("source", "/welcome").First(client.Context())
	if err != nil {
		t.Fatalf("find redirect: %v", err)
	}
	if redir.Hits != 1 {
		t.Errorf("got redirect hits=%d, want 1", redir.Hits)
	}

	// Wildcard redirect /old-blog/* -> /blog/$1
	wild := models.Redirect{
		Source:      "/old-blog/*",
		Destination: "/blog/$1",
		Type:        302,
		MatchType:   "wildcard",
		Enabled:     true,
	}
	if err := model.Create(client.Context(), &wild); err != nil {
		t.Fatalf("create wildcard redirect: %v", err)
	}
	client.WithoutRedirects().Get("/old-blog/hello-laravel-go").
		AssertStatus(http.StatusFound).
		AssertHeader("Location", "/blog/hello-laravel-go")
}

func TestControlPanelAuthAndOptionalUISDK(t *testing.T) {
	// With UI-SDK enabled (default)
	client := newTestApp(t, func(cfg *gocms.Config) { cfg.UISDK = true })
	admin, _ := seedAdminAndToken(t, client)

	// Guest redirected to /cp/login
	client.WithoutRedirects().Get("/cp").AssertStatus(http.StatusFound)
	client.Get("/cp/login").AssertOK().AssertSee("https://ui-sdk.dev/web.js")

	// Seed demo data and verify every CP view renders cleanly with 200 OK
	if err := commands.SeedDemoData(client.Context(), "default", "public"); err != nil {
		t.Fatalf("SeedDemoData: %v", err)
	}
	authed := client.ActingAs(&admin)
	for _, path := range []string{
		"/cp",
		"/cp/collections",
		"/cp/collections/blog",
		"/cp/collections/blog/create",
		"/cp/taxonomies",
		"/cp/taxonomies/tags",
		"/cp/globals",
		"/cp/blueprints",
		"/cp/assets",
		"/cp/users",
		"/cp/seo",
		"/cp/redirects",
	} {
		authed.Get(path).AssertOK()
	}

	// Verify embedded vendor assets (bard.js & cp.css) are served
	client.Get("/vendor/cms/bard.js").AssertOK().AssertSee("cmsBardEditor")
	client.Get("/vendor/cms/cp.css").AssertOK().AssertSee("bard-editable")
}

func TestControlPanelWithoutUISDK(t *testing.T) {
	clientNoUI := newTestApp(t, func(cfg *gocms.Config) { cfg.UISDK = false })
	admin2, _ := seedAdminAndToken(t, clientNoUI)

	clientNoUI.ActingAs(&admin2).Get("/cp").
		AssertOK().
		AssertSee("UI-SDK Off").
		AssertDontSee("https://ui-sdk.dev/web.js")
}

func TestStatamicDirectoryImporterPreservesDataStructure(t *testing.T) {
	client := newTestApp(t, nil)
	tmp := t.TempDir()

	write := func(rel, content string) {
		full := filepath.Join(tmp, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	write("content/collections/blog.yaml", `title: Blog
route: '/blog/{slug}'
date: true
taxonomies:
  - tags
`)
	write("content/collections/blog/2026-12-01.migrated-from-statamic.md", `---
id: 11111111-2222-3333-4444-555555555555
blueprint: blog
title: 'Migrated Directly From Statamic'
tags:
  - go
  - statamic
content:
  - type: paragraph
    content:
      - type: text
        text: 'Copied straight from Statamic with zero structural changes.'
  - type: set
    attrs:
      id: set_abc
      enabled: true
      values:
        type: callout
        heading: 'Zero Manipulation'
        body: 'Exact Bard ProseMirror JSON.'
---
`)
	write("content/taxonomies/tags.yaml", "title: Tags\ncollections:\n  - blog\n")
	write("content/taxonomies/tags/statamic.yaml", "title: Statamic\n")
	write("content/globals/site.yaml", "title: Site\ndata:\n  brand: 'Imported Brand'\n")
	write("resources/blueprints/collections/blog/blog.yaml", `title: Blog
tabs:
  main:
    display: Main
    sections:
      - display: Content
        fields:
          - handle: title
            field:
              type: text
              display: Title
`)

	sum, err := importer.ImportStatamicDir(client.Context(), tmp, "default")
	if err != nil {
		t.Fatalf("ImportStatamicDir: %v", err)
	}
	if sum.Collections != 1 || sum.Entries != 1 || sum.Taxonomies != 1 || sum.Terms != 1 || sum.Globals != 1 || sum.Blueprints != 1 {
		t.Fatalf("unexpected import summary: %+v", sum)
	}

	entry, err := model.Find[models.Entry](client.Context(), "11111111-2222-3333-4444-555555555555")
	if err != nil {
		t.Fatalf("find imported entry: %v", err)
	}
	if entry.Title() != "Migrated Directly From Statamic" {
		t.Errorf("got title %q", entry.Title())
	}
	if entry.URI == nil || *entry.URI != "/blog/migrated-from-statamic" {
		t.Errorf("got URI %v", entry.URI)
	}

	// Verify imported Bard JSON renders straight to HTML with zero manipulation
	var buf bytes.Buffer
	_ = json.NewEncoder(&buf).Encode(entry.Data.V["content"])
	rendered := string(bard.Render(entry.Data.V["content"]))
	if !strings.Contains(rendered, "Copied straight from Statamic") || !strings.Contains(rendered, "Zero Manipulation") {
		t.Errorf("imported Statamic Bard did not render properly:\n%s", rendered)
	}
}

func TestAssetsStorageUploadAndAPI(t *testing.T) {
	client := newTestApp(t, nil)
	_, mediaToken := seedAdminAndToken(t, client)
	ctx := client.Context()

	container := models.AssetContainer{
		Handle: "media",
		Title:  "Media",
		Disk:   "public",
		Settings: db.NewJSON(models.AssetContainerSettings{
			AllowUploads:     true,
			AllowDownloading: true,
		}),
	}
	if err := model.Create(ctx, &container); err != nil {
		t.Fatalf("create container: %v", err)
	}

	view, err := assets.Upload(ctx, &container, "docs", "hello.txt", strings.NewReader("hello s3 storage"), "text/plain", map[string]any{"alt": "Greeting file"})
	if err != nil {
		t.Fatalf("assets.Upload: %v", err)
	}
	if view.Path != "docs/hello.txt" || view.Size != 16 || view.Alt() != "Greeting file" {
		t.Fatalf("unexpected asset view: %+v", view)
	}

	client.WithToken(mediaToken).Get("/api/cms/assets/media").AssertOK().AssertSee("docs/hello.txt")
	client.WithToken(mediaToken).Get("/api/cms/assets/media/docs/hello.txt").AssertOK().AssertSee("Greeting file")

	if err := assets.Delete(ctx, &container, "docs/hello.txt"); err != nil {
		t.Fatalf("assets.Delete: %v", err)
	}
	client.WithToken(mediaToken).Get("/api/cms/assets/media/docs/hello.txt").AssertStatus(http.StatusNotFound)
}

func TestPublishWithVisualBlueprint(t *testing.T) {
	client := newTestApp(t, nil)
	admin, _ := seedAdminAndToken(t, client)
	ctx := client.Context()
	if err := commands.SeedDemoData(ctx, "default", "public"); err != nil {
		t.Fatal(err)
	}
	cp := client.ActingAs(&admin).WithoutRedirects()
	cp.Get("/cp/blueprints").AssertOK().AssertSee("collections.blog")
	cp.Get("/cp/collections/blog/create").AssertOK().AssertSee("Organize").AssertSee(`source="terms"`)
	cp.Get("/cp/term-search?in=tags").AssertOK().AssertSee("laravel-go")
	cp.Post("/cp/blueprints", url.Values{
		"kind": {"Fieldset"}, "handle": {"details"}, "data_json": {`{"title":"Details","fields":[{"handle":"rating","field":{"type":"integer","validate":["min:1"]}}]}`},
	}).AssertStatus(302)
	cp.Post("/cp/blueprints", url.Values{
		"namespace": {"collections.blog"}, "handle": {"review"}, "data_json": {`{"title":"Review","tabs":{"main":{"display":"Review","sections":[{"display":"Review details","fields":[{"handle":"title","field":{"type":"text","validate":["required"]}},{"import":"details","prefix":"review_"},{"handle":"genre","field":{"type":"select","options":{"news":"News","art":"Art"}}},{"handle":"featured","field":{"type":"toggle"}}]}]},"more":{"display":"Extras","sections":[{"fields":[{"handle":"content","field":{"type":"bard"}}]}]}}}`},
	}).AssertStatus(302)
	cp.Get("/cp/collections/blog").AssertOK().AssertSee("Review").AssertSee("Blog")
	cp.Get("/cp/collections/blog/create?blueprint=review").AssertOK().AssertSee("Review details").AssertSee("Extras").AssertSee("review_rating")
	form := url.Values{"blueprint": {"review"}, "field[title]": {"My review"}, "field[review_rating]": {"0"}, "json_field[genre]": {`"art"`}, "bool_field[featured]": {"true"}, "json_field[content]": {`[{"type":"paragraph","content":[{"type":"text","text":"Hello"}]}]`}}
	cp.Post("/cp/collections/blog/entries", form).AssertStatus(422).AssertSee("at least 1").AssertSee("My review")
	cp.Post("/cp/collections/blog/preview", form).AssertOK().AssertSee("My review").AssertSee("Hello")
	if count, err := model.Query[models.Entry]().WhereEq("slug", "my-review").Count(ctx); err != nil || count != 0 {
		t.Fatalf("preview persisted changes: %v %v", count, err)
	}
	form.Set("field[review_rating]", "4")
	cp.Post("/cp/collections/blog/entries", form).AssertStatus(302)
	e, err := model.Query[models.Entry]().WhereEq("slug", "my-review").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if e.Blueprint != "review" || e.Field("review_rating") != float64(4) || e.Field("featured") != true || e.Field("genre") != "art" {
		t.Fatalf("wrong data: %#v", e)
	}
	form.Set("field[title]", "Proposed title")
	cp.Post("/cp/collections/blog/entries/"+e.ID+"/preview", form).AssertOK().AssertSee("Proposed title")
	cp.Get("/cp/collections/blog/entries/" + e.ID).AssertOK().AssertSee("My review").AssertDontSee("Proposed title")
	cp.Get("/cp/collections/pages/entries/" + e.ID).AssertStatus(404)
}

func TestEditorPermissionsAndResourceUpdates(t *testing.T) {
	client := newTestApp(t, nil)
	editor, _ := seedAdminAndToken(t, client)
	ctx := client.Context()
	if err := commands.SeedDemoData(ctx, "default", "public"); err != nil {
		t.Fatal(err)
	}
	if err := model.Update(ctx, &editor, db.Values{"roles": db.NewJSON([]string{"editor"}), "super": false}); err != nil {
		t.Fatal(err)
	}
	editor.Super = false
	editor.Roles = db.NewJSON([]string{"editor"})
	cp := client.ActingAs(&editor).WithoutRedirects()
	cp.Get("/cp").AssertOK()
	for _, path := range []string{"/cp/blueprints", "/cp/users", "/cp/redirects", "/cp/seo", "/cp/collections"} {
		cp.Post(path, url.Values{}).AssertStatus(403)
	}
	term, err := model.Query[models.Term]().WhereEq("taxonomy", "tags").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	cp.Post("/cp/taxonomies/tags/terms/"+term.ID, url.Values{"title": {"Updated term"}, "slug": {term.Slug}, "description": {"A new description"}}).AssertStatus(302)
	cp.Get("/cp/taxonomies/tags").AssertOK().AssertSee("Updated term").AssertSee("A new description")
	cp.Post("/cp/taxonomies/tags/terms/"+term.ID+"/delete", url.Values{}).AssertStatus(403)
	cp.Post("/cp/collections/blog/entries", url.Values{"field[title]": {"Editor draft"}}).AssertStatus(302)
}

func TestDuplicateHandlesShowAMessage(t *testing.T) {
	client := newTestApp(t, nil)
	admin, _ := seedAdminAndToken(t, client)
	cp := client.ActingAs(&admin).WithoutRedirects()
	blueprint := url.Values{
		"kind": {"Blueprint"}, "namespace": {"collections.news"}, "handle": {"article"},
		"data_json": {`{"title":"Article","fields":[{"handle":"title","field":{"type":"text"}}]}`},
	}
	for path, form := range map[string]url.Values{
		"/cp/collections": {"title": {"News"}},
		"/cp/taxonomies":  {"title": {"Topics"}},
		"/cp/globals":     {"title": {"Footer"}},
		"/cp/blueprints":  blueprint,
	} {
		cp.Post(path, form).AssertStatus(302)
		again := cp.Post(path, form)
		if path != "/cp/blueprints" {
			// The dialog opens again with what was typed.
			again.AssertStatus(422).AssertSee("already exists").AssertSee(form.Get("title"))
			continue
		}
		again.AssertStatus(302)
		cp.Get(path).AssertOK().AssertSee("already exists")
	}
}

func TestBardAlignmentAndSpans(t *testing.T) {
	paragraph := func(align string) map[string]any {
		return map[string]any{"type": "paragraph", "attrs": map[string]any{"textAlign": align}}
	}
	out := string(bard.Render([]any{
		paragraph("center"),
		paragraph(`left" onclick="x`),
		map[string]any{"type": "table", "content": []any{map[string]any{"type": "tableRow", "content": []any{
			map[string]any{"type": "tableCell", "attrs": map[string]any{"colspan": float64(2), "rowspan": float64(1)}},
		}}}},
	}, bard.RenderOptions{}))
	for _, want := range []string{`<p style="text-align:center">`, `<td colspan="2">`} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %s in %s", want, out)
		}
	}
	if strings.Contains(out, "onclick") || strings.Contains(out, "rowspan") {
		t.Errorf("unexpected attributes in %s", out)
	}
}

func TestAssetFocusCSS(t *testing.T) {
	for focus, want := range map[string]string{"25-30-1": "25% 30%", "": "50% 50%", "x-y": "50% 50%", "200-10": "100% 10%"} {
		asset := models.AssetMeta{Data: db.NewJSON(map[string]any{"focus": focus})}
		if got := asset.FocusCSS(); got != want {
			t.Errorf("focus %q: got %q, want %q", focus, got, want)
		}
	}
}

func TestEmptyAssetFieldAllowsSeveralFiles(t *testing.T) {
	client := newTestApp(t, nil)
	admin, _ := seedAdminAndToken(t, client)
	ctx := client.Context()
	if err := commands.SeedDemoData(ctx, "default", "public"); err != nil {
		t.Fatal(err)
	}
	bp := models.Blueprint{Namespace: "collections.blog", Handle: "gallery", Data: db.NewJSON(map[string]any{
		"fields": []any{map[string]any{"handle": "photos", "field": map[string]any{"type": "assets"}}},
	})}
	if err := model.Create(ctx, &bp); err != nil {
		t.Fatal(err)
	}
	for id, value := range map[string]any{"empty": "", "single": "assets::a.jpg"} {
		entry := models.Entry{ID: id, Site: "default", Collection: "blog", Slug: id, Blueprint: "gallery",
			Data: db.NewJSON(map[string]any{"title": id, "photos": value})}
		if err := model.Create(ctx, &entry); err != nil {
			t.Fatal(err)
		}
		body := client.ActingAs(&admin).Get("/cp/collections/blog/entries/" + id).AssertOK().Body
		_, field, _ := strings.Cut(body, "<cms-asset-field")
		field, _, found := strings.Cut(field, ">")
		if !found || strings.Contains(field, " multiple") != (id == "empty") {
			t.Errorf("%s: got <cms-asset-field%s>", id, field)
		}
	}
}

// The reset in panel.css must not win over UI-SDK's styles.
func TestFrontendLayersUISDK(t *testing.T) {
	client := newTestApp(t, func(cfg *gocms.Config) { cfg.UISDK = true; cfg.UISDKStyleURL = "https://ui-sdk.dev/web.css?a=1&b=2" })
	if err := commands.SeedDemoData(client.Context(), "default", "public"); err != nil {
		t.Fatal(err)
	}
	body := client.Get("/").AssertOK().AssertSee(`@import url("https://ui-sdk.dev/web.css?a=1`).AssertSee("layer(components)").Body
	if strings.Index(body, "@layer") > strings.Index(body, "panel.css") {
		t.Error("the order of the layers comes after panel.css")
	}
}
