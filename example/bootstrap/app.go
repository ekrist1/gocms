package bootstrap

import (
	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"

	"github.com/ekrist1/gocms"
)

func Options() laravel.Options {
	return laravel.Options{
		// Supports SQLite locally and PostgreSQL on Laravel Cloud out of the box.
		Drivers: []db.Driver{
			sqlite.Driver,
			postgres.Driver,
		},
		Packages: []laravel.Package{
			gocms.New(func(cfg *gocms.Config) {
				cfg.SiteName = "GoCMS Demo"
			}),
		},
		Routes: laravel.Routes{
			Health: "/up",
		},
	}
}
