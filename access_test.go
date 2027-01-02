package gocms_test

import (
	"context"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/schema"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms"
	"github.com/ekrist1/gocms/importer"
	"github.com/ekrist1/gocms/models"
)

// customer is a user of the application, in a table that GoCMS knows nothing about.
type customer struct {
	model.Model
	ID            int64
	Email         string
	Password      string
	Plan          string
	RememberToken *string
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

func (customer) TableName() string        { return "customers" }
func (c customer) AuthIdentifier() string { return strconv.FormatInt(c.ID, 10) }
func (c customer) AuthPassword() string   { return c.Password }
func (c customer) AuthRememberToken() string {
	if c.RememberToken == nil {
		return ""
	}
	return *c.RememberToken
}

func shopApp(t *testing.T) *laraveltest.Client {
	t.Helper()
	rules := gocms.AccessRules{
		{Handle: "members", Title: "Members only", Allow: func(ctx context.Context) (bool, error) {
			return auth.User[customer](ctx) != nil, nil
		}, Denied: func(*web.Request, models.Entry) *web.Response { return web.Fail(auth.ErrUnauthenticated) }},
		{Handle: "premium", Allow: func(ctx context.Context) (bool, error) {
			user := auth.User[customer](ctx)
			return user != nil && user.Plan == "premium", nil
		}},
		{Handle: "bought", AllowEntry: func(ctx context.Context, entry models.Entry) (bool, error) {
			user := auth.User[customer](ctx)
			return user != nil && entry.Slug == "course-"+user.Plan, nil
		}},
		{Handle: "broken", Allow: func(context.Context) (bool, error) { return true, errors.New("no database") }},
	}
	views := fstest.MapFS{
		"list.html":       {Data: []byte(`{{range cmsEntries "pages" "slug:not" "broken" "sort" "slug"}}[{{.Slug}}]{{end}}|{{range cmsEntries "pages" "protected" true "access:not" "broken" "sort" "slug"}}[{{.Slug}}{{if not .Allowed}} locked{{end}}]{{end}}|{{if cmsAllowed "premium"}}PREMIUM{{end}}`)},
		"filter.html":     {Data: []byte(`only {{range cmsEntries "pages" "protected" true "access" "premium"}}[{{.Slug}}]{{end}} not {{range cmsEntries "pages" "protected" true "access:not" "premium" "sort" "slug"}}[{{.Slug}}]{{end}}`)},
		"tree.html":       {Data: []byte(`{{range cmsTree "docs"}}[{{.Title}}{{range .Children}}>{{.Title}}{{end}}]{{end}}|{{range cmsNav "main"}}[{{.Title}}]{{end}}`)},
		"pages/show.html": {Data: []byte(`{{.Title}}:{{index .Data "body"}}{{if cmsAllowed "premium"}} PREMIUM{{end}}`)},
		"cms/denied.html": {Data: []byte(`TEASER {{.Entry.Fields.intro}} {{.Rule.Handle}}`)},
	}
	client := laraveltest.New(t, laravel.Options{
		Drivers: testDrivers, Views: views,
		Packages: []laravel.Package{gocms.New(func(c *gocms.Config) { c.APIPublicRead = true; c.Access = rules[:3] })},
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			m.Web.Append(auth.Session[customer]{})
			m.Tokens = true // for the application's own API
		},
		Routes: laravel.Routes{Web: func(r *routing.Router, _ *config.Config) {
			r.Get("/login", func(*web.Request) *web.Response { return web.Text("shop login") }).Name("login")
			r.Post("/login", func(r *web.Request) *web.Response {
				in, err := r.Bind[struct {
					Email    string `json:"email"`
					Password string `json:"password"`
				}]()
				if err != nil {
					return web.Fail(err)
				}
				if err := auth.Attempt(r, in.Email, in.Password, true); err != nil {
					return web.Fail(err)
				}
				return auth.RedirectIntended("/")
			})
			r.Post("/logout", func(r *web.Request) *web.Response {
				if err := auth.Logout(r); err != nil {
					return web.Fail(err)
				}
				return web.Redirect("/")
			})
			r.Get("/filter", func(*web.Request) *web.Response { return web.View("filter", nil) })
			r.Get("/tree", func(*web.Request) *web.Response { return web.View("tree", nil) })
			r.Get("/list", func(*web.Request) *web.Response { return web.View("list", nil) })
		}},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabase(), "CMS_ASSET_DISK": "public"}), laraveltest.RefreshDatabase).WithoutRedirects()

	ctx := client.Context()
	if err := schema.Create(ctx, "customers", func(table *schema.Blueprint) {
		table.ID()
		table.String("email").Unique()
		table.String("password")
		table.String("plan")
		table.RememberToken()
		table.Timestamps()
	}); err != nil {
		t.Fatal(err)
	}
	password, err := hash.Make(ctx, "secretpass123")
	if err != nil {
		t.Fatal(err)
	}
	for _, plan := range []string{"free", "premium"} {
		if err := model.Create(ctx, &customer{Email: plan + "@example.com", Password: password, Plan: plan}); err != nil {
			t.Fatal(err)
		}
	}
	return client
}

