// Package forms is an example of a GoCMS extension. It adds a contact form to
// the site, and a page with its submissions to the Control Panel.
package forms

import (
	"context"
	"embed"
	"io/fs"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/middleware"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/schema"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms"
	"github.com/ekrist1/gocms/panel"
)

//go:embed views
var views embed.FS

// Submission is a message sent with the contact form.
type Submission struct {
	model.Model

	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	Message   string    `json:"message"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (Submission) TableName() string { return "form_submissions" }

// Forms is the package. Install it in laravel.Options.Packages.
type Forms struct{}

func New() Forms { return Forms{} }

func (Forms) Register(app *laravel.Registrar) error {
	files, err := fs.Sub(views, "views")
	if err != nil {
		return err
	}
	app.Views("forms", files)
	app.Migrations(db.Migration{Name: "2027_01_01_000001_create_form_submissions", Run: createTable})

	// The public form
	app.Web(func(r *routing.Router, _ *config.Config) {
		r.Get("/contact", showForm).Name("forms.contact")
		r.Post("/contact", submit).Middleware(middleware.ThrottlePerMinute(5)).Name("forms.submit")
	})

	// The Control Panel
	panel.For(app).
		Permissions("Forms",
			panel.Permission{Handle: "view forms", Label: "View submissions"},
			panel.Permission{Handle: "delete forms", Label: "Delete submissions"}).
		Nav(panel.Tools, panel.Item{Title: "Forms", Icon: "Inbox", Path: "/forms", Permission: "view forms"}).
		Routes(func(r *routing.Router) {
			r.Get("/forms", index).Name("forms.index")
			r.Post("/forms/{submission}/delete", destroy).Middleware(panel.Require("delete forms")).Name("forms.delete")
		})
	return nil
}

func createTable(ctx context.Context) error {
	return schema.Create(ctx, "form_submissions", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.String("email")
		table.Text("message")
		table.Timestamps()
	})
}

type contact struct {
	Name    string `json:"name"`
	Email   string `json:"email"`
	Message string `json:"message"`
}

func (f *contact) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255)),
		rule.Field(&f.Message, rule.Required, rule.Max(5000)),
	)
}

func showForm(r *web.Request) *web.Response {
	sent, _ := r.Session().Value[bool]("forms_sent")
	return web.View("forms::contact", map[string]any{
		"SiteName": gocms.From(r).Config().SiteName, "UISDK": false, "Sent": sent,
	})
}

func submit(r *web.Request) *web.Response {
	form, err := r.Validate[contact]()
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Create(r, &Submission{Name: form.Name, Email: form.Email, Message: form.Message}); err != nil {
		return web.Fail(err)
	}
	r.Session().Flash("forms_sent", true)
	return web.Redirect("/contact")
}

type indexPage struct {
	panel.Page
	Submissions []Submission
}

func index(r *web.Request) *web.Response {
	rows, err := model.Query[Submission]().OrderByDesc("id").Limit(200).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	return web.View("forms::index", indexPage{panel.NewPage(r, "Forms"), rows})
}

func destroy(r *web.Request) *web.Response {
	row, err := model.FromRoute[Submission](r)
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &row); err != nil {
		return web.Fail(err)
	}
	panel.Flash(r, "Submission deleted.")
	return panel.Redirect(r, "/forms")
}
