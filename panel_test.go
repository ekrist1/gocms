package gocms_test

import (
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms"
	"github.com/ekrist1/gocms/models"
	"github.com/ekrist1/gocms/panel"
)

// forms is an extension as another package would write it.
type forms struct{}

func (forms) Register(app *laravel.Registrar) error {
	app.Views("forms", fstest.MapFS{"index.html": {Data: []byte(`{{template "cms::cp.layout" .}}{{define "content"}}<p>Form list for {{.User.Name}}</p>{{end}}`)}})
	panel.For(app).
		Permissions("Forms", panel.Permission{Handle: "view forms", Label: "View submissions"}, panel.Permission{Handle: "delete forms", Label: "Delete submissions"}).
		Nav(panel.Tools, panel.Item{Title: "Forms", Icon: "Inbox", Path: "/forms", Permission: "view forms"}).
		Nav("Shop", panel.Item{Title: "Orders", Path: "/orders"}).
		Nav(panel.Content, panel.Item{Title: "Early", Path: "/early", Order: 5}).
		Routes(func(r *routing.Router) {
			page := func(r *web.Request) *web.Response {
				return web.View("forms::index", panel.NewPage(r, "Forms"))
			}
			r.Get("/forms", page)
			r.Get("/forms/{form}", page)
			r.Get("/formsets", page)
			r.Post("/forms/clear", func(r *web.Request) *web.Response {
				panel.Flash(r, "Cleared")
				return panel.Redirect(r, "/forms")
			}).Middleware(panel.Require("delete forms"))
		})
	return nil
}

func extendedApp(t *testing.T, packages ...laravel.Package) *laraveltest.Client {
	return laraveltest.New(t, laravel.Options{Drivers: testDrivers, Packages: packages},
		laraveltest.Env(map[string]string{"DATABASE_URL": testDatabase(), "CMS_ASSET_DISK": "public"}),
		laraveltest.RefreshDatabase, laraveltest.FakeDisk("public"))
}

func userWith(t *testing.T, client *laraveltest.Client, name string, permissions ...string) models.User {
	t.Helper()
	role := models.Role{Handle: name, Title: name, Permissions: db.NewJSON(permissions)}
	if err := model.Create(client.Context(), &role); err != nil {
		t.Fatal(err)
	}
	user := models.User{Name: name, Email: name + "@example.com", Password: "x", Roles: db.NewJSON([]string{name}),
		Groups: db.NewJSON([]string{}), Preferences: db.NewJSON(map[string]any{}), Data: db.NewJSON(map[string]any{})}
	if err := model.Create(client.Context(), &user); err != nil {
		t.Fatal(err)
	}
	return user
}

func TestExtensionPagesAndSidebar(t *testing.T) {
	for name, packages := range map[string][]laravel.Package{
		"after the CMS":  {gocms.New(), forms{}},
		"before the CMS": {forms{}, gocms.New()},
	} {
		t.Run(name, func(t *testing.T) {
			client := extendedApp(t, packages...)
			admin, _ := seedAdminAndToken(t, client)
			client.WithoutRedirects().Get("/cp/forms").AssertStatus(302)

			cp := client.ActingAs(&admin).WithoutRedirects()
			body := cp.Get("/cp/forms/contact").AssertOK().AssertSee("Form list for Super Admin").Body
			if !regexp.MustCompile(`href="/cp/forms" aria-current="page"`).MatchString(body) || strings.Count(body, `aria-current="page"`) != 1 {
				t.Error("the extension's item should be the only active one")
			}
			nav := body[strings.Index(body, `id="navigation"`):]
			last := -1
			for _, title := range []string{"Dashboard", "Early", "Collections", "Globals", "Blueprints", "SEO defaults", "Roles", "Forms", "Orders"} {
				at := strings.Index(nav, "</cms-icon>"+title+"</a>")
				if at <= last {
					t.Errorf("%s is missing or out of order", title)
				}
				last = at
			}

			reader := userWith(t, client, "reader", "access cp", "view forms")
			as := client.ActingAs(&reader).WithoutRedirects()
			as.Get("/cp/forms").AssertOK()
			as.Post("/cp/forms/clear", url.Values{}).AssertStatus(403)
			outsider := userWith(t, client, "outsider", "access cp")
			as = client.ActingAs(&outsider).WithoutRedirects()
			as.Get("/cp/forms").AssertStatus(403)
			as.Get("/cp/forms/contact").AssertStatus(403)
			as.Get("/cp/formsets").AssertOK().AssertDontSee(`href="/cp/forms"`)
			visitor := userWith(t, client, "visitor")
			client.ActingAs(&visitor).WithoutRedirects().Get("/cp/orders").AssertStatus(404)
			client.ActingAs(&visitor).WithoutRedirects().Get("/cp/formsets").AssertStatus(403)
		})
	}
}

