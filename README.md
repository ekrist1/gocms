# GoCMS (`github.com/ekrist1/gocms`)

GoCMS is a database-driven content management package for Laravel Go and Laravel Cloud. It supports selected Statamic data formats and publishing workflows. Test imports and custom fieldtypes on a copy of your site before migrating.

## Features

- **SQL storage** for collections, entries, trees, taxonomies, terms, globals, blueprints, fieldsets, assets and users. The package includes a REST API and a `cms:import-statamic` command.
- **Visual form builder** for tabs, sections, field widths, validation, select options and reusable fieldsets.
- **Rich text and inline sets** using Tiptap and ProseMirror. The Go renderer supports common Bard nodes and marks, plus callout, quote, code, image and CTA sets. Host applications can supply additional set renderers.
- **Live preview** renders the unsaved entry with the frontend template in a sandboxed frame. Scripts inside the preview are disabled.
- **S3 & Laravel Cloud Object Storage Assets**: Built directly on `go.laravel.com/storage` (no AWS SDK boilerplate), supporting direct uploads, image dimension extraction, presigned S3 upload URLs, and `cms:sync-assets`.
- **Users, Roles, Groups & Personal Access Tokens**: Integrated with `go.laravel.com/auth` (`auth.Session[models.User]{}` + Bearer tokens + Statamic permission strings).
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
- REST API: `http://localhost:8000/api/cms/collections`
- Sitemap: `http://localhost:8000/sitemap.xml`

## Editing content

1. Open **Blueprints**. Collections without a stored blueprint show their built-in form. Save that form to customize it in SQL. For another entry type, create a blueprint with the same namespace, such as `collections.blog`, and a unique handle.
2. Add fields to a section or link a reusable group created under **Fieldsets**. Choose **Apply** to stage field edits, then **Save changes** to save the blueprint. Give imports distinct prefixes when reusing them. Validation rules include `required`, `email`, `url`, `integer`, `numeric`, `min`, `max` and `in`. Separate rules with a pipe, as in `required|max:120`.
3. Open the collection and choose a blueprint when creating an entry. The publishing sidebar controls slug, publication date and published state. The default frontend displays title, excerpt and content. Use a custom Go template to display additional fields.
4. In rich text, use **Image** to pick an image from the 100 most recently updated assets or enter a URL. **+ Set** inserts structured content. **Live preview** refreshes while you type. Save with Ctrl/⌘ S. Jump between pages with Ctrl/⌘ K.

### Routes, revisions and themes

Open a collection and choose **Configure**. Editing its route rebuilds existing entry URLs for the affected site. Use a local pattern like `/news/{year}/{slug}` or `/catalog/{category}/{slug}`. Scalar entry fields and single or double braces are supported. Full Antlers expressions are outside the route parser. Clearing the route removes public URLs. Add redirects separately when moving existing pages.

Enable **Revisions** per collection. On an existing entry, **Save working copy** (Ctrl/⌘ S) saves a separate version without changing the current entry. **Publish changes** applies the form to the live page. Unchecking Published and saving as a draft takes it offline. Use **Revision history → Load version** to bring an older snapshot into the editor. Preview and save to apply it. Loading a version keeps the current publication switch. API saves also record versions. Turning revisions off keeps history, while deleting an entry deletes its versions.

The sidebar theme selector follows the system by default. A light or dark choice is remembered in the browser and shared by the bundled login, control panel, preview and frontend templates.

### Access and upgrades

Run `go run . migrate` from the example directory or `laravel migrate` in your host application to install the entry revisions table. The local demo uses `SESSION_DRIVER=file` so the browser holds a session identifier. Changing drivers requires signing in again. Use a shared session store for multiple application instances.

Control panel writes now check action permissions in addition to `access cp`. Review existing roles before upgrading. For example, editing blueprints and fieldsets requires `configure blueprints`. Preview requires `create entries` or `edit entries` according to the entry. The Users page requires `view users`. See `handlers/cp/routes.go` for the full list. Rebuild and restart the host app to pick up embedded assets. Update any overridden CP templates alongside them.

### Compatibility limits

Grid, Replicator, Group, Array and Table fields use JSON editing. The visual builder targets flat fieldsets and entry forms. Terms and globals have separate editors. Unsupported rich text nodes may require source mode. Custom attributes outside the editor schema may be lost when visually editing imported documents. Collaborative editing, conditional fields and a visual navigation tree remain outside this release. Check public API, helper and sitemap visibility separately before relying on scheduling for embargoed content.

### Building the editor

The Go package embeds the compiled assets. Node is only needed for development. With Node 24 or later, run the following after changing the editor or Tailwind classes in the views.

```shell
cd editor
npm ci
npm run build
npm test
cd ..
go test ./...
```

## REST API Overview (`/api/cms`)

| Resource | Endpoints |
| --- | --- |
| Collections & Entries | `GET/POST /collections`, `GET/PUT/DELETE /collections/{handle}`, `GET/POST /collections/{handle}/entries`, `GET/PUT/PATCH/DELETE /collections/{handle}/entries/{id}`, `GET/PUT /collections/{handle}/tree` |
| Taxonomies & Terms | `GET/POST /taxonomies`, `GET/PUT/DELETE /taxonomies/{handle}`, `GET/POST /taxonomies/{handle}/terms`, `GET/PUT/PATCH/DELETE /taxonomies/{handle}/terms/{slug}` |
| Globals | `GET/POST /globals`, `GET/PUT/PATCH/DELETE /globals/{handle}` |
| Blueprints & Fieldsets | `GET/POST /blueprints`, `GET/PUT/DELETE /blueprints/{id}`, `GET/POST /fieldsets`, `GET/PUT/DELETE /fieldsets/{handle}` |
| Assets (S3) | `GET/POST /assets/containers`, `GET/POST /assets/{container}`, `POST /assets/{container}/presign`, `POST /assets/{container}/sync`, `GET/PUT/DELETE /assets/{container}/{path...}` |
| Users, Roles, Groups & Tokens | `GET /me`, `POST /tokens`, `GET/POST /users`, `GET/PUT/PATCH/DELETE /users/{id}`, `GET/POST /roles`, `GET/POST /groups` |
| SEO & Redirects | `GET /seo`, `GET/PUT /seo/{handle}`, `GET/POST /redirects`, `GET/PUT/DELETE /redirects/{id}` |

Query filtering, sorting, pagination, and field selection:
`GET /api/cms/collections/blog/entries?filter[title:contains]=Laravel&sort=-date&limit=10&fields=title,slug,uri`

## Deploying to Laravel Cloud

1. Attach a PostgreSQL database (`DATABASE_URL` is auto-injected).
2. Attach a **Laravel Cloud Object Storage** bucket named `s3` (or set `CMS_ASSET_DISK` to your bucket's disk name).
3. Add `migrate --force` to your Laravel Cloud deploy commands.
