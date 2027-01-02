// Package members is an example of a member area. The members are users of the
// application, in a table of their own, and can be in groups. GoCMS only asks
// [Rule] and [Groups] who may see something.
package members

import (
	"context"
	"embed"
	"io/fs"
	"strconv"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/middleware"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/schema"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms"
	cms "github.com/ekrist1/gocms/models"
	"github.com/ekrist1/gocms/panel"
)

//go:embed views
var views embed.FS

// Member is someone with an account on the site. Members can't use the Control
// Panel, whose users are GoCMS's own.
type Member struct {
	model.Model

	ID            int64     `json:"id"`
	Name          string    `json:"name"`
	Email         string    `json:"email"`
	Password      string    `json:"-"`
	RememberToken *string   `json:"-"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

func (Member) TableName() string        { return "members" }
func (m Member) AuthIdentifier() string { return strconv.FormatInt(m.ID, 10) }
func (m Member) AuthPassword() string   { return m.Password }
func (m Member) AuthRememberToken() string {
	if m.RememberToken == nil {
		return ""
	}
	return *m.RememberToken
}

// Rule is the access rule. People choose it in the Control Panel for
// collections, entries and asset containers.
func Rule() gocms.AccessRule {
	return gocms.AccessRule{
		Handle: "members",
		Title:  "Members only",
		Allow: func(ctx context.Context) (bool, error) {
			return auth.User[Member](ctx) != nil, nil
		},
		// To the page named "login", and back after signing in.
		Denied:     func(*web.Request, cms.Entry) *web.Response { return web.Fail(auth.ErrUnauthenticated) },
		DeniedFile: func(*web.Request) *web.Response { return web.Fail(auth.ErrUnauthenticated) },
	}
}

// Template shows an entry with its downloads.
var Template = gocms.View{Name: "members::entry", Label: "Member page"}

// Members is the package. Install it in laravel.Options.Packages.
type Members struct{}

func New() Members { return Members{} }

func (Members) Register(app *laravel.Registrar) error {
	files, err := fs.Sub(views, "views")
	if err != nil {
		return err
	}
	app.Views("members", files)
	app.Migrations(
		db.Migration{Name: "2027_01_02_000001_create_members", Run: createTable},
		db.Migration{Name: "2027_01_02_000002_create_member_groups", Run: createGroups},
	)
	addToPanel(panel.For(app))
	app.Seeders(laravel.Seeder{Name: "members:demo", Run: seed})
	app.Middleware(func(m *laravel.Middleware) { m.Web.Append(auth.Session[Member]{}) })
	app.Web(func(r *routing.Router, _ *config.Config) {
		r.Get("/members", index).Name("home")
		r.Middleware(auth.RedirectIfAuthenticated{}).Group(func(r *routing.Router) {
			r.Get("/login", page("members::login", "Sign in")).Name("login")
			r.Post("/login", login)
			r.Get("/register", page("members::register", "Become a member")).Name("members.register")
			r.Post("/register", register).Middleware(middleware.ThrottlePerMinute(5))
		})
		r.Post("/logout", logout).Name("members.logout")
	})
	return nil
}

func createTable(ctx context.Context) error {
	return schema.Create(ctx, "members", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.String("email").Unique()
		table.String("password")
		table.RememberToken()
		table.Timestamps()
	})
}

func render(r *web.Request, view, title string) *web.Response {
	return web.View(view, map[string]any{
		"SiteName": gocms.From(r).Config().SiteName, "UISDK": false, "Title": title, "Member": auth.User[Member](r),
	})
}

func page(view, title string) func(*web.Request) *web.Response {
	return func(r *web.Request) *web.Response { return render(r, view, title) }
}

func index(r *web.Request) *web.Response { return render(r, "members::index", "Members") }

type credentials struct {
	Email    string `json:"email" transform:"lowercase"`
	Password string `json:"password"`
	Remember bool   `json:"remember"`
}

func (f *credentials) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Required, rule.Email),
		rule.Field(&f.Password, rule.Required),
	)
}

func login(r *web.Request) *web.Response {
	form, err := r.Validate[credentials]()
	if err != nil {
		return web.Fail(err)
	}
	if err := auth.Attempt(r, form.Email, form.Password, form.Remember); err != nil {
		return web.Fail(err)
	}
	return auth.RedirectIntended("/members")
}

type registration struct {
	Name     string `json:"name"`
	Email    string `json:"email" transform:"lowercase"`
	Password string `json:"password"`
}

func (f *registration) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255), model.Unique[Member]()),
		rule.Field(&f.Password, rule.Required, rule.Min(8), hash.Password),
	)
}

func register(r *web.Request) *web.Response {
	form, err := r.Validate[registration]()
	if err != nil {
		return web.Fail(err)
	}
	password, err := hash.Make(r, form.Password)
	if err != nil {
		return web.Fail(err)
	}
	member := Member{Name: form.Name, Email: form.Email, Password: password}
	if err := model.Create(r, &member); err != nil {
		return web.Fail(err)
	}
	if err := auth.Login(r, &member, false); err != nil {
		return web.Fail(err)
	}
	return auth.RedirectIntended("/members")
}

func logout(r *web.Request) *web.Response {
	if err := auth.Logout(r); err != nil {
		return web.Fail(err)
	}
	return web.Redirect("/members")
}