func addPage(t *testing.T, client *laraveltest.Client, collection, slug, access string) models.Entry {
	t.Helper()
	uri := "/" + slug
	if collection != "pages" {
		uri = "/" + collection + uri
	}
	entry := models.Entry{
		Site: "default", Published: true, Status: "published", Slug: slug, URI: &uri, Collection: collection, Blueprint: collection, Access: access,
		Data: db.NewJSON(map[string]any{"title": slug, "intro": "intro-" + slug, "body": "secret-" + slug}),
	}
	if err := model.Create(client.Context(), &entry); err != nil {
		t.Fatal(err)
	}
	return entry
}

func TestProtectedEntries(t *testing.T) {
	client := shopApp(t)
	ctx := client.Context()
	for handle, access := range map[string]string{"pages": "", "guides": "members"} {
		if err := model.Create(ctx, &models.Collection{Handle: handle, Title: handle, Settings: db.NewJSON(models.CollectionSettings{
			Access: access, Routes: map[string]string{"default": "/" + handle + "/{slug}"},
		})}); err != nil {
			t.Fatal(err)
		}
	}
	addPage(t, client, "pages", "about", "")
	addPage(t, client, "pages", "club", "members")
	addPage(t, client, "pages", "course-free", "bought")
	addPage(t, client, "pages", "gone", "removed-rule")
	addPage(t, client, "pages", "vip", "premium")
	addPage(t, client, "guides", "inner", "")
	addPage(t, client, "guides", "taster", models.Public)

	signIn := func(plan string) {
		client.Post("/login", url.Values{"email": {plan + "@example.com"}, "password": {"secretpass123"}}).AssertStatus(302)
	}

	// Visitors
	client.Get("/about").AssertOK().AssertSee("secret-about").AssertDontSee("PREMIUM").AssertHeader("Cache-Control", "private, no-cache")
	client.Get("/guides/taster").AssertOK()
	client.Get("/list").AssertHeader("Cache-Control", "private, no-cache")
	client.Get("/filter").AssertSee("only [vip] not [about][club][course-free][gone]")
	client.Get("/list").AssertSee("[about]|[about][club locked][course-free locked][gone locked][vip locked]|")
	for path, secret := range map[string]string{"/club": "secret-club", "/guides/inner": "secret-inner"} {
		client.Get(path).AssertRedirect("/login").AssertDontSee(secret).AssertHeader("Cache-Control", "private, no-store")
	}
	client.Get("/vip").AssertStatus(403).AssertSee("TEASER intro-vip premium").AssertDontSee("secret-vip").AssertHeader("Cache-Control", "private, no-store")
	client.Get("/course-free").AssertStatus(403).AssertDontSee("secret")
	client.Get("/gone").AssertStatus(403).AssertDontSee("secret")
	sitemap := client.Get("/sitemap.xml").AssertOK().AssertSee("/about").AssertSee("/guides/taster")
	api := client.Get("/api/cms/collections/pages/entries").AssertOK().AssertSee(`"slug":"about"`).AssertDontSee("secret-about")
	for _, slug := range []string{"club", "vip", "course-free", "gone", "inner"} {
		sitemap.AssertDontSee(slug)
		api.AssertDontSee(`"slug":"` + slug + `"`)
	}
	client.Get("/api/cms/collections/pages/entries/vip").AssertStatus(404)
	client.Get("/api/cms/collections/guides/entries").AssertOK().AssertSee(`"slug":"taster"`).AssertDontSee(`"slug":"inner"`)

	// A customer, who is sent back to the page they asked for
	client.Get("/club").AssertRedirect("/login")
	client.Post("/login", url.Values{"email": {"free@example.com"}, "password": {"secretpass123"}}).AssertRedirect("/club")
	client.Get("/club").AssertOK().AssertSee("secret-club").AssertHeader("Cache-Control", "private, no-store")
	client.Get("/guides/inner").AssertOK()
	client.Get("/course-free").AssertOK()
	client.Get("/vip").AssertStatus(403)
	client.Get("/gone").AssertStatus(403)
	client.Get("/list").AssertSee("[about][club]|[about][club][course-free][gone locked][vip locked]|")
	// Being a customer gives nothing in the API or the Control Panel.
	client.Get("/api/cms/collections/pages/entries/club").AssertStatus(404)
	client.Get("/cp").AssertRedirect("/cp/login")
	client.Post("/logout", nil)

	signIn("premium")
	client.Get("/vip").AssertOK().AssertSee("secret-vip PREMIUM")
	client.Get("/course-free").AssertStatus(403)
}

