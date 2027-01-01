package gocms_test

import (
	"encoding/json"
	"html"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"github.com/ekrist1/gocms"
	"github.com/ekrist1/gocms/importer"
	"github.com/ekrist1/gocms/models"
)

const navView = `{{define "items"}}{{range .}}[{{.Title}} {{.URL}}{{if .NewTab}} new{{end}}{{if .Current}} current{{else if .Active}} active{{end}}{{with .Entry}} {{.Fields.color}}{{end}}{{template "items" .Children}}]{{end}}{{end}}{{template "items" cmsNav "main"}}|{{range cmsNav "none"}}x{{else}}empty{{end}}`

func navApp(t *testing.T) *laraveltest.Client {
	t.Helper()
	client := laraveltest.New(t, laravel.Options{
		Drivers:  []db.Driver{sqlite.Driver},
		Views:    fstest.MapFS{"pages/show.html": &fstest.MapFile{Data: []byte(navView)}},
		Packages: []laravel.Package{gocms.New(func(cfg *gocms.Config) { cfg.AssetDisk = "public" })},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:"}), laraveltest.RefreshDatabase, laraveltest.FakeDisk("public"))
	create(t, client, models.Collection{Handle: "pages", Title: "Pages", Settings: db.NewJSON(models.CollectionSettings{Dated: true, FutureDateBehavior: "private"})})
	for _, p := range []struct {
		id, uri   string
		published bool
		days      int
	}{{"home", "/", true, -1}, {"shop", "/shop", true, -1}, {"shoes", "/shop/shoes", true, -1}, {"draft", "/draft", false, -1}, {"later", "/later", true, 2}} {
		date := time.Now().UTC().AddDate(0, 0, p.days)
		create(t, client, models.Entry{ID: p.id, Site: "default", Collection: "pages", Blueprint: "pages", Slug: p.id, URI: &p.uri, Published: p.published, Date: &date,
			Status: map[bool]string{true: "published", false: "draft"}[p.published], Data: db.NewJSON(map[string]any{"title": strings.ToUpper(p.id), "color": "red"})})
	}
	return client
}

func menuTree() []models.TreeNode {
	return []models.TreeNode{
		{ID: "a", Entry: "home", Title: "Start"},
		{ID: "b", Entry: "shop", Children: []models.TreeNode{{ID: "c", Entry: "shoes"}, {ID: "d", Entry: "draft", Children: []models.TreeNode{{ID: "x", Title: "Below", URL: "/x"}}}}},
		{ID: "e", Entry: "later"},
		{ID: "f", Entry: "deleted"},
		{ID: "g", Title: "More", Children: []models.TreeNode{{ID: "h", Title: "Top", URL: "/shop#top", Data: map[string]any{"new_tab": true}}}},
		{ID: "i", Title: "Bad", URL: "javascript:alert(1)"},
	}
}

func TestNavigationInTemplates(t *testing.T) {
	client := navApp(t)
	create(t, client, models.Tree{Handle: "main", Type: models.Navigation, Site: "default", Tree: db.NewJSON(menuTree()), Settings: db.NewJSON(map[string]any{})})
	// A collection's tree with the same handle is something else.
	create(t, client, models.Tree{Handle: "none", Type: "collection", Site: "default", Tree: db.NewJSON(menuTree()), Settings: db.NewJSON(map[string]any{})})
	for path, want := range map[string]string{
		"/":           "[Start / current red][SHOP /shop red[SHOES /shop/shoes red]][More [Top /shop#top new]][Bad ]|empty",
		"/shop":       "[Start / red][SHOP /shop current red[SHOES /shop/shoes red]][More [Top /shop#top new]][Bad ]|empty",
		"/shop/shoes": "[Start / red][SHOP /shop active red[SHOES /shop/shoes current red]][More [Top /shop#top new]][Bad ]|empty",
	} {
		if got := client.Get(path).AssertOK().Body; text(got) != want {
			t.Errorf("%s:\n got %s\nwant %s", path, text(got), want)
		}
	}
}

func TestNavigationInControlPanel(t *testing.T) {
	client := navApp(t)
	admin, _ := seedAdminAndToken(t, client)
	cp := client.ActingAs(&admin).WithoutRedirects()
	cp.Post("/cp/navigation", map[string][]string{"title": {"Main menu"}, "handle": {"main"}}).AssertStatus(302)
	cp.Post("/cp/navigation", map[string][]string{"title": {"Again"}, "handle": {"main"}}).AssertStatus(422).AssertSee("already exists").AssertSee("Again")
	cp.Get("/cp/navigation").AssertOK().AssertSee("Main menu")
	save := func(items []models.TreeNode) *webtest.Response {
		return cp.PostJSON("/cp/navigation/main", map[string]any{"items": items})
	}
	stored := func() []models.TreeNode {
		menu, err := models.FindNavigation(client.Context(), "main", "default")
		if err != nil {
			t.Fatal(err)
		}
		return menu.Tree.V
	}

	good := []models.TreeNode{{Entry: "draft", URL: "/old"}, {ID: "x", Title: " Shop ", URL: "/shop", Data: map[string]any{"icon": "bag"}, Children: []models.TreeNode{{ID: "x", Title: "Mail", URL: "mailto:a@example.com"}}}}
	save(good).AssertOK()
	got := stored()
	if got[0].ID == "" || got[0].URL != "" || got[1].ID != "x" || got[1].Title != "Shop" || got[1].Data["icon"] != "bag" || got[1].Children[0].ID == "x" {
		t.Errorf("stored %+v", got)
	}
	for _, link := range []string{"javascript:alert(1)", "about", "https://", "data:text/html,x", " JavaScript:x"} {
		save([]models.TreeNode{{Title: "Bad", URL: link}}).AssertStatus(422)
	}
	save([]models.TreeNode{{URL: "/x"}}).AssertStatus(422).AssertSee("needs a title")
	cp.PostJSON("/cp/navigation/main/settings", map[string]any{"title": "Main", "max_depth": 1}).AssertStatus(422).AssertSee("1 levels")
	cp.PostJSON("/cp/navigation/main/settings", map[string]any{"title": "Top", "max_depth": 2}).AssertOK()
	save([]models.TreeNode{{Title: "1", Children: []models.TreeNode{{Title: "2", Children: []models.TreeNode{{Title: "3"}}}}}}).AssertStatus(422)
	if len(stored()) != 2 {
		t.Error("a refused menu was stored")
	}
	page := html.UnescapeString(cp.Get("/cp/navigation/main").AssertOK().Body)
	for _, want := range []string{`heading="Top"`, `max-depth="2"`, `"title":"DRAFT"`, `"status":"draft"`, " editable", " configurable"} {
		if !strings.Contains(page, want) {
			t.Errorf("the editor doesn't have %s", want)
		}
	}
	cp.Get("/cp/navigation/nope").AssertStatus(404)

	var found []struct{ ID string }
	for q, want := range map[string]int{"sho": 2, "/LATER": 1, "": 5, "zzz": 0} {
		if err := json.Unmarshal([]byte(cp.Get("/cp/entry-search?q="+q).AssertOK().Body), &found); err != nil || len(found) != want {
			t.Errorf("searching %q found %v, %v", q, found, err)
		}
	}

	for q, want := range map[string]int{"in=nope": 0, "site=other": 0, "in=nope&in=pages&in=blog&in=posts": 5} {
		if err := json.Unmarshal([]byte(cp.Get("/cp/entry-search?"+q).AssertOK().Body), &found); err != nil || len(found) != want {
			t.Errorf("%q found %v, %v", q, found, err)
		}
	}

	// Someone who can only look.
	create(t, client, models.Role{Handle: "reader", Title: "Reader", Permissions: db.NewJSON([]string{"access cp"})})
	create(t, client, models.User{Name: "R", Email: "r@example.com", Password: "x", Roles: db.NewJSON([]string{"reader"}), Groups: db.NewJSON([]string{}), Preferences: db.NewJSON(map[string]any{}), Data: db.NewJSON(map[string]any{})})
	reader, err := model.Query[models.User]().WhereEq("email", "r@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	r := client.ActingAs(&reader).WithoutRedirects()
	if page := r.Get("/cp/navigation/main").AssertOK().Body; strings.Contains(page, " editable") || strings.Contains(page, " configurable") {
		t.Error("a reader gets the controls")
	}
	r.PostJSON("/cp/navigation/main", map[string]any{"items": good}).AssertStatus(403)
	r.PostJSON("/cp/navigation/main/settings", map[string]any{"title": "x"}).AssertStatus(403)
	r.PostJSON("/cp/navigation/main/delete", map[string]any{}).AssertStatus(403)
	r.Post("/cp/navigation", map[string][]string{"title": {"x"}}).AssertStatus(403)

	client.ActingAs(&admin).PostJSON("/cp/navigation/main/delete", map[string]any{}).AssertOK()
	cp.Get("/cp/navigation/main").AssertStatus(404)
}

func TestNavigationAPI(t *testing.T) {
	client := navApp(t)
	_, token := seedAdminAndToken(t, client)
	api := client.WithHeader("Authorization", "Bearer "+token)
	tree := menuTree()[:5]
	client.PostJSON("/api/cms/navigation", map[string]any{"title": "Main"}).AssertStatus(401)
	api.PostJSON("/api/cms/navigation", map[string]any{"handle": "main", "title": "Main menu", "tree": tree}).AssertStatus(201)
	api.PostJSON("/api/cms/navigation", map[string]any{"handle": "main", "title": "Main menu"}).AssertStatus(422)
	api.PostJSON("/api/cms/navigation", map[string]any{"handle": "a/b", "title": "x"}).AssertStatus(422)
	api.PutJSON("/api/cms/navigation/main", map[string]any{"tree": menuTree()}).AssertStatus(422).AssertSee("needs an address")
	api.PutJSON("/api/cms/navigation/main", map[string]any{"max_depth": 2}).AssertStatus(422)
	api.PutJSON("/api/cms/navigation/main", map[string]any{"title": "Top"}).AssertOK().AssertSee(`"title":"Top"`).AssertSee(`"entry":"draft"`)

	for _, path := range []string{"/api/cms/navigation", "/api/cms/navigation/main"} {
		client.Get(path).AssertOK().AssertSee(`"title":"SHOES"`).AssertSee(`"url":"/shop/shoes"`).
			AssertDontSee("draft").AssertDontSee("later").AssertDontSee("Below").AssertDontSee(`"tree"`)
		api.Get(path).AssertOK().AssertSee(`"tree"`).AssertSee(`"entry":"later"`)
	}
	api.Delete("/api/cms/navigation/main").AssertStatus(204)
	client.Get("/api/cms/navigation/main").AssertStatus(404)
}

func TestImportNavigation(t *testing.T) {
	client := newTestApp(t, nil)
	dir := t.TempDir()
	for path, body := range map[string]string{
		"navigation/main.yaml":                 "title: Main menu\nmax_depth: 3\n",
		"navigation/footer.yaml":               "title: Footer\n",
		"trees/navigation/main.yaml":           "tree:\n  -\n    id: a\n    entry: home\n    children:\n      -\n        id: b\n        title: Docs\n        url: https://example.com\n",
		"trees/navigation/default/footer.yaml": "tree:\n  -\n    title: Terms\n    url: /terms\n",
		"trees/collections/main.yaml":          "tree:\n  -\n    entry: other\n",
	} {
		full := filepath.Join(dir, "content", path)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Twice, since importing again must update and not fail.
	for range 2 {
		if _, err := importer.ImportStatamicDir(client.Context(), dir, "default"); err != nil {
			t.Fatal(err)
		}
	}
	main, err := models.FindNavigation(client.Context(), "main", "default")
	if err != nil || main.Title() != "Main menu" || main.MaxDepth() != 3 || main.Tree.V[0].Entry != "home" || main.Tree.V[0].Children[0].URL != "https://example.com" {
		t.Errorf("main: %+v, %v", main, err)
	}
	footer, err := models.FindNavigation(client.Context(), "footer", "default")
	if err != nil || footer.Title() != "Footer" || len(footer.Tree.V) != 1 || footer.Tree.V[0].Title != "Terms" {
		t.Errorf("footer: %+v, %v", footer, err)
	}
}
