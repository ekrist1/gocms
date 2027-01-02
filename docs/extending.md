# Extending GoCMS

An extension is an ordinary Laravel Go package. It adds its own views, migrations, commands and event listeners in the usual way, and uses GoCMS's `panel` package to join the control panel.

The example site has a complete one: a contact form with a page for its submissions, in [`example/forms`](../example/forms/forms.go).

> Extensions are compiled into your application and can do anything it can. Install only code you trust.

## Add pages to the control panel

Control panel links load the next page into the existing layout. Keep using ordinary links and server-rendered pages. Forms submit through the browser by default. Use `data-cp-reload` on a link that needs a fresh document.

The panel can prefetch built-in collection, taxonomy, navigation and global listings on hover or keyboard focus. Extension routes are excluded. Back and Forward fetch the page again and restore scroll position and list filters from memory. The panel keeps up to 40 views in the current tab. Reloading clears this history of view preferences.

To save asynchronously, mark a URL-encoded POST form with `data-cp-async` and include `{{csrfField}}`. Return a panel page with HTTP 422 and a `.notice.failure` for validation errors. On success, flash a message and redirect to the saved page. Mark the primary save button with `data-cp-save` for Ctrl/Cmd+S. The shortcut skips open dialogs and uses the working-copy button for revisioned entries.

For page-specific setup, use Alpine's `init` and `destroy` methods or a custom element's `connectedCallback` and `disconnectedCallback`. The panel dispatches `cms-navigated` on `document` after replacing the content. Pages with different head resources or scripts in the body load normally. The panel loads registered field modules as needed.

```go
func (Forms) Register(app *laravel.Registrar) error {
	app.Views("forms", views)

	panel.For(app).
		Permissions("Forms",
			panel.Permission{Handle: "view forms", Label: "View submissions"},
			panel.Permission{Handle: "delete forms", Label: "Delete submissions"}).
		Nav(panel.Tools, panel.Item{
			Title: "Forms", Icon: "Inbox", Path: "/forms", Permission: "view forms",
		}).
		Routes(func(r *routing.Router) {
			r.Get("/forms", index)
			r.Post("/forms/{submission}/delete", destroy).
				Middleware(panel.Require("delete forms"))
		})
	return nil
}
```

List it beside GoCMS. The order doesn't matter:

```go
Packages: []laravel.Package{gocms.New(), forms.New()},
```

An application can do the same without a package, in `laravel.Options.Register`.

### Sidebar

`Nav` adds items to a section. Use `panel.Main`, `panel.Content`, `panel.Fields` or `panel.Tools`, or any other name for a section of your own, which appears last.