func TestTreesHideProtectedEntries(t *testing.T) {
	client := shopApp(t)
	ctx := client.Context()
	col := models.Collection{Handle: "docs", Title: "Docs", Settings: db.NewJSON(models.CollectionSettings{Structure: &models.CollectionStructure{}})}
	if err := model.Create(ctx, &col); err != nil {
		t.Fatal(err)
	}
	open, closed := addPage(t, client, "docs", "open", ""), addPage(t, client, "docs", "closed", "members")
	under, vip := addPage(t, client, "docs", "under", ""), addPage(t, client, "docs", "vip", "premium")
	if _, err := models.SaveOrder(ctx, "docs", "default", []models.TreeNode{
		{Entry: open.ID, Children: []models.TreeNode{{Entry: vip.ID}}}, {Entry: closed.ID, Children: []models.TreeNode{{Entry: under.ID}}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := model.Create(ctx, &models.Tree{Handle: "main", Type: "navigation", Site: "default", Tree: db.NewJSON([]models.TreeNode{{Entry: closed.ID}})}); err != nil {
		t.Fatal(err)
	}
	// A menu keeps the link, so that visitors find where to sign in.
	client.Get("/tree").AssertOK().AssertSee("[open]|[closed]")
	client.Get("/api/cms/collections/docs/tree").AssertOK().AssertSee(open.ID).AssertDontSee(closed.ID).AssertDontSee(vip.ID)
	client.Post("/login", url.Values{"email": {"free@example.com"}, "password": {"secretpass123"}})
	client.Get("/tree").AssertSee("[open][closed>under]|[closed]")
}

func TestEditorsAndCustomersSignInApart(t *testing.T) {
	client := shopApp(t)
	ctx := client.Context()
	_, token := seedAdminAndToken(t, client)
	if err := model.Create(ctx, &models.Collection{Handle: "pages", Title: "Pages"}); err != nil {
		t.Fatal(err)
	}
	vip := addPage(t, client, "pages", "vip", "premium")
	credentials := url.Values{"email": {"super@example.com"}, "password": {"secretpass123"}, "remember": {"true"}}

	client.Post("/login", url.Values{"email": {"free@example.com"}, "password": {"secretpass123"}})
	client.Post("/login", credentials).AssertInvalid("email") // an editor isn't a customer
	client.Post("/cp/login", url.Values{"email": {"free@example.com"}, "password": {"secretpass123"}}).AssertRedirect("/cp/login")
	client.Get("/cp/login").AssertSee("do not match")

	res := client.Post("/cp/login", credentials).AssertRedirect("/cp/")
	names := ""
	for _, c := range res.Header.Values("Set-Cookie") {
		names += strings.SplitN(c, "=", 2)[0] + " "
		if strings.HasPrefix(c, "cms_") && !strings.Contains(c, "Path=/cp;") {
			t.Errorf("sent outside the control panel: %s", c)
		}
	}
	if !strings.Contains(names, "cms_session") || !strings.Contains(names, "cms_remember") || strings.Contains(names, "XSRF-TOKEN") {
		t.Errorf("cookies: %s", names)
	}
	client.Get("/cp").AssertOK().AssertSee("Super Admin")
	client.Get("/vip").AssertStatus(403) // still the customer

	// Previews don't ask rules about customers.
	client.Post("/cp/collections/pages/entries/"+vip.ID+"/preview", url.Values{"slug": {"vip"}, "blueprint": {"pages"}, "field[title]": {"vip"}}).AssertOK().AssertSee("secret-vip PREMIUM")

	// Forms are still checked for where they come from.
	form := client.Get("/cp/users").AssertOK().Body
	if !strings.Contains(form, `name="_token"`) {
		t.Error("no token in the form")
	}

	client.Post("/logout", nil)
	client.Get("/cp").AssertOK()
	client.Post("/login", url.Values{"email": {"premium@example.com"}, "password": {"secretpass123"}})
	client.Post("/cp/logout", nil).AssertRedirect("/cp/login")
	client.Get("/cp/users?x=1").AssertRedirect("/cp/login")
	client.Get("/vip").AssertOK()
	client.Post("/cp/login", credentials).AssertRedirect("/cp/users?x=1")

	// The API knows GoCMS's tokens, though the application has others.
	client.WithToken(token).Get("/api/cms/me").AssertOK().AssertSee("super@example.com")
	client.WithToken(token).Get("/api/cms/collections/pages/entries/vip").AssertOK().AssertSee("secret-vip")
	client.WithToken("cms_wrong").GetJSON("/api/cms/me").AssertStatus(401)
}

func TestChoosingAccess(t *testing.T) {
	client := shopApp(t)
	ctx := client.Context()
	_, token := seedAdminAndToken(t, client)
	client.Post("/cp/login", url.Values{"email": {"super@example.com"}, "password": {"secretpass123"}})
	client.Post("/cp/collections", url.Values{"title": {"News"}, "handle": {"news"}})
	client.Get("/cp/collections/news?settings=1").AssertOK().AssertSee("Who can see it").AssertSee("Members only")
	settings := url.Values{"configure": {"true"}, "title": {"News"}, "route": {"/news/{slug}"}, "view[access]": {"members"}}
	client.Post("/cp/collections/news/settings", settings).AssertRedirect("/cp/collections/news")
	settings.Set("view[access]", "nonsense")
	client.Post("/cp/collections/news/settings", settings).AssertStatus(422)

	entry := func() models.Entry {
		e, err := model.Query[models.Entry]().WhereEq("collection", "news").WhereNull("origin_id").First(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	client.Get("/cp/collections/news/create").AssertSee(`inherits="Members only"`)
	form := url.Values{"slug": {"a"}, "published": {"true"}, "blueprint": {"news"}, "field[title]": {"A"}, "view[access]": {"premium"}}
	client.Post("/cp/collections/news/entries", form).AssertStatus(302)
	e := entry()
	if e.Access != "premium" {
		t.Fatalf("access is %q", e.Access)
	}
	client.Get("/cp/collections/news").AssertSee(">premium</small>")
	path := "/cp/collections/news/entries/" + e.ID

	// Leaving the choice out of a form keeps it.
	form.Del("view[access]")
	client.Post(path, form).AssertStatus(302)
	if e = entry(); e.Access != "premium" {
		t.Errorf("access is %q after a save", e.Access)
	}

	// Translations follow.
	api := client.WithToken(token)
	api.PostJSON("/api/cms/collections/news/entries", map[string]any{"site": "no", "slug": "a-no", "origin_id": e.ID, "access": "public", "published": true, "data": map[string]any{"title": "A"}}).
		AssertStatus(201).AssertSee(`"access":"premium"`)
	api.PatchJSON("/api/cms/collections/news/entries/"+e.ID, map[string]any{"access": "nonsense"}).AssertStatus(422)
	api.PatchJSON("/api/cms/collections/news/entries/"+e.ID, map[string]any{"access": "members"}).AssertOK()
	if n, _ := model.Query[models.Entry]().WhereEq("access", "members").Count(ctx); n != 2 {
		t.Errorf("%d entries are protected", n)
	}

	// A rule that is gone stays visible, and can be kept.
	if err := model.Update(ctx, &e, db.Values{"access": "old"}); err != nil {
		t.Fatal(err)
	}
	client.Get(path).AssertOK().AssertSee(`&#34;handle&#34;:&#34;old&#34;,&#34;title&#34;:&#34;old&#34;,&#34;missing&#34;:true`)
	form.Set("view[access]", "old")
	client.Post(path, form).AssertStatus(302)
}

func TestDraftsNeedMoreThanAToken(t *testing.T) {
	client := newTestApp(t, nil)
	ctx := client.Context()
	_, token := seedAdminAndToken(t, client)
	if err := model.Create(ctx, &models.Collection{Handle: "pages", Title: "Pages"}); err != nil {
		t.Fatal(err)
	}
	draft := addPage(t, client, "pages", "draft", "")
	if err := model.Update(ctx, &draft, db.Values{"published": false, "status": "draft"}); err != nil {
		t.Fatal(err)
	}
	if err := model.Create(ctx, &models.Role{Handle: "editor", Title: "Editor", Permissions: db.NewJSON([]string{"access cp"})}); err != nil {
		t.Fatal(err)
	}
	tokenFor := func(name string, roles ...string) string {
		user := models.User{Name: name, Email: name + "@example.com", Password: "x", Roles: db.NewJSON(roles), Groups: db.NewJSON([]string{}),
			Preferences: db.NewJSON(map[string]any{}), Data: db.NewJSON(map[string]any{})}
		if err := model.Create(ctx, &user); err != nil {
			t.Fatal(err)
		}
		_, plain, err := models.CreateToken(ctx, &user, "cms_", name)
		if err != nil {
			t.Fatal(err)
		}
		return plain
	}
	path := "/api/cms/collections/pages/entries/draft"
	client.GetJSON(path).AssertStatus(404)
	client.WithToken(tokenFor("nobody")).GetJSON(path).AssertStatus(404)
	client.WithToken(tokenFor("editor", "editor")).GetJSON(path).AssertOK()
	client.WithToken(token).GetJSON(path).AssertOK()
	client.WithToken(token).PostJSON("/api/cms/tokens", map[string]any{"name": "x"}).AssertStatus(201).AssertSee("plain_text_token").AssertSee("cms_")
}

func TestTwoFactorSignIn(t *testing.T) {
	client := newTestApp(t, nil).WithoutRedirects()
	ctx := client.Context()
	admin, _ := seedAdminAndToken(t, client)
	credentials := url.Values{"email": {"super@example.com"}, "password": {"secretpass123"}}
	client.Post("/cp/login", credentials).AssertRedirect("/cp/")

	client.Post("/cp/account/two-factor", url.Values{"password": {"wrong"}})
	client.Get("/cp/account").AssertSee("That isn’t your password").AssertDontSee("<svg")
	client.Post("/cp/account/two-factor", url.Values{"password": {"secretpass123"}}).AssertRedirect("/cp/account")
	setup := client.Get("/cp/account").AssertOK().AssertSee("<svg").AssertHeader("Cache-Control", "no-store")
	client.Post("/cp/account/two-factor/confirm", url.Values{"code": {"000000x"}})
	client.Get("/cp/account").AssertSee("invalid").AssertSee("<svg")
	client.Post("/cp/account/two-factor/confirm", url.Values{"code": {setup.TwoFactorCode()}})
	client.Refresh(&admin)
	if admin.TwoFactor == nil {
		t.Fatal("two-factor sign-in isn't on")
	}
	codes := admin.TwoFactorCredentials().RecoveryCodes()
	client.Get("/cp/account").AssertSee(codes[0]).AssertSee("8 recovery codes")
	client.Get("/cp/account").AssertDontSee(codes[0])
	client.Post("/cp/account/two-factor/cancel", nil)
	if client.Refresh(&admin); admin.TwoFactor == nil {
		t.Fatal("cancelling a setup turned it off without a password")
	}

	client.Post("/cp/logout", nil)
	client.Get("/cp/login/code").AssertRedirect("/cp/login")
	client.Post("/cp/login", credentials).AssertRedirect("/cp/login/code")
	client.Get("/cp").AssertRedirect("/cp/login") // the password alone isn't enough
	client.Get("/cp/login/code").AssertOK().AssertSee("Enter your code")
	client.Post("/cp/login/code", url.Values{"code": {"nonsense"}}).AssertRedirect("/cp/login/code")
	client.Get("/cp/login/code").AssertSee("invalid")
	client.Post("/cp/login/code", url.Values{"code": {codes[0]}}).AssertStatus(302)
	client.Get("/cp/account").AssertOK().AssertSee("7 recovery codes")

	client.Post("/cp/account/two-factor/codes", url.Values{"password": {"secretpass123"}})
	client.Get("/cp/account").AssertDontSee(codes[1]).AssertSee("8 recovery codes")
	client.Post("/cp/account/two-factor/off", url.Values{"password": {"secretpass123"}})
	if client.Refresh(&admin); admin.TwoFactor != nil {
		t.Error("two-factor sign-in is still on")
	}
	client.Get("/cp").AssertOK()

	// Someone who lost everything gets help, but not from those with less access.
	secret, err := auth.GenerateTwoFactorCredentials(ctx)
	if err != nil {
		t.Fatal(err)
	}
	lost := func() models.User {
		user := models.User{Name: "Lost", Email: "lost" + strconv.Itoa(int(time.Now().UnixNano())) + "@example.com", Password: admin.Password, Super: true,
			Roles: db.NewJSON([]string{}), Groups: db.NewJSON([]string{}), Preferences: db.NewJSON(map[string]any{}), Data: db.NewJSON(map[string]any{}),
			TwoFactor: new(crypt.NewEncrypted(secret))}
		if err := model.Create(ctx, &user); err != nil {
			t.Fatal(err)
		}
		return user
	}
	user := lost()
	client.Get("/cp/users").AssertSee("Turn off two-factor sign-in for Lost")
	if err := model.Create(ctx, &models.Role{Handle: "hr", Title: "HR", Permissions: db.NewJSON([]string{"access cp", "view users", "edit users"})}); err != nil {
		t.Fatal(err)
	}
	hr := models.User{Name: "HR", Email: "hr@example.com", Password: "x", Roles: db.NewJSON([]string{"hr"}), Groups: db.NewJSON([]string{}),
		Preferences: db.NewJSON(map[string]any{}), Data: db.NewJSON(map[string]any{})}
	if err := model.Create(ctx, &hr); err != nil {
		t.Fatal(err)
	}
	reset := "/cp/users/" + user.ID + "/two-factor/reset"
	client.ActingAs(&hr).Post(reset, nil)
	if client.Refresh(&user); user.TwoFactor == nil {
		t.Fatal("someone with less access turned it off")
	}
	client.ActingAs(&admin).Post(reset, nil).AssertRedirect("/cp/users")
	if client.Refresh(&user); user.TwoFactor != nil {
		t.Error("an administrator can't turn it off")
	}
	user = lost()
	client.Command("cms:reset-two-factor --email=" + user.Email).AssertSuccessful()
	if client.Refresh(&user); user.TwoFactor != nil {
		t.Error("the command doesn't turn it off")
	}
}

func TestAccessRulesAreChecked(t *testing.T) {
	yes := func(context.Context) (bool, error) { return true, nil }
	for name, rules := range map[string]gocms.AccessRules{
		"no function":  {{Handle: "a"}},
		"no handle":    {{Allow: yes}},
		"reserved":     {{Handle: "public", Allow: yes}},
		"twice":        {{Handle: "a", Allow: yes}, {Handle: "a", Allow: yes}},
		"two deciders": {{Handle: "a", Allow: yes, AllowEntry: func(context.Context, models.Entry) (bool, error) { return true, nil }}},
	} {
		if rules.Check() == nil {
			t.Errorf("accepted: %s", name)
		}
	}
}

func TestFailingRuleClosesThePage(t *testing.T) {
	failing := gocms.AccessRules{{Handle: "broken", Allow: func(context.Context) (bool, error) { return true, errors.New("no database") }}}
	client := newTestApp(t, func(c *gocms.Config) { c.APIPublicRead = true; c.Access = failing })
	if err := model.Create(client.Context(), &models.Collection{Handle: "pages", Title: "Pages"}); err != nil {
		t.Fatal(err)
	}
	addPage(t, client, "pages", "a", "broken")
	client.Get("/a").AssertStatus(500).AssertDontSee("secret-a")
}

// addTranslation adds a page to a collection, as a translation of another.
func addTranslation(t *testing.T, client *laraveltest.Client, token, collection, slug, origin string) (models.Entry, int) {
	t.Helper()
	res := client.WithToken(token).PostJSON("/api/cms/collections/"+collection+"/entries", map[string]any{
		"site": "no", "slug": slug, "origin_id": origin, "published": true, "access": "public", "data": map[string]any{"title": slug},
	})
	entry, err := model.Query[models.Entry]().WhereEq("slug", slug).First(client.Context())
	if err != nil && !db.IsNotFound(err) {
		t.Fatal(err)
	}
	return entry, res.Status
}

func TestTranslationsAreAsProtectedAsTheirOriginal(t *testing.T) {
	client := shopApp(t)
	ctx := client.Context()
	_, token := seedAdminAndToken(t, client)
	for handle, access := range map[string]string{"pages": "", "guides": "members"} {
		if err := model.Create(ctx, &models.Collection{Handle: handle, Title: handle, Settings: db.NewJSON(models.CollectionSettings{Access: access})}); err != nil {
			t.Fatal(err)
		}
	}
	a := addPage(t, client, "pages", "a", "")
	b, status := addTranslation(t, client, token, "pages", "b", a.ID)
	if status != 201 {
		t.Fatalf("status %d", status)
	}
	c, _ := addTranslation(t, client, token, "pages", "c", b.ID)
	client.WithToken(token).PatchJSON("/api/cms/collections/pages/entries/"+a.ID, map[string]any{"access": "members"}).AssertOK()
	client.Refresh(&b)
	client.Refresh(&c)
	if b.Access != "members" || c.Access != "members" {
		t.Errorf("translations have access %q and %q", b.Access, c.Access)
	}

	// An original elsewhere has other protection, and one that doesn't exist none.
	guide := addPage(t, client, "guides", "guide", "")
	for name, origin := range map[string]string{"elsewhere": guide.ID, "missing": "00000000-0000-4000-8000-000000000000"} {
		if _, status := addTranslation(t, client, token, "pages", name, origin); status != 422 {
			t.Errorf("an original %s gives status %d", name, status)
		}
	}
}

func TestImportedTranslationsFollowTheirOriginal(t *testing.T) {
	client := shopApp(t)
	dir := t.TempDir()
	for name, content := range map[string]string{
		"content/collections/guides.yaml":      "title: Guides\ninject:\n  protect: ' members , members'\nroute: '/guides/{slug}'\n",
		"content/collections/guides/en/one.md": "---\nid: 11111111-1111-4111-8111-111111111111\ntitle: One\n---\n",
		"content/collections/guides/no/one.md": "---\nid: 22222222-2222-4222-8222-222222222222\norigin: 11111111-1111-4111-8111-111111111111\ntitle: En\nprotect: public\n---\n",
	} {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := importer.ImportStatamicDir(client.Context(), dir, "default"); err != nil {
		t.Fatal(err)
	}
	col, err := model.Query[models.Collection]().WhereEq("handle", "guides").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	translation, err := model.Find[models.Entry](client.Context(), "22222222-2222-4222-8222-222222222222")
	if err != nil {
		t.Fatal(err)
	}
	if rule := translation.Protection(&col); rule != "members" {
		t.Errorf("the translation is protected by %q", rule)
	}
	if got := models.TidyAccess(" , "); got != "," {
		t.Errorf("a choice without handles became %q", got)
	}
}
