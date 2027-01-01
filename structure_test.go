package gocms_test

import (
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/ekrist1/gocms/importer"
	"github.com/ekrist1/gocms/models"
)

func TestCollectionOrdering(t *testing.T) {
	client := templateApp(t, map[string]string{
		"tree":  `{{range cmsTree "guide"}}[{{.Title}}{{range .Children}}/{{.Title}}{{end}}]{{end}}`,
		"order": `{{range cmsEntries "guide"}}{{.Slug}} {{end}}|{{range cmsCollection "guide"}}{{.Slug}} {{end}}|{{range cmsEntries "guide" "sort" "slug"}}{{.Slug}} {{end}}`,
	})
	ctx := client.Context()
	admin, token := seedAdminAndToken(t, client)
	cp := client.ActingAs(&admin).WithoutRedirects()
	create(t, client, models.Collection{Handle: "guide", Title: "Guide"})
	for _, id := range []string{"intro", "api", "about", "foreign"} {
		site := "default"
		if id == "foreign" {
			site = "fr"
		}
		create(t, client, models.Entry{ID: id, Collection: "guide", Site: site, Slug: id, Published: true, Status: "published", Data: db.NewJSON(map[string]any{"title": id})})
	}
	const path = "/cp/collections/guide"
	settings := url.Values{"configure": {"true"}, "title": {"Guide"}, "route": {"/{parent_uri}/{slug}"}, "orderable": {"true"}, "max_depth": {"2"}, "expect_root": {"true"}}
	cp.Get(path).AssertOK().AssertDontSee(">Reorder</a>")
	cp.Post(path+"/settings", settings).AssertStatus(302)
	cp.Get(path + "?settings=1").AssertOK().AssertSee("Orderable").AssertSee("Maximum depth")
	cp.Get(path + "?reorder=1").AssertOK().AssertSee("cms-navigation-editor").AssertSee(`max-depth="2"`).AssertDontSee("foreign")
	root := models.TreeNode{Entry: "intro"}
	child := models.TreeNode{Entry: "api"}
	parent := models.TreeNode{Entry: "about", Children: []models.TreeNode{child}}
	tree := []models.TreeNode{root, parent}
	cp.PostJSON(path+"/order", map[string]any{"items": tree}).AssertOK()
	check := func(id, path string, order int64) {
		t.Helper()
		e, err := model.Find[models.Entry](ctx, id)
		if err != nil || e.URI == nil || *e.URI != path || e.Order == nil || *e.Order != order {
			t.Fatalf("%s: got URI %v order %v err %v; want %s %d", id, e.URI, e.Order, err, path, order)
		}
	}
	check("intro", "/", 1)
	check("about", "/about", 2)
	check("api", "/about/api", 3)
	check("foreign", "/", 1)
	cp.Get(path).AssertOK().AssertSee("/about/api").AssertSee("CornerDownRight")
	client.Get("/t/tree").AssertOK().AssertSee("[intro][about/api]")
	client.Get("/t/order").AssertOK().AssertSee("intro about api |intro about api |about api intro")
	api := client.WithHeader("Authorization", "Bearer "+token)
	api.Get("/api/cms/collections/guide/tree").AssertOK().AssertSee(`"children":[{"entry":"api"}]`)
	api.Get("/api/cms/collections/guide/entries?site=default&limit=1").AssertOK().AssertSee(`"slug":"intro"`).AssertDontSee(`"slug":"api"`)
	for _, bad := range [][]models.TreeNode{
		{root, child}, {root, parent, child}, {root, parent, {Entry: "foreign"}}, {{Entry: "intro", Children: []models.TreeNode{parent}}},
	} {
		cp.PostJSON(path+"/order", map[string]any{"items": bad}).AssertStatus(422)
	}
	check("api", "/about/api", 3)
	settings.Set("max_depth", "1")
	cp.Post(path+"/settings", settings).AssertStatus(302)
	cp.Get(path).AssertSee("move all entries to the top level")
	check("api", "/about/api", 3)
	col, err := model.Query[models.Collection]().WhereEq("handle", "guide").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	e, err := model.Find[models.Entry](ctx, "about")
	if err != nil {
		t.Fatal(err)
	}
	e.Slug = "team"
	if _, err := models.SaveEntry(ctx, &col, &e, false, false, ""); err != nil {
		t.Fatal(err)
	}
	check("api", "/team/api", 3)
	next := models.Entry{ID: "new", Slug: "new", Site: "default", Collection: "guide", Data: db.NewJSON(map[string]any{})}
	if _, err := models.SaveEntry(ctx, &col, &next, true, false, ""); err != nil {
		t.Fatal(err)
	}
	check("new", "/new", 4)
	if err := models.DeleteEntry(ctx, &e); err != nil {
		t.Fatal(err)
	}
	check("api", "/api", 2)
	check("new", "/new", 3)
	api.PutJSON("/api/cms/collections/guide/tree", map[string]any{"tree": []models.TreeNode{root, {Entry: "new", Title: "Injected"}, child}}).AssertOK().AssertDontSee("Injected")
	check("new", "/new", 2)
	api.PutJSON("/api/cms/collections/guide/tree", map[string]any{"tree": []models.TreeNode{root}}).AssertStatus(422)
	cp.Post(path+"/settings", settings).AssertStatus(302)
	cp.Get(path + "?reorder=1").AssertSee(`max-depth="1"`)
	cp.PostJSON(path+"/order", map[string]any{"items": []models.TreeNode{root, {Entry: "new", Children: []models.TreeNode{child}}}}).AssertStatus(422)
	settings.Del("orderable")
	cp.Post(path+"/settings", settings).AssertStatus(302)
	cp.Get(path).AssertDontSee("Reorder</a>")
	cp.PostJSON(path+"/order", map[string]any{"items": tree}).AssertStatus(422)
	settings.Set("orderable", "true")
	settings.Set("max_depth", "")
	cp.Post(path+"/settings", settings).AssertStatus(302)
	cp.Get(path + "?reorder=1").AssertSee(`max-depth="0"`)
	check("new", "/new", 2)
	visitor := userWith(t, client, "writer", "access cp", "edit entries")
	as := client.ActingAs(&visitor).WithoutRedirects()
	as.PostJSON(path+"/order", map[string]any{"items": tree}).AssertStatus(403)
	as.Get(path + "?reorder=1").AssertOK().AssertDontSee("cms-navigation-editor")
}

