# Templates

Pages use Go's `html/template`. Put your views in `resources/views` and pass them to Laravel Go through `laravel.Options.Views`.

## Which view is used

For an entry, GoCMS uses the first that exists:

1. The view named in the entry's `template` field
2. The collection's `template` setting, which is set through the API
3. `<collection>.show`, such as `resources/views/blog/show.html`
4. `cms.entry`, which is `resources/views/cms/entry.html`
5. The built-in page

For a term it is the taxonomy's `term_template`, then `<taxonomy>.show`, then the built-in page.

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
| `.Data` | All field values, by handle |
| `.ContentHTML` | The `content` field as HTML |
| `.Collection` | The entry's collection |
| `.SiteName` | The site's name |

Term pages have `.Term`, `.Taxonomy`, `.Entries`, `.Title` and `.SiteName`.

## Template functions

These work in every view of your application.

| Function | Returns |
| --- | --- |
| `cmsCollection "blog"` | Published entries, newest first |
| `cmsEntry "pages" "about"` | One published entry, by slug, or nothing |
| `cmsTaxonomy "tags"` | All terms |
| `cmsGlobal "site"` | The values of a global set |
| `cmsBard .Data.intro` | A rich text field as HTML |
| `cmsAsset .Data.photo` | The URL of an asset, or of the first in a list |
| `cmsAssetMeta .Data.photo` | The asset, with `.Alt`, `.Title`, `.Width`, `.Height` and `.FocusCSS`, or nothing |
| `cmsAssetURL "images" "team/anna.jpg"` | The URL of a file in a container |
| `cmsField .Data "intro"` | One value, by a handle held in a variable |

```html
<footer>{{(cmsGlobal "site").tagline}}</footer>

{{range cmsCollection "blog"}}
  <a href="{{.URI}}">{{.Title}}</a>
{{end}}
```

`cmsCollection` loads every published entry of the collection. For a long list, query `models.Entry` in a controller and paginate it.