| Field | Meaning |
| --- | --- |
| `Title`, `Icon` | What is shown. See [icons](#icons) |
| `Path` | Address in the control panel, without its prefix |
| `Permission` | Needed to see the item and open its pages |
| `Order` | Place in the section. GoCMS uses 10, 20, 30 and so on. Without one, the item comes last |
| `Children` | A function that returns links to show below the item |

The item is marked as active on its own page and every page below it. Items also appear in the <kbd>Ctrl/⌘</kbd> <kbd>K</kbd> search.

### Routes and permissions

Paths in `Routes` are relative to the control panel, and only its users can reach them. Start them with a name of your own, because a path that GoCMS already uses stops the application from starting.

**An item's `Permission` protects its `Path` and everything below it**, so `/forms` above covers `/forms/12` too. Add `panel.Require` to actions that need more. Pages without a sidebar item, and links in `Children`, always need `panel.Require` if they are not for everyone.

Permissions you register can be ticked on the **Roles** page. Pick names that won't clash with other extensions.

### Pages

Embed `panel.Page` in your page's data, and build on the control panel's layout:

```go
type indexPage struct {
	panel.Page
	Submissions []Submission
}

func index(r *web.Request) *web.Response {
	rows, err := model.Query[Submission]().OrderByDesc("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	return web.View("forms::index", indexPage{panel.NewPage(r, "Forms"), rows})
}
```

```html
{{template "cms::cp.layout" .}}

{{define "content"}}
  {{range .Submissions}}<p>{{.Name}}</p>{{end}}
  {{if .Can "delete forms"}}<a href="{{.Link "/forms/settings"}}">Settings</a>{{end}}
{{end}}
```

- `.Can` tells whether the user has a permission. `.Link` adds the control panel's prefix.
- `panel.Flash` and `panel.FlashError` show a message on the next page. `panel.Redirect` goes to one.
- `data-confirm="Delete this?"` on a form asks before it is sent.
- Alpine is loaded on every page. For your own scripts and styles, register files with `app.Assets` and link them with `vendorAsset`.

These classes match the rest of the control panel: `panel` for a box, `control` for inputs, `primary` and `secondary` for buttons, `icon-action` for icon buttons, `list-shell` with `entry-table` for tables, `row-actions`, `pill`, `hint`, `empty-list`, and `switch` on a checkbox. Other Tailwind classes only work if GoCMS happens to use them, so bring your own stylesheet for the rest.

### Asset field

`<cms-asset-field>` lets people pick, upload and reorder assets in your own forms:

```html
<cms-asset-field name="photo" value="{{.Photo}}" container="images"></cms-asset-field>
```

| Attribute | Meaning |
| --- | --- |
| `name` | The form field. It is sent as JSON: one reference, or a list with `multiple` |
| `value` | The stored JSON, or a single reference as plain text |
| `container` | Limits the choice to one container. Paths are then stored without its name |
| `multiple`, `max` | Allows several assets, up to `max` |
| `input-id` | ID for its button, so that a `<label>` can point to it |

It sends an `input` event when the value changes. It needs `{{csrfField}}` somewhere on the page for uploads. To show names and thumbnails of stored assets, the page must also have a `data-library` attribute, as `entry_form.html` does. Without it, they are shown as missing.

You can write elements of your own in the same way, with any library or none. Don't add content in the constructor or before the element is on the page: wait for `connectedCallback`. Otherwise it can break the template it is used in.

### Icons

Use `<cms-icon name="Inbox"></cms-icon>` in a view, or the name in an `Item`. An unknown name shows a plain page.

<details><summary>Available names</summary>

`AlignCenter`, `AlignLeft`, `AlignRight`, `ArrowDown`, `ArrowLeft`, `ArrowRightLeft`, `ArrowUp`, `Bell`, `Blocks`, `Bold`, `Bot`, `Braces`, `Calendar`, `ChartColumn`, `Check`, `ChevronDown`, `ChevronLeft`, `ChevronRight`, `CircleAlert`, `CircleDot`, `Clock`, `Code`, `CodeXml`, `Columns2`, `Columns3`, `Copy`, `CornerDownLeft`, `CreditCard`, `Database`, `ExternalLink`, `Eye`, `EyeOff`, `File`, `FileText`, `Folder`, `FolderInput`, `FolderPlus`, `Globe`, `Grid2x2X`, `GripVertical`, `HardDrive`, `Hash`, `Heading2`, `Heading3`, `Heading4`, `History`, `House`, `Image`, `Images`, `Inbox`, `Italic`, `KeyRound`, `Layers`, `LayoutGrid`, `Link`, `Link2`, `List`, `ListChecks`, `ListOrdered`, `ListTree`, `LogOut`, `Mail`, `Maximize2`, `Megaphone`, `MessageSquare`, `Minimize2`, `Minus`, `Monitor`, `MousePointerClick`, `Music`, `Package`, `Palette`, `PanelLeft`, `PanelsTopLeft`, `Pencil`, `Percent`, `Pilcrow`, `Plus`, `Puzzle`, `Quote`, `Redo2`, `RefreshCw`, `RemoveFormatting`, `Rows3`, `Search`, `Send`, `Settings`, `ShoppingCart`, `SlidersHorizontal`, `SquareCode`, `SquarePen`, `Star`, `Strikethrough`, `Subscript`, `SunMoon`, `Superscript`, `Table`, `Tags`, `ToggleLeft`, `Trash2`, `TriangleAlert`, `Type`, `Underline`, `Undo2`, `Unlink`, `Upload`, `Users`, `Video`, `Wrench`, `X`

</details>

## React to changes

GoCMS sends events with Laravel Go's event system. Listen to them in your package's `Register`:

```go
app.Listeners(laravel.Listen(func(ctx context.Context, e models.EntryPublished) error {
	return announce(ctx, e.Entry)
}))
```

| Event | Sent when | Fields |
| --- | --- | --- |
| `EntrySaving` | An entry is about to be saved. See [below](#check-or-change-an-entry-before-it-is-saved) | `Entry`, `Previous`, `Collection`, `Working`, `Author` |
| `EntryRouteChanged` | The URI changed during publishing, a collection update or tree reordering. | `Entry`, `Previous` |
| `EntrySaved` | An entry was created or changed | `Entry`, `Previous`, `Collection`, `Author` |
| `EntryPublished` | That save made the entry public | `Entry`, `Collection`, `Author` |
| `EntryUnpublished` | That save made a public entry private | `Entry`, `Collection`, `Author` |
| `EntryDeleted` | An entry was deleted, alone or with its collection | `Entry` |
| `AssetUploaded` | A file was uploaded | `Asset`, `Replaced` |
| `AssetMoved` | A file was moved or renamed, alone or with its folder | `Asset`, `From` |
| `AssetDeleted` | A file was deleted, alone or with its folder | `Asset` |

They are all in the `models` package, and are the same for the control panel and the API. `Previous` is the entry before the save, or `nil` for a new one.

Listeners run after the change is stored. If one fails, the error is reported and the change stays. Use `laravel.ListenQueued` for slow work such as calling another service.

Good to know:

- **Scheduled entries:** nothing is sent when an entry's publish date arrives. `EntryPublished` is sent when an entry is saved while it is public and it wasn't at the previous save.
- **Working copies** only send `EntrySaving`.
- **Imports and `cms:sync-assets`** don't send these events.
- **Changed addresses:** changing a collection's route or mount gives its entries new addresses without `EntrySaved`. Listen to `models.EntryRouteChanged` for these changes.

For terms, globals, users and everything else, use Laravel Go's own `model.Created`, `model.Updated` and `model.Deleted` with the type, such as `model.Updated[models.Term]`. Rows that are changed or deleted in bulk don't send them.

## Check or change an entry before it is saved

`EntrySaving` listeners run before anything is stored, and can stop the save:

```go
app.Listeners(laravel.Listen(func(ctx context.Context, e models.EntrySaving) error {
	title, _ := e.Entry.Data.V["title"].(string)
	if e.Collection.Handle == "blog" && len(title) > 70 {
		return models.Reject("title", "Keep the title under 70 characters.")
	}
	return nil
}))
```

The editor sees the message at the field and keeps what they wrote. The API answers `422` with the message under `errors`. To give several messages, return a `models.Rejection`. Any other error also stops the save, but shows an error page.

Listeners can change `e.Entry` too, for example to fill in a field:

```go
e.Entry.Data.V["reading_time"] = minutes(e.Entry)
```

The address and status follow if you change the slug, date or publish state. The blueprint's rules have already been checked and don't run again.

These listeners run inside the database transaction, so keep them fast. Check `e.Working` if your rule should only apply to what goes public.

## Add a field type

A field type is a Go registration and, if it needs its own form control, an HTML element. `example/rating` is a complete one.

```go
field.For(app).Add(field.Type{
	Handle:      "rating",
	Label:       "Star rating",
	Description: "A number of stars",
	Icon:        "Star",
	Element:     "rating-field",
	Script:      field.Asset{Namespace: "rating", File: "rating.js"},
	Settings: []field.Setting{
		{Handle: "stars", Label: "Number of stars", Type: "integer", Default: 5},
	},
	Check: check,
	Value: value,
})
```

Call it in your package's `Register`, before or after GoCMS. Only `Handle` is required. The label, icon and description are shown when someone chooses a type for a field. Without an `Element`, the field is a text input. A mistake, such as a handle that is already taken, stops the application from starting and names the line.

`Script` is a file you have registered with `app.Assets`. It is loaded as a module on entry forms.

### The element

GoCMS creates the element and keeps the form input. Your element shows a value and reports changes, so you can write it in plain JavaScript, Lit, Svelte or anything else.

| | |
| --- | --- |
| `value` property | The stored value, or `null`. Set before the element is added to the page, and again if the value changes elsewhere |
| `config` property | The field's settings, with defaults filled in |
| `id`, `aria-label` attributes | The field's ID and name |
| `cms-change` event | Send it with the new value in `detail`, as anything JSON can hold |

```js
this.dispatchEvent(new CustomEvent('cms-change', { detail: 4 }))
```

If the script doesn't load, the form says so and keeps the value.

### Settings

Settings are shown in the blueprint editor when the type is chosen. Their types are `text`, `textarea`, `integer`, `toggle` and `select`, which needs `Options`. Read them in Go with `f.Int("stars")`, `f.String`, `f.Bool` or `f.Config`.

### Check

`Check` runs when an entry, or a term or global set with a blueprint, is saved in the control panel or the API, before the blueprint's rules and `EntrySaving`. It returns the value to store, so it can also tidy it.

```go
func check(ctx context.Context, f field.Field, v any) (any, error) {
	n, ok := v.(float64)
	if !ok || n < 1 || int(n) > f.Int("stars") {
		return nil, field.Invalid("Choose a number of stars.")
	}
	return n, nil
}
```

The value is decoded JSON, so numbers are `float64`. `field.Invalid` shows its message at the field and answers `422` in the API. Any other error fails the request. Empty values aren't checked, because `required` covers those. Imports don't call `Check`, so `Value` must cope with values that were never checked.

Store numbers as numbers, so that `cmsEntries` can compare them. Store assets as `container::path`, so that they are updated when a file moves.

### Value

`Value` decides what templates get in `.Fields`. Without it they get the stored value. `.Data` and the API always have the stored value.

```html
{{with .Fields.rating}}{{.Given}} of {{.Of}} stars{{end}}
```

It isn't called for an empty value. If it fails, the error is reported and the field is empty.

Text is escaped as usual. If you return `template.HTML`, escape what people typed yourself.

### Limits

- Elements, `Check` and `Value` all work inside Group, Grid and Replicator fields. In rich text sets, elements and `Check` work, but `Value` doesn't run. Your [set's renderer](#render-your-own-sets) gets the stored value.

## Render your own sets

Define the set [in the blueprint](content-modelling.md#sets), then add a view named after its handle. A set called `video` uses `resources/views/sets/video.html`:

```html
<figure>
  {{with .Fields.file}}<video controls src="{{.URL}}"></video>{{end}}
  {{with .Fields.caption}}<figcaption>{{.}}</figcaption>{{end}}
</figure>
```

The blueprint editor suggests a template to start from for each set without one.

- `.Fields` has the values [prepared by field type](templates.md#field-values), so images, entries and dates are ready to use.
- `.Values` has them as they are stored, and `.Type` is the handle.

If the template fails, the error is logged and the set is left out of the page.

`.Fields`, `.ContentHTML` and the live preview know a set's field types. `cmsBard` only gets a value, so there `.Fields` is the same as `.Values`. Print `{{.Fields.content}}` instead of `{{cmsBard .Data.content}}`.

### With a function

A package can register a function instead. It is used before a view with the same name:

```go
cms := gocms.New()
cms.RegisterBardSet("video", func(_ string, values map[string]any) template.HTML {
	address, _ := values["url"].(string)
	return template.HTML(`<video controls src="` + template.HTMLEscapeString(address) + `"></video>`)
})
```

Pass `cms` to `laravel.Options.Packages`. The function gets the stored values. Its HTML is used as it is, so escape every value, and check addresses that go into links or scripts.

### Built-in sets

`callout`, `quote`, `code`, `image` and `cta` have HTML of their own. Add a view or a function with one of these names to replace it.

## Use the models

Content is stored in ordinary Laravel Go models in `github.com/ekrist1/gocms/models`:

```go
posts, err := model.Query[models.Entry]().
	WhereEq("collection", "blog").
	WhereEq("published", true).
	OrderByDesc("date").
	Get(r)
```

Save entries with `models.SaveEntry`, not `model.Update`. It also handles addresses and revisions. To store a file, use `assets.Upload`.

`gocms.From(ctx)` returns the installed package, and its `Config()` the active settings.

## Working on the package

The control panel's scripts and styles are built from `editor/` and embedded from `public/`. With Node 24 or later:

```shell
cd editor
npm ci
npm run build
npm test
cd ..
go test ./...
```

The code is TypeScript. `npm run build` doesn't check types, but `npm test` does, and it also checks the HTML in the components. It tests the built files, so build first.

- Larger components are [Lit](https://lit.dev) elements: `asset-browser.ts`, `asset-field.ts`, `asset-manager.ts`, `blueprint-builder.ts`, `field-types.ts`, `navigation-editor.ts` and `relation-field.ts`. They render into the page without a shadow root, so they share its styles.
- The rich text editor is plain TypeScript around Tiptap.
- Alpine handles menus, toggles and simple forms in the Go templates.

TypeScript stays on version 6, because the HTML checker doesn't work with version 7.

Commit the built files with your change. Run the build as well after using a new Tailwind class in a view. Hand-written styles are in `public/control.css` and `public/cp.css`.

### The panel's design

The control panel has a look of its own, so new screens should use the same parts:

- **Sidebar:** a pale tint of the page, with the coral mark on the current page. Coral is only for that, the logo and the top edge of dialogs.
- **Rules, not boxes:** a strong line (`--rule`) starts a list or a group, and hairlines (`--hairline`) separate its rows. Don't put boxes inside boxes.
- **Lists get the full width:** don't put a form beside one. Open short forms in a `dialog.cp-modal`, from a button with `data-dialog="its-id"`. Inside it, `data-close` closes it. Add `data-open` to show it when the page loads, for example with what is wrong. Longer forms get a page of their own, made of `.setting-group` sections.
- **Color:** use `--accent` for the main action and for what is selected, with `--on-accent` for text on it. `--good`, `--danger` and `--subtle` carry meaning. All have light and dark values, so never write a fixed color.
- **Corners and shadows:** corners are `--radius`, and nothing casts a shadow. Menus and dialogs, which float above the page, have the stronger border `--edge` instead.
- **Type:** Schibsted Grotesk, with weight and size for emphasis. Use a monospace font for handles and addresses only.

## Package contracts

Use a normal Laravel Go package. Run `go run . cms:make-addon --name=notices` in the host module, then add `notices.Addon{}` to its package list. The command creates a new directory with a dashboard widget and an embedded view. It refuses to overwrite an existing directory.

Use these interfaces when building an extension.

| Package | Supported integration |
| --- | --- |
| `panel` | Register pages, permissions, navigation, dashboard widgets, entry tabs, sidebar components and actions with `panel.For(app)`. |
| `field` | Register field types with `field.For(app).Add`. |
| `content` | Use `Schema`, `Save` and `Entries` for entry definitions, transactional saves and public site queries. |
| `models` | Consume records and typed lifecycle events. |
| `sites` | Resolve the current site with `Current` or pass an explicit site with `With`. |

Authorize the caller before invoking `content.Save`. Read the current entry including its version, change it and pass a pointer along with `content.Change{Author: name}`. Use `Create: true` for a new entry. Use `Working: true` to save a revision without publishing it. Check `errors.Is(err, models.ErrConflict)` before retrying. Direct table writes bypass the publishing pipeline.

Pin the CMS version in the host module and test your package against every version you support. During local development, expect breaking changes to exported APIs. Controller internals, embedded view markup and database tables can change independently. Use unique handles and register components during startup. Exercise both permission denial and success in host integration tests.

### Components and actions

A component names a registered Go view. The default view data is the entry, or an empty entry for the dashboard. Supply `Data` to prepare a different value. Dashboard components can require a permission so unauthorized requests skip data loading. See [SEO registration](../handlers/cp/seo_extension.go) for a tab with preview, a dashboard widget, navigation and protected routes.

```go
panel.For(app).Component(panel.Component{
    Handle: "review", Label: "Review", Placement: panel.EntrySidebar,
    Permission: "edit entries", View: "reviews::sidebar",
    Apply: func(ctx context.Context, data map[string]any, values map[string]*string) error {
        if note := values["note"]; note != nil {
            data["review_note"] = *note
        } else {
            delete(data, "review_note")
        }
        return nil
    },
})
```

The view can use `<input name="extension[review][note]" value="{{.StringField "review_note"}}">`. Blank values bind to nil. `Apply` runs for previews too, so keep it free of persistent side effects. A component can return a response to a preview POST with `?component=review` through its `Preview` callback.

Register `panel.Action{Handle, Label, Permission, Bulk, Run}` using `panel.For(app).Action`. The server checks the permission and collection, locks the selection, then calls `Run(ctx, entries)` in a transaction. Single actions appear on saved entries. Bulk actions take 1–100 distinct entries. Use `content.Save` for edits and defer external effects until commit.

### Field capabilities

| Callback | When it runs |
| --- | --- |
| `Serialize` | A visible field is returned by the delivery API. Return only public values. |
| `Index` | A published or draft entry is indexed for control panel search. |
| `Preview` | The entry index collects a short plain-text label for the listing. |
| `References` | The entry index collects qualified asset references such as `media::icon.svg`. |
| `Migrate` | An administrator explicitly runs `cms:reindex --migrate`. Keep conversions idempotent. |

Run `go run . cms:doctor` after migrating to check tables, blueprint resolution and registered field types. Run `go run . cms:reindex` after imports, blueprint changes or changes to index callbacks. Schema changes invalidate the entry index. Asset usage falls back to scanning unindexed content, terms and globals. The optional `--migrate` flag saves changed entries through validation and revision handling in one transaction. Test migrations on a copy first.
