# Installation

You need Go 1.27 or later and a Laravel Go 0.7 application with a SQLite or PostgreSQL database. Node is only needed to [change the editor](extending.md#working-on-the-package).

## Add GoCMS to an application

```shell
go get github.com/ekrist1/gocms
```

Register the package in `bootstrap/app.go`:

```go
import (
	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"

	"github.com/ekrist1/gocms"
)

func Options() laravel.Options {
	return laravel.Options{
		Drivers:  []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{gocms.New()},
	}
}
```

For local work, store assets on the public disk. The default is `s3`. In `.env`:

```ini
CMS_ASSET_DISK=public
SESSION_DRIVER=file
```

Create the tables and the first administrator, then start the application:

```shell
go run . migrate
go run . cms:make-user --name="Admin" --email="you@example.com" --password="a-long-password"
go run . serve
```

`cms:make-user` creates a super administrator unless you add `--super=false`. Sign in at `/cp`.

> The control panel and the REST API have a sign-in and tokens of their own, for GoCMS's own users. Your application can use Laravel Go's authentication for its users as usual.

GoCMS answers any URL that your own routes don't, so its pages can live beside the rest of your application. Turn that off with `CMS_FRONTEND_ENABLED=false` if you only want the control panel or API.

## Run the example site

```shell
cd example
cp .env.example .env
go run . migrate
go run . cms:seed-demo
go run . db:seed members:demo
go run . db:seed components:demo
go run . serve
```

| Page | Address |
| --- | --- |
| Site | `http://localhost:8000/` |
| Control panel | `http://localhost:8000/cp` (`admin@example.com` / `password`) |
| REST API | `http://localhost:8000/api/cms/collections` |
| UI-SDK components | `http://localhost:8000/examples/ui-components` |
| Member area | `http://localhost:8000/members` (`member@example.com` / `password`). Manage members and groups in the control panel |

The demo accounts and the `APP_KEY` in `.env.example` are public. Never use either on a real site.

## First steps

1. Open **Collections** and create one, such as *News*.
2. Open **Blueprints** and add the fields its entries need.
3. Create an entry. Use **Live preview** to see it in your template.
4. [Write a template](templates.md) for the collection.
