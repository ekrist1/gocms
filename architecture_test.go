package gocms_test

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/ekrist1/gocms"
	"github.com/ekrist1/gocms/assets"
	"github.com/ekrist1/gocms/content"
	"github.com/ekrist1/gocms/field"
	"github.com/ekrist1/gocms/importer"
	"github.com/ekrist1/gocms/models"
	"github.com/ekrist1/gocms/panel"
	"github.com/ekrist1/gocms/seo"
)

func TestDeliveryBoundary(t *testing.T) {
	closed := extendedApp(t, gocms.New())
	const path = "/api/cms/collections/posts/entries"
	closed.Get(path).AssertStatus(401)
	client := newTestApp(t, nil)
	for _, resource := range []string{"collections", "globals", "assets/containers", "seo", "redirects", "blueprints", "fieldsets", "sets"} {
		client.Get("/api/cms/" + resource).AssertStatus(401)
	}
	create(t, client, models.Collection{Handle: "posts", Title: "Posts", Settings: db.NewJSON(models.CollectionSettings{})})
	create(t, client, simpleBlueprint("collections.posts", "posts",
		blueprintField("title", "text", map[string]any{"api_visible": false}),
		blueprintField("summary", "group", map[string]any{"api_visible": true, "fields": []any{
			blueprintField("label", "text", map[string]any{"api_visible": true}),
			blueprintField("note", "text", nil),
		}})))
	e := models.Entry{Slug: "story", Collection: "posts", Published: true, Data: db.NewJSON(map[string]any{"title": "secret title", "summary": map[string]any{"label": "Public label", "note": "secret note"}, "private": "secret"})}
	if _, err := content.Save(client.Context(), &e, content.Change{Create: true}); err != nil {
		t.Fatal(err)
	}
	for _, uri := range []string{path, path + "/story", path + "/story?fields=summary,title,private"} {
		client.Get(uri).AssertOK().AssertSee("Public label").AssertDontSee("secret").AssertDontSee("version")
	}
	client.Get(path + "?filter[private]=secret").AssertStatus(422)
}

type extensionExample struct{ executed *int }

func (p extensionExample) Register(app *laravel.Registrar) error {
	app.Views("example", fstest.MapFS{"summary.html": {Data: []byte("<p>Host widget</p>")}})
	cp := panel.For(app)
	cp.Component(panel.Component{Handle: "summary", Label: "Summary", Placement: panel.EntrySidebar, View: "example::summary", Permission: "edit entries"})
	for _, bulk := range []bool{true, false} {
		cp.Action(panel.Action{Handle: fmt.Sprintf("review-%t", bulk), Label: "Review", Permission: "edit entries", Bulk: bulk, Run: func(ctx context.Context, entries []models.Entry) error {
			*p.executed += len(entries)
			return nil
		}})
	}
	return nil
}

func TestExtensionLifecycle(t *testing.T) {
	var executed int
	client := extendedApp(t, extensionExample{&executed}, gocms.New(func(c *gocms.Config) { c.APIPublicRead = true }), fieldTypes{{
		Handle:     "badge",
		Serialize:  func(context.Context, field.Field, any) (any, error) { return "visible badge", nil },
		Index:      func(field.Field, any) string { return "search-key" },
		Preview:    func(field.Field, any) string { return "Badge preview" },
		References: func(field.Field, any) []string { return []string{"media::icon.svg"} },
		Migrate:    func(context.Context, field.Field, any) (any, error) { return "converted", nil },
	}})
	admin, _ := seedAdminAndToken(t, client)
	viewer := userWith(t, client, "viewer", "access cp")
	ctx := client.Context()
	create(t, client, models.Collection{Handle: "posts", Title: "Posts", Settings: db.NewJSON(models.CollectionSettings{})})
	create(t, client, simpleBlueprint("collections.posts", "posts", blueprintField("label", "badge", map[string]any{"api_visible": true})))
	e := models.Entry{Collection: "posts", Slug: "story", Published: true, Data: db.NewJSON(map[string]any{"label": "original", "title": "Post"})}
	if _, err := content.Save(ctx, &e, content.Change{Create: true}); err != nil {
		t.Fatal(err)
	}
	client.Get("/api/cms/collections/posts/entries/story").AssertOK().AssertSee("visible badge").AssertDontSee("original")
	refs, err := assets.Usages(ctx, "media", "icon.svg")
	if err != nil || len(refs) != 1 || refs[0].ID != e.ID {
		t.Fatalf("references %+v %v", refs, err)
	}
	cp := client.ActingAs(&admin).WithoutRedirects()
	const base = "/cp/collections/posts"
	edit := base + "/entries/" + e.ID
	cp.Get(base + "?q=search-key").AssertOK().AssertSee("Badge preview")
	cp.Get(edit).AssertOK().AssertSee("Host widget")
	cp.Post(edit+"/actions", url.Values{"action": {"review-false"}}).AssertStatus(302)
	form := url.Values{"action": {"review-true"}, "ids[]": {e.ID}}
	cp.Post(base+"/actions", form).AssertStatus(302)
	cp.Post(base+"/actions", url.Values{"action": {"review-true"}, "ids[]": {e.ID, e.ID}}).AssertStatus(422)
	client.ActingAs(&viewer).Post(base+"/actions", form).AssertStatus(403)
	if executed != 2 {
		t.Fatalf("executed %d", executed)
	}
	if err := content.Reindex(ctx, true); err != nil {
		t.Fatal(err)
	}
	stored, err := model.Find[models.Entry](ctx, e.ID)
	if err != nil || stored.StringField("label") != "converted" {
		t.Fatalf("migration %v %v", stored, err)
	}
	if _, err := content.Save(ctx, &e, content.Change{}); !errors.Is(err, models.ErrConflict) {
		t.Fatalf("stale save: %v", err)
	}
}

