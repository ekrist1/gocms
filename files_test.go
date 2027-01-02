package gocms_test

import (
	"bytes"
	"context"
	"net/url"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"github.com/ekrist1/gocms"
	"github.com/ekrist1/gocms/assets"
	"github.com/ekrist1/gocms/images"
	"github.com/ekrist1/gocms/models"
)

// filesApp has a rule that lets in those who have been at /join.
func filesApp(t *testing.T) *laraveltest.Client {
	t.Helper()
	var in atomic.Bool
	joined := func(context.Context) (bool, error) { return in.Load(), nil }
	views := fstest.MapFS{
		"files.html":      {Data: []byte(`{{with cmsAssetMeta "vault::team/photo.jpg"}}URL={{.URL}} ALLOWED={{.Allowed}} IMG={{.Picture "card"}} SRC={{.ImageURL "card"}}{{end}} REF={{cmsAsset "vault::guide 1.pdf"}} TWO={{cmsAssetURL "vault" "guide 1.pdf"}}`)},
		"pages/show.html": {Data: []byte(`{{.ContentHTML}}|{{.Fields.file}}`)},
	}
	return laraveltest.New(t, laravel.Options{
		Drivers: testDrivers, Views: views,
		Packages: []laravel.Package{gocms.New(func(c *gocms.Config) {
			c.Images = images.Presets{"card": {Width: 60}}
			c.Access = gocms.AccessRules{
				{Handle: "members", Title: "Members only", Allow: joined},
				{Handle: "login", Allow: joined, DeniedFile: func(*web.Request) *web.Response { return web.Fail(auth.ErrUnauthenticated) }},
				{Handle: "bought", AllowEntry: func(context.Context, models.Entry) (bool, error) { return true, nil }},
			}
		})},
		Routes: laravel.Routes{Web: func(r *routing.Router, _ *config.Config) {
			r.Get("/login", func(*web.Request) *web.Response { return web.Text("login") }).Name("login")
			r.Get("/join", func(*web.Request) *web.Response { in.Store(true); return web.Text("ok") })
			r.Get("/files", func(*web.Request) *web.Response { return web.View("files", nil) })
		}},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabase(), "CMS_ASSET_DISK": "public"}), laraveltest.RefreshDatabase,
		laraveltest.FakeDisk("local"), laraveltest.FakeDisk("public")).WithoutRedirects()
}

func addVault(t *testing.T, client *laraveltest.Client, access string) *models.AssetContainer {
	t.Helper()
	ctx := client.Context()
	c := &models.AssetContainer{Handle: "vault", Title: "Vault", Disk: "local", Settings: db.NewJSON(models.AssetContainerSettings{Root: "vault", Access: access, AllowUploads: true})}
	if err := model.Create(ctx, c); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{"photo.jpg": photo(200, 100), "guide 1.pdf": []byte("%PDF-secret-guide")} {
		folder := ""
		if name == "photo.jpg" {
			folder = "team"
		}
		if _, err := assets.Upload(ctx, c, folder, name, bytes.NewReader(data), "", nil); err != nil {
			t.Fatal(err)
		}
	}
	return c
}

