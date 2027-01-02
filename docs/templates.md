# Templates

Pages use Go's `html/template`. Put your views in `resources/views` and pass them to Laravel Go through `laravel.Options.Views`.

## Which view is used

For an entry, GoCMS uses the first that exists:

1. The template chosen for the entry
2. The template chosen for the collection, under **Configure**
3. `<collection>.show`, such as `resources/views/blog/show.html`
4. `cms.entry`, which is `resources/views/cms/entry.html`
5. The built-in page

For a term it is the term's `template` value, the taxonomy's `term_template`, then `<taxonomy>.show`, then the built-in page. These are set through the API.

With **Match the blueprint**, a collection uses a template for each blueprint. An entry in `articles` with the blueprint `long` gets `articles.long`. It is stored as `@blueprint`, as in Statamic.

If a chosen view doesn't exist, the next one in the list is used. The control panel says so beside the choice, and a warning is logged.

## Let people choose

List the templates and layouts that can be chosen in the control panel:

```go
gocms.New(func(cfg *gocms.Config) {
	cfg.Templates = []gocms.View{
		{Name: "blog.feature", Label: "Feature story"},
	}
	cfg.Layouts = []gocms.View{
		{Name: "layouts.main", Label: "Standard"},
		{Name: "layouts.landing", Label: "Landing page"},
	}
})
```

They appear on the collection's **Configure** page and beside each entry. The choices are stored as `template` and `layout` in the entry's data. If a blueprint has a field with one of those names, the field is used instead of the choice.

## Layouts

The layout is the one chosen for the entry, then for its collection, then `CMS_LAYOUT`. If none is chosen, the template names its own, as in any Go template.

A layout that can be chosen shows the page with `.Content`:

```html
<!DOCTYPE html>
<html lang="en">
  <head>{{head}}</head>
  <body>
    <main>{{block "content" .}}{{.Content}}{{end}}</main>
  </body>
</html>
```

Written like this, it works both ways: chosen in the control panel, or named in a template with `{{template "layouts.main" .}}`.

When a layout is chosen, only the template's `content` block is placed in it. Other blocks the template defines are left out. A template without a `content` block is placed in it whole. A layout that doesn't show `.Content` is skipped, and a warning is logged.

To change a built-in view, copy it from the package's `views` folder to the same place in `resources/views/vendor/cms/`. Compare your copies with the originals when you upgrade.

## An entry page

```html
<article>
  <h1>{{.Title}}</h1>
  {{with .Entry.Date}}<time>{{.Format "2 January 2006"}}</time>{{end}}
  {{with .Data.excerpt}}<p>{{.}}</p>{{end}}
  {{.ContentHTML}}
</article>
```