func TestImportRollback(t *testing.T) {
	client := newTestApp(t, nil)
	root := t.TempDir()
	dir := filepath.Join(root, "resources", "users")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "roles.yaml"), []byte("test:\n  title: Test\n"), 0644); err != nil {
		t.Fatal(err)
	}
	ctx := client.Context()
	if sum, err := importer.Import(ctx, root, "default", true); err != nil || sum.Roles != 1 {
		t.Fatalf("dry run %+v %v", sum, err)
	}
	if n, err := model.Query[models.Role]().Count(ctx); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "groups.yaml"), []byte("broken: ["), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := importer.Import(ctx, root, "default", false); err == nil {
		t.Fatal("accepted malformed group")
	}
	if n, err := model.Query[models.Role]().Count(ctx); err != nil || n != 0 {
		t.Fatal(n, err)
	}
}

func TestSitemapParts(t *testing.T) {
	client := newTestApp(t, nil)
	hook := func(_ context.Context, _ string, _ []seo.SitemapURL) ([]seo.SitemapURL, error) {
		rows := make([]seo.SitemapURL, 10001)
		for i := range rows {
			rows[i].Loc = fmt.Sprintf("https://example.test/posts/%d", i)
		}
		return rows, nil
	}
	root, err := seo.SitemapPart(client.Context(), "https://example.test", "default", hook, 0)
	if err != nil || !strings.Contains(string(root), "<sitemapindex") || !strings.Contains(string(root), "page=2") {
		t.Fatalf("index %v", err)
	}
	last, err := seo.SitemapPart(client.Context(), "https://example.test", "default", hook, 2)
	if err != nil || strings.Count(string(last), "<loc>") != 1 || !strings.Contains(string(last), "/posts/10000") {
		t.Fatalf("part %s %v", last, err)
	}
}

