# GoCMS with Inertia and React

GoCMS is an ordinary Laravel Go package, so your application can have its own routes, models, users and React pages beside it. This guide puts content from GoCMS on Inertia pages, and joins the two into one site.

It starts from a new application, made with `laravel new`, where GoCMS is [installed](installation.md) and has the demo content from `cms:seed-demo`. Such an application has React, TypeScript, Tailwind CSS and Inertia already. See Laravel Go's own [Inertia guide](https://laravel.com/go/docs/inertia) for what Inertia can do.

## Choose who shows a page

| | GoCMS's pages | Inertia pages |
| --- | --- | --- |
| Made with | Go templates | React components |
| Good for | Pages that editors make: articles, landing pages, anything mostly text | Pages people work in: dashboards, search, checkout, forms |
| A new page needs | Nothing. Editors add an entry | A route and a component |
| HTML for search engines | Always | With [server-side rendering](#search-engines) |
| Live preview in the control panel | Yes | No. It shows the [Go template](#know-the-limits) |

Most sites do well with both. You can combine them in three ways:

1. **Side by side:** GoCMS shows its pages, and React shows yours. Only [links](#link-between-them) need attention.
2. **Content on React pages:** your handler [reads entries](#show-entries-on-a-react-page) and passes them as props.
3. **React on GoCMS pages:** a Go template has a [component](#put-react-on-a-gocms-page) in it, such as a calculator.

## Who answers an address

Your own routes come first. GoCMS answers what they don't, and then your `Error` page shows what nobody has:

| Address | Answered by |
| --- | --- |
| `/dashboard`, in your `routes/web.go` | Your handler |
| `/cp` | The control panel |
| `/about`, an entry in GoCMS | GoCMS |
| `/nothing-here` | Your `Error.tsx`, with status 404 |

- **The front page:** a new application has a route for `/`. Remove it from `routes/web.go`, and its test in `tests/feature/welcome_test.go`, if the front page is an entry.
- **The fallback** at the end of `routes/web.go` can stay. GoCMS's is used before it.
- **Same address twice:** if `/blog/{slug}` is a route of yours and also a collection's route, yours is used. That is how you [show entries with React](#show-entries-on-a-react-page) and keep their addresses.

## Link between them

Inertia's `<Link>` expects an Inertia page. GoCMS's pages are ordinary HTML, which Inertia would show in a dialog on top of the page. You may not know which is which, because editors decide what a menu links to. So let the server tell Inertia to load GoCMS's pages in full. In `middleware/gocms.go`:

```go
// Package middleware holds the application's own middleware.
package middleware

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"
)

// GoCMSPages loads GoCMS's pages in full when a React page links to them,
// because they are ordinary HTML and not Inertia pages.
func GoCMSPages(r *web.Request, next web.Next) *web.Response {
	if r.Method == "GET" && r.Header.Get("X-Inertia") != "" && r.RouteIs("cms.*") {
		return inertia.Location(r.URL.RequestURI())
	}
	return next(r)
}
```

Add it after Inertia's middleware in `bootstrap/app.go`:

```go
m.Web.Append(inertia.Middleware{
	Share:     share,
	ErrorPage: "Error",
})
m.Web.Append(web.MiddlewareFunc(middleware.GoCMSPages))
```

`<Link>` now works for every address on your site. The browser's tools show status 409 when it leads to GoCMS, which is how Inertia asks for a full load. Ordinary `<a>` links always work, also those in rich text.

## Show entries on a React page

This shows the `blog` collection with React, at the same addresses as before. Keep the code that knows GoCMS in one package, such as `site/posts.go`:

```go
package site

import (
	"context"
	"html/template"
	"time"

	"go.laravel.com/model"
	"go.laravel.com/view"

	"github.com/ekrist1/gocms/assets"
	"github.com/ekrist1/gocms/content"
	"github.com/ekrist1/gocms/models"
	"github.com/ekrist1/gocms/sites"
)

// Post is what the browser gets. It has only what the pages show.
type Post struct {
	Title   string     `json:"title"`
	URL     string     `json:"url"`
	Excerpt string     `json:"excerpt"`
	Photo   string     `json:"photo"`
	Date    *time.Time `json:"date"`
}

// Posts starts a query for the posts that everyone may see.
func Posts(ctx context.Context) (*model.Builder[models.Entry], error) {
	q, err := content.Entries(ctx, sites.Current(ctx, "default"))
	if err != nil {
		return nil, err
	}
	return q.WhereEq("collection", "blog").OrderByDesc("date"), nil
}

func NewPost(ctx context.Context, e models.Entry) Post {
	p := Post{Title: e.Title(), Excerpt: e.StringField("excerpt"), Date: e.Date}
	if e.URI != nil {
		p.URL = *e.URI
	}
	if photo := e.StringField("photo"); photo != "" {
		p.Photo = assets.ResolveRef(ctx, photo)
	}
	return p
}

// Body renders the post's rich text with resources/views/posts/body.html.
func Body(ctx context.Context, e models.Entry) (template.HTML, error) {
	html, err := view.Render(ctx, "posts.body", e)
	return template.HTML(html), err
}
```

- **`content.Entries`** leaves out drafts, scheduled and expired entries, and [protected](#protected-content) ones. Don't query `models.Entry` directly for visitors, because that includes them all.
- **Send only what the page shows.** Props can be read by anyone in the browser, and an entry also holds values that aren't meant for visitors. That is why `Post` is a type of its own.
- **`"default"`** is the site's handle if you have one site.
- **`photo`** is an assets field with `max_items: 1`. `assets.ResolveRef` gives the address of the file.

### Rich text

Rich text is stored as structured data. Let GoCMS turn it into HTML with a small view, so that sets, images and links come out as on its own pages. In `resources/views/posts/body.html`:

```html
{{with cmsEntry "blog" .Slug}}{{.Fields.content}}{{end}}
```

`cmsEntry` finds the entry again and prepares its [fields](templates.md#field-values). Use the same view for anything else that is HTML, such as `{{with .Fields.photo}}{{.Picture "card"}}{{end}}` for an image in [several sizes](assets.md#image-sizes).

### The handlers

In `handlers/posts/posts.go`:

```go
package posts

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms"
	"github.com/ekrist1/gocms/models"
	"github.com/ekrist1/gocms/seo"

	"app/site"
)

func Index(r *web.Request) *web.Response {
	q, err := site.Posts(r)
	if err != nil {
		return web.Fail(err)
	}
	page, err := q.Paginate(r, r.Page(10))
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Posts/Index", inertia.Props{
		"posts": page.Map(func(e models.Entry) site.Post { return site.NewPost(r, e) }),
	})
}

func Show(r *web.Request) *web.Response {
	q, err := site.Posts(r)
	if err != nil {
		return web.Fail(err)
	}
	entry, err := q.WhereEq("slug", r.PathValue("slug")).First(r)
	if err != nil {
		return web.Fail(err) // 404 if there is none
	}
	body, err := site.Body(r, entry)
	if err != nil {
		return web.Fail(err)
	}
	seo.ApplyHead(r, seo.ResolveForEntry(r, &entry, gocms.From(r).Config().SiteName))
	return inertia.Render("Posts/Show", inertia.Props{"post": site.NewPost(r, entry), "body": body})
}
```

`seo.ApplyHead` gives the page the title, description and social tags that editors [fill in](seo-and-redirects.md). Inertia updates them as people move between pages.

Add the routes to `routes/web.go`:

```go
route.Get("/blog", posts.Index).Name("posts.index")
route.Get("/blog/{slug}", posts.Show).Name("posts.show")
```

### The components

In `resources/js/types.ts`:

```ts
export type Post = {
    title: string;
    url: string;
    excerpt: string;
    photo: string;
    date: string | null;
};
```

In `resources/js/pages/Posts/Index.tsx`:

```tsx
import { Link } from '@inertiajs/react';
import Layout from '@/components/Layout';
import type { Post } from '@/types';

type Props = { posts: { data: Post[]; next_page_url: string | null; prev_page_url: string | null } };

export default function Index({ posts }: Props) {
    return (
        <Layout>
            <h1>Blog</h1>
            {posts.data.map((post) => (
                <article key={post.url}>
                    <h2>
                        <Link href={post.url}>{post.title}</Link>
                    </h2>
                    <p>{post.excerpt}</p>
                </article>
            ))}
            {posts.prev_page_url && <Link href={posts.prev_page_url}>Newer</Link>}
            {posts.next_page_url && <Link href={posts.next_page_url}>Older</Link>}
        </Layout>
    );
}
```

In `resources/js/pages/Posts/Show.tsx`:

```tsx
import Layout from '@/components/Layout';
import type { Post } from '@/types';

type Props = { post: Post; body: string };

export default function Show({ post, body }: Props) {
    return (
        <Layout>
            <article>
                <h1>{post.title}</h1>
                {post.photo && <img src={post.photo} alt="" />}
                <div className="rich-text" dangerouslySetInnerHTML={{ __html: body }} />
            </article>
        </Layout>
    );
}
```

The `Layout` is in the [next section](#menus-and-globals-on-every-page). `dangerouslySetInnerHTML` is needed for HTML. What GoCMS makes of rich text is safe, but the HTML in your own sets is yours to check. Never use it for text that visitors send you.

### Style the text

Tailwind removes the look of headings, lists and links, and GoCMS's own stylesheet isn't on your pages. Style the text in `resources/css/app.css`:

```css
.rich-text {
    h2 {
        margin-top: 2rem;
        font-size: 1.5rem;
        font-weight: 600;
    }
    p {
        margin-top: 1rem;
    }
    a {
        text-decoration: underline;
    }
    ul {
        margin-top: 1rem;
        padding-left: 1.5rem;
        list-style: disc;
    }
}
```

The [built-in sets](extending.md#built-in-sets), such as quotes and callouts, have classes that your build doesn't know. Write [your own views](extending.md#render-your-own-sets) for those you use. Tailwind finds the classes in `resources/views`. In `resources/views/sets/quote.html`:

```html
<figure class="my-8 border-l-4 border-rose-700 pl-5">
  <blockquote>{{.Values.quote}}</blockquote>
  <figcaption>{{.Values.author}}</figcaption>
</figure>
```

## Menus and globals on every page

Share them from `bootstrap/app.go`, so that editors change the menu in one place for both kinds of page. In `site/shared.go`:

```go
package site

import (
	"context"

	"go.laravel.com/db"

	"github.com/ekrist1/gocms/content"
	"github.com/ekrist1/gocms/models"
	"github.com/ekrist1/gocms/sites"
)

type MenuItem struct {
	Title    string     `json:"title"`
	URL      string     `json:"url"`
	Children []MenuItem `json:"children"`
}

// Menu returns the items of a menu, or none if there is no such menu.
func Menu(ctx context.Context, handle string) ([]MenuItem, error) {
	current := sites.Current(ctx, "default")
	menu, err := models.FindNavigation(ctx, handle, current)
	if db.IsNotFound(err) {
		return []MenuItem{}, nil
	}
	if err != nil {
		return nil, err
	}
	items, err := models.ResolveNavigation(ctx, menu.Tree.V, current)
	return menuItems(items), err
}

func menuItems(items []models.NavItem) []MenuItem {
	out := make([]MenuItem, len(items))
	for i, item := range items {
		out[i] = MenuItem{Title: item.Title, URL: item.URL, Children: menuItems(item.Children)}
	}
	return out
}

// Tagline is a value from the global set "site".
func Tagline(ctx context.Context) (string, error) {
	globals, err := content.GlobalsBySite(ctx, sites.Current(ctx, "default"))
	tagline, _ := globals["site"].Data.V["tagline"].(string)
	return tagline, err
}
```

Add them to `share` in `bootstrap/app.go`:

```go
func share(r *web.Request) (inertia.Props, error) {
	return inertia.Props{
		"name":   config.From(r).App.Name,
		"status": r.Session().Get("status"),
		"menu": inertia.Lazy(func(ctx context.Context) ([]site.MenuItem, error) {
			return site.Menu(ctx, "main")
		}),
		"tagline": inertia.Lazy(site.Tagline),
	}, nil
}
```

`inertia.Lazy` matters here. `share` also runs for the control panel and GoCMS's pages, and without it they would all read the menu for nothing.

In `resources/js/components/Layout.tsx`:

```tsx
import { Link, usePage } from '@inertiajs/react';
import type { ReactNode } from 'react';

type MenuItem = { title: string; url: string; children: MenuItem[] };
type Shared = { menu: MenuItem[]; tagline: string };

export default function Layout({ children }: { children: ReactNode }) {
    const { props, flash } = usePage<Shared>();

    return (
        <>
            <nav aria-label="Main">
                {props.menu.map((item) =>
                    item.url.startsWith('/') ? (
                        <Link key={item.url} href={item.url}>
                            {item.title}
                        </Link>
                    ) : (
                        <a key={item.title} href={item.url || undefined}>
                            {item.title}
                        </a>
                    ),
                )}
            </nav>
            {typeof flash.toast === 'string' && <p role="status">{flash.toast}</p>}
            {children}
            <footer>{props.tagline}</footer>
        </>
    );
}
```

To give GoCMS's own pages the same look, write a [layout](templates.md#layouts) that loads your stylesheet with `{{vite "resources/css/app.css"}}`.

## Put React on a GoCMS page

A page that editors write can have a React component in it, without being an Inertia page. Make a script that fills in marked elements, `resources/js/islands.tsx`:

```tsx
import { useState } from 'react';
import { createRoot } from 'react-dom/client';

function Calculator({ price }: { price: number }) {
    const [people, setPeople] = useState(1);

    return (
        <p>
            <button type="button" onClick={() => setPeople(people + 1)}>
                Add a person
            </button>{' '}
            {people} × {price} = {people * price}
        </p>
    );
}

for (const element of document.querySelectorAll<HTMLElement>('[data-calculator]')) {
    createRoot(element).render(<Calculator price={Number(element.dataset.price)} />);
}
```

Add it to `input` in `vite.config.ts`:

```ts
input: ['resources/css/app.css', 'resources/js/app.tsx', 'resources/js/islands.tsx'],
```

Then use it in a template, such as `resources/views/pages/show.html`:

```html
{{template "cms::frontend.layout" .}}

{{define "content"}}
<h1>{{.Title}}</h1>
{{.Fields.content}}
<div data-calculator data-price="120"></div>
{{viteReactRefresh}}
{{vite "resources/js/islands.tsx"}}
{{end}}
```

The element can also be in the view of a [set](extending.md#render-your-own-sets), with values from its fields. Editors can then put the component anywhere in a text. Load the script from the template or layout, so that it's only there once.

## Protected content

[Access rules](content-access.md) ask your application who a visitor is, so the users who sign in to your React pages can read protected entries. With a rule called `members`:

```go
cfg.Access = gocms.AccessRules{{
	Handle: "members",
	Title:  "Members only",
	Allow: func(ctx context.Context) (bool, error) {
		return models.CurrentUser(ctx) != nil, nil
	},
}}
```

`content.Entries` leaves out everything that is protected. To include what the visitor may see, name the rules they pass. Here `users` is your own `app/models`:

```go
// Posts starts a query for the posts that the visitor may see.
func Posts(ctx context.Context) (*model.Builder[models.Entry], error) {
	var allowed []string
	if users.CurrentUser(ctx) != nil {
		allowed = append(allowed, "members")
	}
	q, err := models.PublicEntries(ctx, allowed...)
	if err != nil {
		return nil, err
	}
	return q.WhereEq("collection", "blog").WhereEq("site", sites.Current(ctx, "default")).OrderByDesc("date"), nil
}
```

Others get a 404 on a protected post's React page, and not the rule's `Denied` answer. If you want to send them to your sign-in page, check for it in your handler.

## Save content from a form

Anything your application does can become an entry. This lets visitors suggest a post, which editors find as a draft in the control panel:

```go
type Suggestion struct {
	Title   string `json:"title"`
	Excerpt string `json:"excerpt"`
}

func (f *Suggestion) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Title, rule.Required, rule.Max(120)),
		rule.Field(&f.Excerpt, rule.Required, rule.Max(500)),
	)
}

func Suggest(r *web.Request) *web.Response {
	form, err := r.Validate[Suggestion]()
	if err != nil {
		return web.Fail(err)
	}
	entry := models.Entry{
		Site: sites.Current(r, "default"), Collection: "blog", Blueprint: "blog",
		Slug:   str.Slug(form.Title) + "-" + strings.ToLower(str.Random(6)),
		Status: "draft",
		Data:   db.NewJSON(map[string]any{"title": form.Title, "excerpt": form.Excerpt}),
	}
	_, err = content.Save(r, &entry, content.Change{Create: true, Author: "Website"})
	if rejected, ok := errors.AsType[models.Rejection](err); ok {
		for field, messages := range rejected {
			return web.Invalid(field, messages[0])
		}
	}
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Thank you! An editor will read it.")
	return web.Back()
}
```

`content.Save` checks the entry against its blueprint and keeps a revision, as in the control panel. A refusal is a `models.Rejection`, which becomes an ordinary message on the form. It doesn't check who is asking, so do that first, and [limit](https://laravel.com/go/docs/rate-limiting) forms that are open to all. The random ending keeps two suggestions with the same title from getting the same address, which would fail.

The other way around, your application can [react to changes](extending.md#react-to-changes) in GoCMS, such as sending a newsletter when a post is published.

**What belongs where?** Use collections for what editors write. Use your own models for what your application works with, such as orders and bookings. An order can store the ID of an entry when it needs both.

## Search engines

Without server-side rendering, the first response of a React page has the title and the social tags, but no text. Turn it on for pages with content that should be found:

1. Set `INERTIA_SSR=true`.
2. Build with `npm run build:ssr`.
3. Run `node bootstrap/ssr/app.js` beside your application.

GoCMS's own pages don't need it. Entries stay in `/sitemap.xml`, also when React shows them, as long as the collection's route is the same as yours. Add pages that aren't entries with `cfg.SitemapHook`:

```go
cfg.SitemapHook = func(ctx context.Context, root string, urls []seo.SitemapURL) ([]seo.SitemapURL, error) {
	return append(urls, seo.SitemapURL{Loc: root + "/blog"}), nil
}
```

## Test it

Laravel Go's Inertia assertions work with content from GoCMS:

```go
func TestPosts(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"CMS_ASSET_DISK": "public"}), laraveltest.FakeDisk("public"))
	client.Seed("cms:demo")

	client.Get("/blog").AssertOK().
		AssertInertia("Posts/Index").
		AssertPropCount("posts.data", 1).
		AssertPropMissing("posts.data.0.data")

	client.Get("/blog/hello-laravel-go").AssertOK().AssertInertia("Posts/Show")
	client.Get("/blog/missing").AssertNotFound().AssertInertia("Error")
}
```

## Know the limits

- **Live preview** shows an entry with its Go template, also when visitors see it with React. Keep a simple template for the collection, so that editors see something close.
- **Template functions** such as `cmsEntries` only work in views. In handlers, use the packages `content`, `models` and `assets`, as above.
- **Two sign-ins:** editors sign in to the control panel, and your users to your application. Neither [signs the other out](content-access.md#keep-editors-and-visitors-apart).
- **Separate front end:** if React runs as an application of its own, without Inertia, use the [REST API](rest-api.md) instead.