func TestSidebarPermissionsGuardPages(t *testing.T) {
	client := newTestApp(t, nil)
	admin, _ := seedAdminAndToken(t, client)
	limited := userWith(t, client, "limited", "access cp")
	as := client.ActingAs(&limited).WithoutRedirects()
	for _, path := range []string{"/cp/seo", "/cp/redirects", "/cp/blueprints", "/cp/blueprints?kind=fieldset", "/cp/users", "/cp/roles"} {
		as.Get(path).AssertStatus(403)
	}
	as.Get("/cp").AssertOK().AssertDontSee("<h2>Tools</h2>").AssertDontSee("<h2>Fields</h2>")
	as.Get("/cp/assets").AssertOK()

	body := client.ActingAs(&admin).Get("/cp/blueprints?kind=fieldset").AssertOK().Body
	if !strings.Contains(body, `href="/cp/blueprints?kind=fieldset" aria-current="page"`) || strings.Count(body, `aria-current="page"`) != 1 {
		t.Error("only Fieldsets should be active")
	}
}

func TestRolesAndUsersCannotEscalate(t *testing.T) {
	client := extendedApp(t, gocms.New(), forms{})
	admin, _ := seedAdminAndToken(t, client)
	ctx := client.Context()
	role := func(handle string) models.Role {
		t.Helper()
		found, err := model.Query[models.Role]().WhereEq("handle", handle).First(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return found
	}
	as := client.ActingAs(&admin).WithoutRedirects()
	as.Post("/cp/roles", url.Values{"title": {"Writer"}, "permissions[]": {"access cp", "view forms"}}).AssertStatus(302)
	as.Get("/cp/roles/writer").AssertOK().AssertSee("View submissions").AssertSee("Upload files and create folders")
	if got := strings.Join(role("writer").Permissions.V, ","); got != "access cp,view forms" {
		t.Errorf("writer has %q", got)
	}

	manager := userWith(t, client, "manager", "access cp", "view users", "create users", "edit users", "delete users", "edit roles", "edit groups")
	writer := userWith(t, client, "author", "access cp", "edit entries")
	as = client.ActingAs(&manager).WithoutRedirects()

	// Refused in the control panel: nothing changes.
	as.Post("/cp/roles", url.Values{"title": {"Sneaky"}, "permissions[]": {"*"}})
	as.Post("/cp/roles/manager", url.Values{"title": {"manager"}, "permissions[]": {"access cp", "super"}})
	as.Post("/cp/users", url.Values{"name": {"Evil"}, "email": {"evil@example.com"}, "password": {"longenough"}, "super": {"true"}})
	as.Post("/cp/users", url.Values{"name": {"Evil"}, "email": {"evil@example.com"}, "password": {"longenough"}, "roles[]": {"author"}})
	as.Post("/cp/users/"+manager.ID, url.Values{"name": {"manager"}, "roles[]": {"manager", "author"}})
	as.Post("/cp/users/"+admin.ID, url.Values{"name": {"Hacked"}})
	// And in the API.
	_, token, err := models.CreateToken(ctx, &manager, "cms_", "t")
	if err != nil {
		t.Fatal(err)
	}
	api := client.WithToken(token)
	yes := true
	api.PostJSON("/api/cms/roles", map[string]any{"title": "Sneaky", "permissions": []string{"super"}}).AssertStatus(403)
	api.PutJSON("/api/cms/roles/manager", map[string]any{"permissions": []string{"*"}}).AssertStatus(403)
	api.PostJSON("/api/cms/groups", map[string]any{"title": "G", "roles": []string{"author"}}).AssertStatus(403)
	api.PostJSON("/api/cms/users", map[string]any{"name": "Evil", "email": "evil@example.com", "password": "longenough", "super": &yes}).AssertStatus(403)
	api.PutJSON("/api/cms/users/"+manager.ID, map[string]any{"super": &yes}).AssertStatus(403)
	api.PutJSON("/api/cms/users/"+admin.ID, map[string]any{"password": "longenough"}).AssertStatus(403)
	api.PutJSON("/api/cms/users/"+writer.ID, map[string]any{"password": "longenough"}).AssertStatus(403)
	api.Delete("/api/cms/users/" + admin.ID).AssertStatus(403)

	if n, _ := model.Query[models.User]().WhereEq("email", "evil@example.com").Count(ctx); n != 0 {
		t.Error("an account was created")
	}
	if n, _ := model.Query[models.Role]().WhereEq("handle", "sneaky").Count(ctx); n != 0 {
		t.Error("a role was created")
	}
	if len(role("manager").Permissions.V) != 7 {
		t.Error("the manager role was changed")
	}
	for id, want := range map[string]string{manager.ID: "manager", admin.ID: ""} {
		user, err := model.Find[models.User](ctx, id)
		if err != nil || strings.Join(user.Roles.V, ",") != want || user.Name == "Hacked" {
			t.Errorf("user %s changed: %v %v", user.Name, user.Roles.V, err)
		}
	}

	// What the manager holds can be given.
	as.Post("/cp/roles", url.Values{"title": {"Viewer"}, "permissions[]": {"access cp", "view users"}}).AssertStatus(302)
	as.Post("/cp/users", url.Values{"name": {"Ok"}, "email": {"ok@example.com"}, "password": {"longenough"}, "roles[]": {"viewer"}}).AssertStatus(302)
	ok, err := model.Query[models.User]().WhereEq("email", "ok@example.com").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// Deleting a role takes it from its users.
	as.Post("/cp/roles/viewer/delete", url.Values{}).AssertStatus(302)
	if ok, err = model.Find[models.User](ctx, ok.ID); err != nil || len(ok.Roles.V) != 0 {
		t.Errorf("roles after delete: %v %v", ok.Roles.V, err)
	}
	client.ActingAs(&admin).WithoutRedirects().Post("/cp/users/"+admin.ID, url.Values{"name": {"Super Admin"}})
	if admin, err = model.Find[models.User](ctx, admin.ID); err != nil || !admin.Super {
		t.Error("an administrator removed their own access")
	}
}

// Every permission a route asks for must be on the role screen.
func TestRoutePermissionsAreRegistered(t *testing.T) {
	permissions := map[string]bool{}
	client := newTestApp(t, nil)
	for _, group := range panel.From(client.Context()).PermissionGroups() {
		for _, permission := range group.Permissions {
			permissions[permission.Handle] = true
		}
	}
	for _, file := range []string{"handlers/cp/routes.go", "handlers/api/routes.go"} {
		source, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range regexp.MustCompile(`Permission: "([^"]+)"`).FindAllStringSubmatch(string(source), -1) {
			if !permissions[m[1]] {
				t.Errorf("%s uses %q, which roles can't grant", file, m[1])
			}
		}
	}
}

func TestPanelPrefetchPreservesFlash(t *testing.T) {
	client := extendedApp(t, gocms.New(), forms{})
	admin, _ := seedAdminAndToken(t, client)
	cp := client.ActingAs(&admin).WithoutRedirects()
	prefetch := cp.WithHeader("Purpose", "prefetch")
	prefetch.Get("/cp/collections").AssertOK()
	cp.Post("/cp/forms/clear", url.Values{}).AssertStatus(302)
	prefetch.Get("/cp/collections").AssertStatus(204)
	cp.Get("/cp/forms").AssertOK().AssertSee("Cleared")
	cp.Get("/cp/forms").AssertOK().AssertDontSee("Cleared")
}
