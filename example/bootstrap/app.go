package bootstrap

import (
	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"

	"github.com/ekrist1/gocms"
	"github.com/ekrist1/gocms/images"

	"example/components"
	"example/forms"
	"example/members"
	"example/rating"
	"example/resources"
)

func Options() laravel.Options {
	return laravel.Options{
		// Supports SQLite locally and PostgreSQL on Laravel Cloud out of the box.
		Drivers: []db.Driver{
			sqlite.Driver,
			postgres.Driver,
		},
		// The application's own views, such as those of its rich text sets.
		Views: resources.Views(),
		Packages: []laravel.Package{
			gocms.New(func(cfg *gocms.Config) {
				cfg.SiteName = "GoCMS Demo"
				cfg.Access = gocms.AccessRules{members.Rule()}
				cfg.AccessGroups = members.Groups()
				cfg.Templates = []gocms.View{members.Template, components.Template}
				cfg.Images = images.Presets{"slide": {Width: 1200, Height: 675, Fit: images.Crop}}
			}),
			// Examples of extensions. See docs/extending.md.
			siteSearch{},
			forms.New(),
			rating.New(),
			members.New(),
			components.New(),
		},
		Routes: laravel.Routes{
			Health: "/up",
		},
	}
}
