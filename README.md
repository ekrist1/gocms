# GoCMS (`github.com/ekrist1/gocms`)

GoCMS is a database-driven content management package for Laravel Go and Laravel Cloud. It supports selected Statamic data formats and publishing workflows. Test imports and custom fieldtypes on a copy of your site before migrating.

## Features

- **SQL storage** for collections, entries, trees, taxonomies, terms, globals, blueprints, fieldsets, assets and users. The package includes a REST API and a `cms:import-statamic` command.
- **Visual form builder** for tabs, sections, field widths, validation, select options and reusable fieldsets.
- **Extensions** are ordinary Laravel Go packages that add pages, sidebar items and permissions to the control panel, react to events, and check entries before they are saved. See [Extending](docs/extending.md).
- **Asset library** with containers, folders, drag and drop, focal points and references that follow moved files.
- **Rich text and inline sets** using Tiptap and ProseMirror, with a `/` menu, image drop and paste, and tables. The Go renderer supports common Bard nodes and marks, plus callout, quote, code, image and CTA sets. Host applications can supply additional set renderers.
- **Live preview** renders the unsaved entry with the frontend template in a sandboxed frame. Scripts inside the preview are disabled.
- **S3 & Laravel Cloud Object Storage Assets**: Built directly on `go.laravel.com/storage` (no AWS SDK boilerplate), supporting direct uploads, image dimension extraction, presigned S3 upload URLs, and `cms:sync-assets`.
- **Users, Roles, Groups & Personal Access Tokens**: A sign-in of their own, built on `go.laravel.com/auth`, with two-factor authentication, Bearer tokens and Statamic permission strings. Your application's users stay its own.
- **SEO & Redirects**: Cascading Entry/Term -> Collection/Taxonomy -> Site SEO metadata injected via `go.laravel.com/head`, dynamic `/sitemap.xml` & `/robots.txt`, plus exact/wildcard/regex redirects (301/302/307/308/410) with hit tracking.
- **Go `html/template` Frontend + Tailwind CSS + Alpine.js + Optional UI-SDK**: Toggle [UI-SDK Web Components](https://ui-sdk.dev/docs/web-components) on or off via `CMS_UI_SDK=true|false`. Override any package view in `resources/views/vendor/cms/`.

## Installation in Laravel Go

```shell
go get github.com/ekrist1/gocms
```

Register the package in your application's `bootstrap/app.go`:

```go
package bootstrap

import (
	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"

	"github.com/ekrist1/gocms"
)

func Options() laravel.Options {
	return laravel.Options{
		Drivers: []db.Driver{postgres.Driver},
		Packages: []laravel.Package{
			gocms.New(func(cfg *gocms.Config) {
				cfg.SiteName = "My Site"
				cfg.UISDK = true // optional UI-SDK web components
			}),
		},
	}
}
```

Run migrations and seed or create your first super admin:

```shell
laravel migrate
laravel cms:doctor
laravel cms:reindex
laravel cms:make-user --name="Admin" --email="admin@example.com" --password="secretpassword" --super
# Or import an existing Statamic site directly into the database:
laravel cms:import-statamic --path=/path/to/statamic-site
```

## Running the Example App

```shell
cd example
cp .env.example .env
mkdir -p storage
go run . migrate
go run . cms:seed-demo
go run . serve
```

Then visit:
- Frontend: `http://localhost:8000/`
- Control Panel: `http://localhost:8000/cp` (`admin@example.com` / `password`)
- The [REST API](docs/rest-api.md) requires a token by default. Enable public delivery explicitly and choose visible fields in each blueprint.
- Sitemap: `http://localhost:8000/sitemap.xml`

## Documentation

The full guide is in [`docs/`](docs/README.md):

| | |
| --- | --- |
| Get started | [Installation](docs/installation.md) · [Configuration](docs/configuration.md) · [Best practices](docs/best-practices.md) |
| Content | [Modelling](docs/content-modelling.md) · [Editor](docs/editor.md) · [Assets](docs/assets.md) · [SEO and redirects](docs/seo-and-redirects.md) |
| Build | [Search](docs/search.md) · [Templates](docs/templates.md) · [REST API](docs/rest-api.md) · [Users and permissions](docs/users-and-permissions.md) · [Extending](docs/extending.md) |
| Run | [Importing from Statamic](docs/importing-from-statamic.md) · [Deployment and upgrades](docs/deployment.md) |