func TestOrderConflictRollsBack(t *testing.T) {
	client := newTestApp(t, nil)
	ctx := client.Context()
	col := models.Collection{Handle: "docs", Title: "Docs", Settings: db.NewJSON(models.CollectionSettings{Structure: &models.CollectionStructure{}, Routes: map[string]string{"default": "/{parent_uri}/{slug}"}})}
	if err := model.Create(ctx, &col); err != nil {
		t.Fatal(err)
	}
	for _, slug := range []string{"one", "two"} {
		e := models.Entry{ID: slug, Slug: slug, Site: "default", Collection: "docs", Data: db.NewJSON(map[string]any{})}
		if _, err := models.SaveEntry(ctx, &col, &e, true, false, ""); err != nil {
			t.Fatal(err)
		}
	}
	uri := "/two/one"
	create(t, client, models.Entry{ID: "other", Slug: "other", Site: "default", Collection: "pages", URI: &uri})
	_, err := models.SaveOrder(ctx, "docs", "default", []models.TreeNode{{Entry: "two", Children: []models.TreeNode{{Entry: "one"}}}})
	if !errors.Is(err, models.ErrRouteConflict) {
		t.Fatal(err)
	}
	order, err := models.ReadOrder(ctx, &col, "default")
	if err != nil || len(order.Items) != 2 || order.Items[0].Entry != "one" || *order.Entries[0].Order != 1 || *order.Entries[0].URI != "/one" {
		t.Fatalf("tree or entry changed on failure: %v %v", order, err)
	}
}

func TestImportedCollectionOrder(t *testing.T) {
	client := newTestApp(t, nil)
	dir := t.TempDir()
	for path, data := range map[string]string{
		"collections/pages.yaml":               "title: Pages\nroute: '/{parent_uri}/{slug}'\nstructure:\n  max_depth: 2\n",
		"collections/pages/about.md":           "---\nid: about\ntitle: About\n---\n",
		"collections/pages/team.md":            "---\nid: team\ntitle: Team\n---\n",
		"trees/collections/default/pages.yaml": "tree:\n  - entry: about\n    title: Imported\n    children:\n      - entry: team\n",
	} {
		full := filepath.Join(dir, "content", path)
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if _, err := importer.ImportStatamicDir(client.Context(), dir, "default"); err != nil {
			t.Fatal(err)
		}
		e, err := model.Find[models.Entry](client.Context(), "team")
		if err != nil || e.Order == nil || *e.Order != 2 || e.URI == nil || *e.URI != "/about/team" {
			t.Fatalf("unexpected child %#v: %v", e, err)
		}
	}

	saved, err := models.SaveOrder(client.Context(), "pages", "default", []models.TreeNode{{Entry: "team"}, {Entry: "about", Title: "Replacement"}})
	if err != nil || saved[1].Title != "Imported" {
		t.Fatalf("reorder lost node metadata: %v %v", saved, err)
	}
}
