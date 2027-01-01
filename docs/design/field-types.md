# Design: custom field types

**Status:** proposal, 1 January 2027. Nothing here is built yet.

An extension should be able to add a field type, such as a star rating or a map position, that works like GoCMS's own: it can be chosen in a blueprint, has its own form control, is checked when saved, and gives templates a useful value.

Other developers will depend on this API, so it is kept small. Parts can be added later, but not easily changed.

## What a developer writes

A field type is a Go registration and an HTML element.

```go
//go:embed public
var public embed.FS

func (Rating) Register(app *laravel.Registrar) error {
	files, err := fs.Sub(public, "public")
	if err != nil {
		return err
	}
	app.Assets("rating", files)

	field.For(app).Add(field.Type{
		Handle:  "rating",
		Label:   "Star rating",
		Icon:    "Star",
		Element: "rating-field",
		Script:  field.Asset{Namespace: "rating", File: "rating.js"},
		Settings: []field.Setting{
			{Handle: "stars", Label: "Number of stars", Type: "integer", Default: 5},
		},
		Check: func(ctx context.Context, f field.Field, value any) (any, error) {
			n, ok := value.(float64)
			if !ok || n < 1 || n > float64(f.Int("stars")) {
				return nil, field.Invalid("Choose a number of stars.")
			}
			return n, nil
		},
		Value: func(ctx context.Context, f field.Field, value any) (any, error) {
			return Stars{Given: value, Of: f.Int("stars")}, nil
		},
	})
	return nil
}
```

```js
// public/rating.js
customElements.define('rating-field', class extends HTMLElement {
  connectedCallback() {
    for (let n = 1; n <= this.config.stars; n++) {
      const star = document.createElement('button')
      star.type = 'button'
      star.textContent = n <= this.value ? '★' : '☆'
      star.setAttribute('aria-label', `${n} of ${this.config.stars}`)
      star.onclick = () => this.dispatchEvent(new CustomEvent('cms-change', { detail: n }))
      this.append(star)
    }
  }
  set value(v) { this._value = v; /* redraw */ }
  get value() { return this._value }
})
```

```html
{{with .Fields.rating}}{{.Given}} of {{.Of}} stars{{end}}
```

Only `Handle` is required. Without an `Element`, the field is a text input. Without `Check` or `Value`, the value is stored and shown as it is.

## The parts

### Registration

`field.For(app)` works like `panel.For(app)`, so the order of packages doesn't matter. Two types with the same handle, or a handle GoCMS already uses, stop the application from starting with an error that names both.

The package is called `field` and imports nothing else from GoCMS, so extensions don't depend on internal code.

### The element

GoCMS creates the element and owns the form input. The element only shows a value and reports changes.

| From GoCMS to the element | |
| --- | --- |
| `value` property | The stored value, already parsed, or `null` |
| `config` property | The field's settings from the blueprint, with defaults filled in |
| `id` and `aria-label` attributes | For the label |

| From the element to GoCMS | |
| --- | --- |
| `cms-change` event | The new value in `detail`. It can be anything JSON can hold |

GoCMS waits until the element is defined, sets `value` and `config`, and only then adds it to the page. It can therefore be written in plain JavaScript, Lit, Svelte or anything else, with or without a shadow root.

**Why not let the element hold its own input,** as `<cms-asset-field>` does?

- If the script fails to load, the hidden input still holds the stored value, and saving doesn't lose it. The form shows a message in place of the field.
- The same element works inside rich text sets, where there is no form input.
- Unsaved changes and live preview work without any code in the extension.

Scripts are loaded as modules, and only on pages with an entry form.

### Settings

`Settings` are shown in the blueprint editor when the type is chosen. They can be `text`, `textarea`, `integer`, `toggle` or `select`. Name, handle, width, instructions and validation rules are there for every type.

### Check

`Check` runs on every save, from the control panel and the API. It returns the value to store, so it can also tidy it. `field.Invalid` shows its message at the field and answers `422` in the API. Any other error is reported as a failure.

The order is: `Check`, then the blueprint's rules such as `required`, then `EntrySaving` listeners. `Check` isn't called for an empty value, because `required` covers that. Imports from Statamic don't call it.

Store numbers as numbers and lists as lists. `cmsEntries` and the API then filter and sort by them without extra work.

### Value

`Value` prepares the stored value for `.Fields`. `.Data` and the API still give the stored value. It isn't called for an empty value, so templates can use `{{with}}`.

If it fails, the error is logged and the field is empty. One broken field shouldn't take down a page.

Text is escaped as usual. A type that returns `template.HTML` must escape what people typed itself.

## Limits of the first version

- **Grid, replicator and group** are edited as JSON today, so an element isn't shown inside them. `Value` works there, and `Check` doesn't.
- **Rich text sets** show the element, but `Check` and `Value` don't run. The set's renderer gets the stored value.
- **Terms and globals** don't have blueprint forms in the control panel yet.
- **Asset references** are updated when a file moves if they are stored as `container::path`, at any depth.

## If an extension is removed

Its content must survive. The form should show that the type is missing, and keep the value unchanged when the entry is saved.

**This doesn't work today.** A type the form doesn't know is shown as a text input, and saving turns a stored list or object into text. That already affects `users` fields, and turns numbers in `range` fields into text. It needs fixing whatever is decided here.

## Order of work

1. Keep values of unknown types unchanged when saving.
2. The `field` package, with `Check` and `Value` connected to saving, the API and `.Fields`.
3. The element in entry forms and rich text sets, and loading its script.
4. Types and their settings in the blueprint editor.
5. A star rating in `example/`, used as the test for all of it and as the example in the docs.

GoCMS's own types stay as they are until this has been used by a real extension. Then they can move to the same API one at a time, as the sidebar did.

## To decide

| | Recommended | Instead |
| --- | --- | --- |
| **1. Form input** | GoCMS owns it, and the element sends `cms-change` | The element holds its own input. Simpler for GoCMS, but each extension must handle failures and sets itself |
| **2. Checking** | One `Check` that checks and tidies | Two functions, as in Statamic's `process` and `rules`. Clearer names, but more to learn |
| **3. Failing `Value`** | Log it and leave the field empty | Show an error page. Mistakes are noticed sooner, but visitors see them |
| **4. Built-in types** | Move them later | Move them first. Proves the API, but risks the forms that work today |
