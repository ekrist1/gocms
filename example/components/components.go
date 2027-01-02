// Package components is an example of UI-SDK's web components on a GoCMS site.
// Editors add questions, tabs and images to rich text as sets, whose HTML is in
// resources/views/sets. The page also has a form with UI-SDK's controls.
package components

import (
	"embed"
	"io/fs"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms"
)

//go:embed views
var views embed.FS

// Template shows an entry with the form below it.
var Template = gocms.View{Name: "components::page", Label: "UI-SDK examples"}

// Components is the package. Install it in laravel.Options.Packages.
type Components struct{}

func New() Components { return Components{} }

func (Components) Register(app *laravel.Registrar) error {
	files, err := fs.Sub(views, "views")
	if err != nil {
		return err
	}
	app.Views("components", files)
	app.Seeders(laravel.Seeder{Name: "components:demo", Run: seed})
	app.Web(func(r *routing.Router, _ *config.Config) {
		r.Post("/examples/feedback", feedback).Name("components.feedback")
	})
	return nil
}

// answers is what the form sends. UI-SDK's controls have a name, and are sent
// like a browser's own.
type answers struct {
	Topic string `json:"topic"`
	Score int    `json:"score"`
}

func (f *answers) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Topic, rule.Required, rule.In("Content", "Design", "Something else")),
		rule.Field(&f.Score, rule.Required, rule.Between(1, 5)),
	)
}

func feedback(r *web.Request) *web.Response {
	form, err := r.Validate[answers]()
	if err != nil {
		return web.Fail(err)
	}
	cfg := gocms.From(r).Config()
	return web.View("components::thanks", map[string]any{
		"SiteName": cfg.SiteName, "UISDK": false, "Title": "Thank you", "Topic": form.Topic, "Score": form.Score,
	})
}