func TestProtectedFiles(t *testing.T) {
	client := filesApp(t)
	ctx := client.Context()
	vault := addVault(t, client, "members")
	if err := assets.DiskFor(ctx, vault).Put(ctx, "vault/loose.txt", []byte("not in the library")); err != nil {
		t.Fatal(err)
	}
	const file = "/cms-files/vault/guide%201.pdf"

	client.Get(file).AssertStatus(403).AssertDontSee("secret").AssertHeader("Cache-Control", "private, no-store")
	client.Get("/cms-files/vault/missing.pdf").AssertStatus(403) // doesn't tell what there is
	client.Get("/cms-files/nowhere/a.pdf").AssertStatus(404)
	client.Get(file + "?signature=abc&expires=99999999999").AssertStatus(403)
	page := client.Get("/files").AssertOK()
	if !strings.Contains(page.Body, "ALLOWED=false IMG= SRC= ") || !strings.Contains(page.Body, "/cms-files/vault/team/photo.jpg ") ||
		strings.Count(page.Body, file) != 2 || strings.Contains(page.Body, "signature") {
		t.Errorf("for visitors: %s", page.Body)
	}

	client.Get("/join")
	client.Get(file).AssertOK().AssertSee("secret-guide").AssertHeader("Cache-Control", "private, no-cache").AssertHeader("Content-Type", "application/pdf")
	client.WithHeader("Range", "bytes=0-3").Get(file).AssertStatus(206)
	client.Get("/cms-files/vault/missing.pdf").AssertStatus(404)
	for _, p := range []string{"loose.txt", "../vault/loose.txt", "%2e%2e/vault/loose.txt", ".gocms/images"} {
		if res := client.Get("/cms-files/vault/" + p); res.Status == 200 {
			t.Errorf("%s was served", p)
		}
	}
	page = client.Get("/files").AssertSee("ALLOWED=true")
	src := regexp.MustCompile(`SRC=(\S+)`).FindStringSubmatch(page.Body)
	if src == nil || !strings.Contains(src[1], "?expires=") {
		t.Fatalf("for members: %s", page.Body)
	}
	client.Get(src[1]).AssertOK().AssertHeader("Content-Type", "image/webp")

	// Rules that are gone, or that need an entry, let nobody in.
	for _, access := range []string{"gone", "bought"} {
		settings := vault.Settings.V
		settings.Access = access
		if err := model.Update(ctx, vault, db.Values{"settings": db.NewJSON(settings)}); err != nil {
			t.Fatal(err)
		}
		if res := client.Get(file); res.Status == 200 {
			t.Errorf("%s lets people in", access)
		}
	}
	// Without a rule, the disk's own temporary addresses are used instead.
	settings := vault.Settings.V
	settings.Access = ""
	if err := model.Update(ctx, vault, db.Values{"settings": db.NewJSON(settings)}); err != nil {
		t.Fatal(err)
	}
	client.Get(file).AssertStatus(404)
	if link := assets.URLFor(ctx, vault, "guide 1.pdf"); strings.Contains(link, "cms-files") || !strings.Contains(link, "signature") {
		t.Errorf("address is %s", link)
	}
}

func TestDeniedFile(t *testing.T) {
	client := filesApp(t)
	addVault(t, client, "login")
	client.Get("/cms-files/vault/guide%201.pdf").AssertRedirect("/login").AssertHeader("Cache-Control", "private, no-store")
}