| Entry page | |
| --- | --- |
| `.Title` | The entry's title |
| `.Entry` | The entry, with `.Slug`, `.URI`, `.Date` and more |
| `.Fields` | The field values, [ready to show](#field-values) |
| `.Data` | The field values as they are stored |
| `.ContentHTML` | The `content` field as HTML |
| `.Content` | In a chosen layout, the rendered template |
| `.Collection` | The entry's collection |
| `.SiteName` | The site's name |

Term pages have `.Term`, `.Taxonomy`, `.Entries`, `.Fields`, `.Title` and `.SiteName`.

## Field values

`.Fields` prepares each value by its type in the blueprint. It works on the page's entry, on terms, and on every entry in a list. For a global set with a blueprint, use `cmsGlobalFields`:

```html
{{with .Fields.photo}}<img src="{{.URL}}" alt="{{.Alt}}" style="object-position: {{.FocusCSS}}">{{end}}

{{range .Fields.related}}<a href="{{.URI}}">{{.Title}}</a>{{end}}

{{with (cmsGlobalFields "site").logo}}<img src="{{.URL}}" alt="{{.Alt}}">{{end}}
```

| Field type | In `.Fields` |
| --- | --- |
| `bard`, `markdown` | HTML. HTML written inside Markdown is left out |
| `assets` | Assets with `.URL`, `.Alt`, `.Title`, `.Width`, `.Height` and `.FocusCSS`, and [`.Picture` and `.ImageURL`](assets.md#image-sizes) |
| `entries` | Entries, with their own `.Fields`. Those that visitors can't see are left out |
| `terms` | Terms, with `.Title`, `.URI` and `.Fields` |
| `date` | A date, for `{{date "2 January 2006" .Fields.day}}` |
| `link` | An address, also for links to entries and assets |
| `group` | Its fields |
| `grid`, `replicator` | A list of rows. A replicator row's set is in `.type`, and disabled sets are left out |
| Others | The stored value |

`assets`, `entries` and `terms` give a list, or a single item if the field has `max_items: 1`. An empty single item is nothing, so read it inside `{{with}}`. Reading `.Fields.photo.URL` directly fails when there is no photo.

## Lists of entries

`cmsEntries` takes a collection, then names and values in pairs:

```html
{{range cmsEntries "blog" "limit" 5 "sort" "-date" "tags" "go"}}
  <a href="{{.URI}}">{{.Title}}</a>
{{end}}
```

Name several collections as `"blog,news"`, or all with `"*"`. Drafts, and entries their collection hides as [scheduled or expired](content-modelling.md#scheduling), are never included. [Protected entries](content-access.md) are left out for visitors who may not see them.

| Name | Meaning |
| --- | --- |
| `limit`, `offset` | How many entries, and how many to skip |
| `sort` | Fields separated by commas, with `-` for descending, or `random`. The default is the collection's sort order, or newest first |
| `protected` | `true` to include [protected entries](content-access.md#in-templates) that the visitor may not open |
| A field, such as `"tags" "go"` | The field is the value, or is a list that contains it. Give a list to match any of its values |
| `"tags:not"` | The field is missing, or isn't the value and doesn't contain it |
| `"title:contains"` | The text contains the value, in any case |
| `"price:gt"`, `:gte`, `:lt`, `:lte` | Greater or less than the value |

`id`, `slug`, `uri`, `date`, `order`, `site`, `collection`, `blueprint`, `access`, `created_at` and `updated_at` work like fields. Dates are `"2026-01-31"` or a date value, such as `"date:lt" now`. Numbers and text are different: a number field needs `3`, not `"3"`.

For a list of other posts on an entry's page, use `"id:not" .Entry.ID`.

### Pages

`cmsPaginate` takes the same names, with `per_page` instead of `limit` and `offset`. It reads `?page=` from the address:

```html
{{with cmsPaginate "blog" "per_page" 10}}
  {{range .Items}}<a href="{{.URI}}">{{.Title}}</a>{{end}}
  {{template "pagination::links" .}}
{{end}}
```

The links use Tailwind classes. To write your own, loop over `.Links`.

## Menus

For an orderable collection, `cmsEntries`, `cmsPaginate` and `cmsCollection` list parents before their children in the saved order. An explicit `sort` overrides ordering. Use `cmsTree "pages"` to render the hierarchy with the same recursive template as a menu. A hidden or protected parent hides its branch in the tree.

`cmsNav` returns the items of a [menu](content-modelling.md#navigation), or nothing if there is no menu with that handle.

```html
{{define "menu"}}
<ul>
  {{range .}}
  <li>
    {{if .URL}}
    <a href="{{.URL}}"{{if .Current}} aria-current="page"{{end}}{{if .NewTab}} target="_blank" rel="noopener"{{end}}>{{.Title}}</a>
    {{else}}
    <span>{{.Title}}</span>
    {{end}}
    {{if .Children}}{{template "menu" .Children}}{{end}}
  </li>
  {{end}}
</ul>
{{end}}

<nav aria-label="Main">{{template "menu" cmsNav "main"}}</nav>
```

| | |
| --- | --- |
| `.Title` | The item's own title, or the entry's |
| `.URL` | The address. Empty for a heading |
| `.Current` | The item links to this page |
| `.Active` | The same, or the page is below the item, in the menu or by its address |
| `.NewTab` | The link should open in a new tab |
| `.Children` | The items below it |
| `.Entry` | The linked entry with its `.Fields`, or nothing |
| `.Data` | Other values stored with the item |

Entries that aren't published are left out, with what is below them. Links to [protected entries](content-access.md) stay.

## Template functions

These work in every view of your application.

| Function | Returns |
| --- | --- |
| `cmsEntries "blog" "limit" 5` | Entries that match. See [Lists of entries](#lists-of-entries) |
| `cmsPaginate "blog" "per_page" 10` | One page of entries. See [Pages](#pages) |
| `cmsCollection "blog"` | Published entries in the collection’s default order |
| `cmsEntry "pages" "about"` | One published entry, by slug, or nothing |
| `cmsTree "pages"` | Published entries of an orderable collection, nested like menu items |
| `cmsNav "main"` | The items of a menu. See [Menus](#menus) |
| `cmsAllowed "members"` | Whether the visitor passes one of the [access rules or groups](content-access.md#in-templates) |
| `cmsTaxonomy "tags"` | All terms, with their own `.Fields` |
| `cmsGlobal "site"` | The values of a global set, as they are stored |
| `cmsGlobalFields "site"` | The values of a global set, [prepared by field type](#field-values) |
| `cmsBard .Data.intro` | A rich text field as HTML |
| `cmsMarkdown .Data.notes` | Markdown as HTML |
| `cmsExcerpt 30 .Data.content` | The first 30 words as plain text, from text, HTML or rich text |
| `cmsReadingTime .Data.content` | Minutes to read, at 200 words a minute |
| `cmsAsset .Data.photo` | The URL of an asset, or of the first in a list |
| `cmsAssetMeta .Data.photo` | The asset, as in `.Fields`, or nothing |
| `cmsAssetURL "images" "team/anna.jpg"` | The URL of a file in a container |
| `cmsField .Data "intro"` | One value, by a handle held in a variable |

```html
<footer>{{(cmsGlobal "site").tagline}}</footer>

{{range cmsCollection "blog"}}
  <a href="{{.URI}}">{{.Title}}</a>
{{end}}
```

Laravel Go's own functions work too, such as `date`, `default`, `groupBy`, `sort` and `pluck`. For queries beyond these, use `models.PublicEntries` in a controller. It applies the same rules for what visitors can see.

## UI-SDK components

[UI-SDK](https://ui-sdk.dev/docs/web-components) has accordions, tabs, carousels, menus and other controls as HTML elements, with keyboard and screen reader support. With `CMS_UI_SDK=true`, which is the default, GoCMS's own layout loads them. Write the elements in your views. There is nothing to install or build:

```html
<ui-tabs>
  <ui-tabs-list aria-label="Product">
    {{range $i, $tab := .Fields.tabs}}<ui-tabs-tab value="{{$i}}"><button type="button">{{.title}}</button></ui-tabs-tab>{{end}}
  </ui-tabs-list>
  {{range $i, $tab := .Fields.tabs}}<ui-tabs-panel value="{{$i}}">{{.text}}</ui-tabs-panel>{{end}}
</ui-tabs>
```

Put this in the view of a [set](extending.md#render-your-own-sets), and editors can add tabs to any rich text.

The example site has a page with these, in [`example/components`](../example/components/components.go):

| Example | Elements | View |
| --- | --- | --- |
| Questions from a grid field | `ui-accordion` | [`sets/faq.html`](../example/resources/views/sets/faq.html) |
| Tabs from a grid field | `ui-tabs` | [`sets/tabs.html`](../example/resources/views/sets/tabs.html) |
| Images from the asset library | `ui-carousel` | [`sets/gallery.html`](../example/resources/views/sets/gallery.html) |
| A form that a Go handler checks | `ui-field`, `ui-select`, `ui-rating` | [`page.html`](../example/components/views/page.html) |

- **Style them** with CSS variables such as `--ui-primary` and `--ui-radius`, or with your own classes. The example does both in [`style.html`](../example/components/views/style.html).
- **Think of visitors without the script.** Leave text visible in the HTML, and UI-SDK folds it when it loads. Controls with a `ui-` name can't be filled in without it.
- **`cmsUISDK`** is true in a template when UI-SDK is on. Use it to show plain HTML otherwise.
- **In a layout of your own**, load the stylesheet as GoCMS's [`layout.html`](../views/frontend/layout.html) does if you use Tailwind CSS. With a plain `<link>`, Tailwind's reset removes borders and spacing from the components.
- **The files come from ui-sdk.dev.** To serve them yourself, copy them from the `@ui-sdk/web` package and set `CMS_UI_SDK_SCRIPT_URL` and `CMS_UI_SDK_STYLE_URL`.

## Search

Use `cmsSearch` with a [registered index](search.md), a plain-text query and an optional page number. It uses the current visitor and site. The result includes Items, Total, Previous and Next.

```html
{{ $results := cmsSearch "site" .Query .Page }}
{{ range $results.Items }}
  <a href="{{ .URL }}">{{ .Title }}</a>
  <p>{{ .Highlight }}</p>
{{ end }}
```
