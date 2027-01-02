package gocms_test

import (
	"bytes"
	"context"
	"errors"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms"
	"github.com/ekrist1/gocms/assets"
	"github.com/ekrist1/gocms/models"
)

// club is an application whose groups, and the visitor's, a test can change.
type club struct {
	*laraveltest.Client
	groups, visitor []string
	err, listErr    error
	staff           atomic.Bool
	asked           atomic.Int32
}

func newClub(t *testing.T) *club {
	t.Helper()
	c := &club{groups: []string{"gold", "Gold", "gold_x", "board"}}
	views := fstest.MapFS{
		"list.html":       {Data: []byte(`{{range cmsEntries "pages" "sort" "slug"}}[{{.Slug}}]{{end}}|{{if cmsAllowed "staff,group:gold"}}IN{{end}}`)},
		"filter.html":     {Data: []byte(`has {{range cmsEntries "pages" "protected" true "access" "group:gold" "sort" "slug"}}[{{.Slug}}]{{end}} not {{range cmsEntries "pages" "protected" true "access:not" "group:gold" "sort" "slug"}}[{{.Slug}}]{{end}}`)},
		"pages/show.html": {Data: []byte(`{{index .Data "body"}}`)},
		"cms/denied.html": {Data: []byte(`FOR{{range .Rules}} {{.Title}}{{end}}`)},
	}
	c.Client = laraveltest.New(t, laravel.Options{
		Drivers: testDrivers, Views: views,
		Packages: []laravel.Package{gocms.New(func(cfg *gocms.Config) {
			cfg.APIPublicRead = true
			cfg.Access = gocms.AccessRules{{Handle: "staff", Title: "Staff", Allow: func(context.Context) (bool, error) { return c.staff.Load(), nil }}}
			cfg.AccessGroups = gocms.AccessGroups{
				List: func(context.Context) (out []gocms.AccessGroup, err error) {
					for _, handle := range c.groups {
						out = append(out, gocms.AccessGroup{Handle: handle, Title: "The " + handle})
					}
					return out, c.listErr
				},
				Visitor: func(context.Context) ([]string, error) { c.asked.Add(1); return c.visitor, c.err },
				Denied: func(r *web.Request, _ models.Entry) *web.Response {
					if r.URL.Query().Has("answer") {
						return web.Redirect("/join")
					}
					return nil
				},
			}
		})},
		Routes: laravel.Routes{Web: func(r *routing.Router, _ *config.Config) {
			r.Get("/list", func(*web.Request) *web.Response { return web.View("list", nil) })
			r.Get("/filter", func(*web.Request) *web.Response { return web.View("filter", nil) })
		}},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabase(), "CMS_ASSET_DISK": "public"}), laraveltest.RefreshDatabase,
		laraveltest.FakeDisk("local"), laraveltest.FakeDisk("public")).WithoutRedirects()
	return c
}

func TestAccessGroups(t *testing.T) {
	c := newClub(t)
	if err := model.Create(c.Context(), &models.Collection{Handle: "pages", Title: "Pages"}); err != nil {
		t.Fatal(err)
	}
	addPage(t, c.Client, "pages", "open", "")
	addPage(t, c.Client, "pages", "gold", "group:gold")
	addPage(t, c.Client, "pages", "similar", "group:gold_x")
	addPage(t, c.Client, "pages", "capital", "group:Gold")
	addPage(t, c.Client, "pages", "both", "staff,group:board,group:gold")
	addPage(t, c.Client, "pages", "rule", "gold") // a rule that doesn't exist, not the group
	addPage(t, c.Client, "pages", "empty", ",")

	c.Get("/list").AssertOK().AssertSee("[open]|").AssertDontSee("IN")
	c.Get("/gold").AssertStatus(403).AssertSee("FOR The gold").AssertDontSee("secret")
	c.Get("/gold?answer").AssertRedirect("/join")
	c.Get("/both").AssertStatus(403).AssertSee("FOR Staff The board The gold")
	c.Get("/filter").AssertSee("has [both][gold] not [capital][empty][open][rule][similar]")

	c.visitor = []string{"gold"}
	c.asked.Store(0)
	c.Get("/list").AssertSee("[both][gold][open]|IN")
	if n := c.asked.Load(); n != 1 {
		t.Errorf("the groups were asked for %d times", n)
	}
	c.Get("/both").AssertOK().AssertSee("secret-both")
	for _, closed := range []string{"/similar", "/capital", "/rule", "/empty"} {
		c.Get(closed).AssertStatus(403).AssertDontSee("secret")
	}
	c.GetJSON("/api/cms/collections/pages/entries").AssertOK().AssertSee(`"slug":"open"`).AssertDontSee(`"slug":"gold"`).AssertDontSee(`"slug":"both"`).AssertDontSee(`"slug":"empty"`)
	if cache := c.Get("/open").Header.Get("Cache-Control"); !strings.Contains(cache, "private") {
		t.Errorf("Cache-Control is %q", cache)
	}

	// Without an answer, the visitor is in no group. Rules still count.
	c.err = errors.New("no database")
	c.staff.Store(true)
	c.asked.Store(0)
	c.Get("/list").AssertOK().AssertSee("[both][open]|IN")
	if n := c.asked.Load(); n != 1 {
		t.Errorf("failing groups were asked for %d times", n)
	}
	c.staff.Store(false)
	c.Get("/gold").AssertStatus(500).AssertDontSee("secret")
	c.asked.Store(0)
	c.Get("/both").AssertStatus(500)
	if n := c.asked.Load(); n != 1 {
		t.Errorf("failing groups were asked for %d times", n)
	}
}