func TestDeveloperCommands(t *testing.T) {
	client := newTestApp(t, nil)
	client.Command("cms:doctor").AssertSuccessful()
	client.Command("cms:reindex").AssertSuccessful()
	t.Chdir(t.TempDir())
	client.Command("cms:make-addon --name=notices").AssertSuccessful()
	client.Command("cms:make-addon --name=notices").AssertFailed()
	client.Command("cms:make-addon --name=../outside").AssertFailed()
	for _, file := range []string{"addon.go", "widget.html"} {
		if _, err := os.Stat(filepath.Join("notices", file)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDeliveryUsesSiteAndRefusesCycles(t *testing.T) {
	client := newTestApp(t, func(c *gocms.Config) {
		c.Sites = []gocms.Site{{Handle: "default", URL: "https://primary.test"}, {Handle: "fr", URL: "https://fr.test"}}
	})
	create(t, client, models.Collection{Handle: "posts", Title: "Posts", Settings: db.NewJSON(models.CollectionSettings{})})
	for _, site := range []string{"default", "fr"} {
		create(t, client, models.Entry{ID: "post-" + site, Site: site, Collection: "posts", Slug: "story", Published: true, Data: db.NewJSON(map[string]any{"title": "Story " + site})})
	}
	client.Get("https://fr.test/api/cms/collections/posts/entries/story").AssertOK().AssertSee("Story fr").AssertDontSee("Story default")
	ctx := client.Context()
	e, err := model.Find[models.Entry](ctx, "post-fr")
	if err != nil {
		t.Fatal(err)
	}
	e.OriginID = &e.ID
	if _, err := content.Save(ctx, &e, content.Change{}); !errors.Is(err, models.ErrOrigin) {
		t.Fatalf("cycle accepted: %v", err)
	}
}

func TestCachedRedirectCountsAndInvalidation(t *testing.T) {
	client := newTestApp(t, nil).WithoutRedirects()
	ctx := client.Context()
	rule := models.Redirect{Source: "/previous", Destination: "/current", Enabled: true, MatchType: "exact", Type: 301}
	if err := model.Create(ctx, &rule); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		client.Get("/previous").AssertStatus(301).AssertHeader("Location", "/current")
	}
	stored, err := model.Find[models.Redirect](ctx, rule.ID)
	if err != nil || stored.Hits != 3 || stored.LastHitAt == nil {
		t.Fatalf("%+v %v", stored, err)
	}
	if err := model.Update(ctx, &rule, db.Values{"destination": "/updated"}); err != nil {
		t.Fatal(err)
	}
	client.Get("/previous").AssertHeader("Location", "/updated")
}

func TestPanelListingPagesAndReportHistory(t *testing.T) {
	client := newTestApp(t, nil)
	admin, _ := seedAdminAndToken(t, client)
	ctx := client.Context()
	create(t, client, models.Collection{Handle: "posts", Title: "Posts", Settings: db.NewJSON(models.CollectionSettings{})})
	create(t, client, models.Taxonomy{Handle: "topics", Title: "Topics", Settings: db.NewJSON(models.TaxonomySettings{})})
	for i := 0; i < 51; i++ {
		slug := fmt.Sprintf("story-%02d", i)
		uri := "/" + slug
		create(t, client, models.Entry{ID: slug, Site: "default", Collection: "posts", Slug: slug, URI: &uri, Published: true, Data: db.NewJSON(map[string]any{"title": "Post " + slug})})
		create(t, client, models.Term{ID: slug, Site: "default", Taxonomy: "topics", Slug: slug, Data: db.NewJSON(map[string]any{"title": "Topic " + slug})})
	}
	cp := client.ActingAs(&admin)
	cp.Get("/cp/collections").AssertOK().AssertSee("51")
	cp.Get("/cp/taxonomies").AssertOK().AssertSee("51")
	cp.Get("/cp/collections/posts?q=story").AssertOK().AssertSee("Page 1 of 2").AssertSee("page=2")
	cp.Get("/cp/collections/posts?q=story-46").AssertOK().AssertSee("Post story-46").AssertDontSee("Post story-47")
	cp.Get("/cp/taxonomies/topics?page=2").AssertOK().AssertSee("Topic story-50").AssertDontSee("Topic story-49")
	job := seo.Audit{Site: "default", Brand: "Test"}
	if err := job.Handle(ctx); err != nil {
		t.Fatal(err)
	}
	cp.Get("/cp/seo/reports").AssertOK().AssertSee("51 pages").AssertSee("Post story-00").AssertDontSee("Post story-50")
	cp.Get("/cp/seo/reports?page=2").AssertOK().AssertSee("Post story-50").AssertDontSee("Post story-00")
}

func TestCreateGlobalRollsBackOnLocaleConflict(t *testing.T) {
	client := newTestApp(t, nil)
	ctx := client.Context()
	create(t, client, models.GlobalVariables{Handle: "theme", Site: "default", Data: db.NewJSON(map[string]any{"mode": "dark"})})
	set := models.GlobalSet{Handle: "theme", Title: "Theme", Settings: db.NewJSON(map[string]any{})}
	if err := content.CreateGlobal(ctx, set, "default", map[string]any{}); err == nil {
		t.Fatal("duplicate locale accepted")
	}
	if count, err := model.Query[models.GlobalSet]().WhereEq("handle", "theme").Count(ctx); err != nil || count != 0 {
		t.Fatalf("partial global set: %d %v", count, err)
	}
}

func TestManagementRejectsBrokenBlueprints(t *testing.T) {
	client := newTestApp(t, nil)
	_, token := seedAdminAndToken(t, client)
	api := client.WithHeader("Authorization", "Bearer "+token)
	field := blueprintField("heading", "text", nil)
	for _, fields := range [][]any{
		{field, field},
		{map[string]any{"import": "missing"}},
		{map[string]any{"field": "common.unknown", "handle": "bad"}},
	} {
		api.PostJSON("/api/cms/blueprints", map[string]any{"namespace": "collections.posts", "handle": "posts", "data": map[string]any{"fields": fields}}).AssertStatus(422)
	}
	if n, err := model.Query[models.Blueprint]().Count(client.Context()); err != nil || n != 0 {
		t.Fatalf("invalid blueprint saved %d %v", n, err)
	}
}

func TestContentSaveRecomputesGeneratedRoute(t *testing.T) {
	client := newTestApp(t, nil)
	ctx := client.Context()
	create(t, client, models.Collection{Handle: "posts", Title: "Posts", Settings: db.NewJSON(models.CollectionSettings{Routes: map[string]string{"default": "/news/{slug}"}})})
	e := models.Entry{Collection: "posts", Slug: "first", Data: db.NewJSON(map[string]any{"title": "First"})}
	if _, err := content.Save(ctx, &e, content.Change{Create: true}); err != nil {
		t.Fatal(err)
	}
	e.Slug = "second"
	if _, err := content.Save(ctx, &e, content.Change{}); err != nil {
		t.Fatal(err)
	}
	if e.URI == nil || *e.URI != "/news/second" {
		t.Fatalf("unexpected URI %v", e.URI)
	}
	custom := "/manual"
	e.URI = &custom
	if _, err := content.Save(ctx, &e, content.Change{}); err != nil {
		t.Fatal(err)
	}
	e.Slug = "third"
	if _, err := content.Save(ctx, &e, content.Change{}); err != nil {
		t.Fatal(err)
	}
	if e.URI == nil || *e.URI != "/manual" {
		t.Fatalf("manual route changed: %v", e.URI)
	}
}