func TestProtectedFilesInThePanelAndAPI(t *testing.T) {
	client := filesApp(t)
	ctx := client.Context()
	_, token := seedAdminAndToken(t, client)
	addVault(t, client, "members")
	if err := model.Create(ctx, &models.Collection{Handle: "pages", Title: "Pages"}); err != nil {
		t.Fatal(err)
	}
	if err := model.Create(ctx, &models.Blueprint{Namespace: "collections.pages", Handle: "pages", Data: db.NewJSON(map[string]any{"fields": []any{
		map[string]any{"handle": "content", "field": map[string]any{"type": "bard"}},
		map[string]any{"handle": "file", "field": map[string]any{"type": "assets", "max_files": 1}},
	}})}); err != nil {
		t.Fatal(err)
	}
	entry := addPage(t, client, "pages", "open", "")
	content := []any{map[string]any{"type": "image", "attrs": map[string]any{"src": "asset::vault::team/photo.jpg"}}, map[string]any{"type": "paragraph", "content": []any{map[string]any{"type": "text", "text": "words"}}}}
	if err := model.Update(ctx, &entry, db.Values{"data": db.NewJSON(map[string]any{"title": "Open", "content": content, "file": "vault::guide 1.pdf"})}); err != nil {
		t.Fatal(err)
	}
	// An open page leaves the image out, and keeps the link to the file.
	client.Get("/open").AssertOK().AssertSee("words").AssertDontSee("<img").AssertSee("/cms-files/vault/guide%201.pdf")

	client.GetJSON("/api/cms/assets/containers").AssertStatus(401).AssertDontSee("vault")
	for _, path := range []string{"containers/vault", "vault", "vault/guide%201.pdf"} {
		client.GetJSON("/api/cms/assets/" + path).AssertStatus(401)
	}
	api := client.WithToken(token)
	api.Get("/api/cms/assets/containers").AssertSee("vault")
	found := api.Get("/api/cms/assets/vault/guide%201.pdf").AssertOK()
	link := regexp.MustCompile(`"url":"([^"]+)"`).FindStringSubmatch(found.Body)
	if link == nil {
		t.Fatal(found.Body)
	}
	address := strings.ReplaceAll(link[1], `\u0026`, "&")
	client.Get(address).AssertOK().AssertSee("secret-guide") // for editors, who aren't members
	client.Get(strings.Replace(address, "guide%201.pdf", "team/photo.jpg", 1)).AssertStatus(403)

	put := func(path string, in map[string]any) *webtest.Response {
		return api.PutJSON("/api/cms/"+path, in)
	}
	rule := func() string {
		c, err := model.Query[models.AssetContainer]().WhereEq("handle", "vault").First(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return c.Settings.V.Access
	}
	put("assets/containers/vault", map[string]any{"title": "Safe"}).AssertOK()
	if rule() != "members" {
		t.Error("the container was opened by leaving the rule out")
	}
	for _, access := range []string{"bought", "nonsense"} {
		put("assets/containers/vault", map[string]any{"settings": map[string]any{"access": access}}).AssertStatus(422)
	}
	api.PostJSON("/api/cms/assets/containers", map[string]any{"title": "Open", "disk": "public", "settings": map[string]any{"root": "open", "access": "members"}}).AssertStatus(422)
	put("collections/pages", map[string]any{"settings": map[string]any{"access": "members"}}).AssertOK()
	put("collections/pages", map[string]any{"title": "Pages"}).AssertOK().AssertSee(`"access":"members"`)
	client.Get("/open").AssertStatus(403)
	put("collections/pages", map[string]any{"settings": map[string]any{"access": "public"}}).AssertOK()
	client.Get("/open").AssertOK()

	client.Post("/cp/login", url.Values{"email": {"super@example.com"}, "password": {"secretpass123"}})
	client.Get("/cp/assets").AssertOK().AssertSee("Members only").AssertDontSee("bought").AssertSee("&#34;public&#34;:&#34;public&#34;")
	client.Get("/cp/assets/browse?container=vault").AssertOK().AssertSee("signature=")
	save := func(path string, in map[string]any) *webtest.Response {
		return client.PostJSON("/cp/asset-containers"+path, in)
	}
	settings := func(access string) map[string]any { return map[string]any{"root": "x", "access": access} }
	save("", map[string]any{"title": "X", "disk": "public", "settings": settings("members")}).AssertStatus(422).AssertSee("private disk")
	save("", map[string]any{"title": "X", "disk": "local", "settings": settings("bought")}).AssertStatus(422)
	save("", map[string]any{"title": "X", "disk": "local", "settings": settings("members")}).AssertStatus(201)
	save("/x", map[string]any{"title": "X", "disk": "public", "settings": settings("members")}).AssertStatus(422)

	// Previews show editors everything.
	client.Post("/cp/collections/pages/entries/"+entry.ID+"/preview", url.Values{"slug": {"open"}, "blueprint": {"pages"}}).
		AssertOK().AssertSee("signature=")
}

// Permission to change files isn't permission to see what is protected.
func TestProtectedFilesNeedMoreThanEditingThem(t *testing.T) {
	client := filesApp(t)
	ctx := client.Context()
	_, admin := seedAdminAndToken(t, client)
	vault := addVault(t, client, "members")
	if err := model.Create(ctx, &models.Role{Handle: "files", Title: "Files", Permissions: db.NewJSON([]string{"upload assets", "edit assets", "delete assets", "configure asset containers"})}); err != nil {
		t.Fatal(err)
	}
	user := models.User{Name: "Bot", Email: "bot@example.com", Password: "x", Roles: db.NewJSON([]string{"files"}), Groups: db.NewJSON([]string{}),
		Preferences: db.NewJSON(map[string]any{}), Data: db.NewJSON(map[string]any{})}
	if err := model.Create(ctx, &user); err != nil {
		t.Fatal(err)
	}
	_, token, err := models.CreateToken(ctx, &user, "cms_", "bot")
	if err != nil {
		t.Fatal(err)
	}
	bot := client.WithToken(token)
	const file = "/api/cms/assets/vault/guide%201.pdf"
	bot.PutJSON(file, map[string]any{}).AssertStatus(404).AssertDontSee("signature")
	bot.DeleteJSON(file, nil).AssertStatus(404)
	bot.PostJSON("/api/cms/assets/vault/presign", map[string]any{"path": "x.pdf"}).AssertStatus(404)
	bot.PostJSON("/api/cms/assets/vault/sync", nil).AssertStatus(404)
	bot.PostJSON("/api/cms/assets/vault", map[string]any{"folder": "x"}).AssertStatus(404)
	bot.PutJSON("/api/cms/assets/containers/vault", map[string]any{"settings": map[string]any{"access": "public"}}).AssertStatus(404)
	bot.DeleteJSON("/api/cms/assets/containers/vault", nil).AssertStatus(404)

	// "public" is how a rule is removed, and isn't kept as if it were one.
	client.WithToken(admin).PutJSON("/api/cms/assets/containers/vault", map[string]any{"settings": map[string]any{"access": "public"}}).AssertOK().AssertDontSee(`"access"`)
	if client.Refresh(vault); vault.Settings.V.Access != "" {
		t.Errorf("access is %q", vault.Settings.V.Access)
	}
	bot.PutJSON(file, map[string]any{}).AssertOK()
}