// Names of groups are nice to have in an answer, but it's given without them.
func TestDeniedWithoutGroupNames(t *testing.T) {
	c := newClub(t)
	if err := model.Create(c.Context(), &models.Collection{Handle: "pages", Title: "Pages"}); err != nil {
		t.Fatal(err)
	}
	addPage(t, c.Client, "pages", "rule", "staff")
	addPage(t, c.Client, "pages", "gold", "group:gold")
	c.listErr = errors.New("no database")
	c.Get("/rule").AssertStatus(403).AssertSee("FOR Staff")
	c.Get("/gold").AssertStatus(403).AssertSee("FOR gold")
	c.Get("/gold?answer").AssertRedirect("/join")
}

func TestContainerAccessIsTidied(t *testing.T) {
	c := newClub(t)
	seedAdminAndToken(t, c.Client)
	container := addVault(t, c.Client, "staff")
	c.Post("/cp/login", url.Values{"email": {"super@example.com"}, "password": {"secretpass123"}})
	for sent, want := range map[string]string{" staff, group:gold,staff ": "staff,group:gold", " public ": ""} {
		c.PostJSON("/cp/asset-containers/vault", map[string]any{"title": "Vault", "disk": "local", "settings": map[string]any{"root": "vault", "access": sent}}).AssertOK()
		if err := model.Refresh(c.Context(), container); err != nil {
			t.Fatal(err)
		}
		if got := container.Settings.V.Access; got != want {
			t.Errorf("%q is stored as %q", sent, got)
		}
	}
}

func TestChoosingGroups(t *testing.T) {
	c := newClub(t)
	_, token := seedAdminAndToken(t, c.Client)
	c.Post("/cp/login", url.Values{"email": {"super@example.com"}, "password": {"secretpass123"}})
	c.Post("/cp/collections", url.Values{"title": {"News"}, "handle": {"news"}})
	settings := url.Values{"configure": {"true"}, "title": {"News"}, "route": {"/news/{slug}"}, "view[access]": {"group:gold, group:board"}}
	c.Post("/cp/collections/news/settings", settings).AssertRedirect("/cp/collections/news")
	c.Get("/cp/collections/news/create").AssertSee(`inherits="The gold, The board"`).AssertSee("group:gold_x")
	for _, wrong := range []string{",", "group:none", "group:gold,none", "public,group:gold", "public"} {
		settings.Set("view[access]", wrong)
		c.Post("/cp/collections/news/settings", settings).AssertStatus(422)
	}
	form := url.Values{"slug": {"a"}, "published": {"true"}, "blueprint": {"news"}, "field[title]": {"A"}, "view[access]": {"staff,group:gold"}}
	c.Post("/cp/collections/news/entries", form).AssertStatus(302)
	c.Get("/cp/collections/news").AssertSee("Staff, The gold")
	entry, err := model.Query[models.Entry]().First(c.Context())
	if err != nil {
		t.Fatal(err)
	}

	// A group that is gone can be kept, but not chosen anew.
	c.groups = []string{"board"}
	path := "/cp/collections/news/entries/" + entry.ID
	c.Get(path).AssertOK().AssertSee("&#34;missing&#34;:true")
	form.Set("view[access]", "group:gold")
	c.Post(path, form).AssertStatus(302)
	c.visitor = []string{"board"}
	c.Get("/news/a").AssertStatus(403)

	api := c.WithToken(token)
	apiPath := "/api/cms/collections/news/entries/" + entry.ID
	for _, wrong := range []string{",", "group:none", "public,staff"} {
		api.PatchJSON(apiPath, map[string]any{"access": wrong}).AssertStatus(422)
	}
	api.PatchJSON(apiPath, map[string]any{"access": "group:board, staff"}).AssertOK().AssertSee(`"access":"group:board,staff"`)
	api.PatchJSON(apiPath, map[string]any{"access": "group:gold"}).AssertStatus(422)
	c.Get("/news/a").AssertOK()
}

func TestGroupsProtectFiles(t *testing.T) {
	c := newClub(t)
	_, token := seedAdminAndToken(t, c.Client)
	container := addVault(t, c.Client, "staff,group:gold")
	c.Get("/cms-files/vault/guide%201.pdf").AssertStatus(403).AssertDontSee("secret")
	c.visitor = []string{"gold"}
	c.Get("/cms-files/vault/guide%201.pdf").AssertOK().AssertSee("secret-guide")
	if _, err := assets.Upload(c.Context(), container, "", "b.txt", bytes.NewReader([]byte("b")), "", nil); err != nil {
		t.Fatal(err)
	}
	api := c.WithToken(token)
	api.PutJSON("/api/cms/assets/containers/vault", map[string]any{"title": "Vault", "settings": map[string]any{"access": ","}}).AssertStatus(422)
	api.PutJSON("/api/cms/assets/containers/vault", map[string]any{"title": "Vault", "settings": map[string]any{"access": "group:board"}}).AssertOK()
	c.Get("/cms-files/vault/guide%201.pdf").AssertStatus(403)
}
