# Modelling content

| Use | For | Example |
| --- | --- | --- |
| Collection | Items of the same kind, usually with their own page | Blog posts, products |
| Taxonomy | Labels that group entries | Tags, topics |
| Global set | Values used across the site | Footer text, phone number |

## Collections

Create a collection under **Collections**, then choose **Configure** to change it.

- **Route** sets the address of each entry, such as `/news/{year}/{slug}`. Any simple entry field can be used: `/catalog/{category}/{slug}`. Changing it rebuilds the addresses of existing entries, and an empty route removes them. Add [redirects](seo-and-redirects.md#redirects) for addresses that were already public.
- **Publish dates** gives new entries today's date.
- **Published by default** switches Published on for new entries.
- **Revisions** keeps a history and adds working copies.
- **Template** and **Layout** decide how entries look. Entries can choose others. See [Templates](templates.md#let-people-choose).

### Revisions

With revisions on, **Save working copy** stores your changes without touching the live page. **Publish changes** puts them live. Open **Revision history** to load an earlier version, check it, and save it to apply it. Turning revisions off keeps the history. Deleting an entry deletes its versions.

### Scheduling

An entry dated in the future is public unless the collection's `future_date_behavior` is `private`. `past_date_behavior` works the same way for past dates. Both need **Publish dates** and are set through the [API](rest-api.md), not the control panel.

Entries hidden this way are also left out of lists in templates, term pages, the sitemap, and the API without a token.

## Blueprints

A blueprint defines the form for an entry. Each collection has a built-in form with a title, excerpt and content. Open it under **Blueprints** and save it to make it your own.

Fields are arranged in tabs and sections. Drag to reorder them. **Apply** keeps your change to a field, and **Save changes** stores the blueprint.

A collection can have several blueprints, such as *article* and *interview*. Give them the same namespace (`collections.blog`) and different handles. Editors then choose one when they create an entry.

### Field types

| Type | Stored as |
| --- | --- |
| `text`, `textarea`, `markdown`, `code`, `link`, `color` | Text |
| `bard` | Rich text, as a list of nodes |
| `integer`, `float`, `range` | Number |
| `toggle` | True or false |
| `select`, `radio`, `button_group` | The option's key |
| `checkboxes` | List of keys |
| `date`, `time` | Text |
| `list` | List of text |
| `assets` | One asset reference, or a list. See [Assets](assets.md#asset-fields) |
| `entries` | Entry IDs |
| `terms` | Term slugs |

Grid, Replicator, Group, Array and Table fields from Statamic are kept, and edited as JSON.

Packages can [add more types](extending.md#add-a-field-type). If a blueprint uses a type that isn't installed, the form says so, and its values are kept when you save.

### Validation

Separate rules with a pipe: `required|max:120`. The rules are `required`, `email`, `url`, `integer`, `numeric`, `min`, `max` and `in`. They also apply to entries created through the API.

### Fieldsets

A fieldset is a group of fields to reuse. Create it under **Fieldsets**, then link it from a blueprint. Give each link its own prefix if you use the same fieldset twice.

### Rich text settings

These go in the field's JSON:

```json
{
  "handle": "content",
  "field": {
    "type": "bard",
    "container": "images",
    "placeholder": "Tell the story…",
    "buttons": ["h2", "h3", "bold", "italic", "anchor", "image", "table"],
    "sets": {
      "video": {
        "display": "Video",
        "fields": [
          { "handle": "url", "field": { "type": "text", "display": "Video address" } },
          { "handle": "wide", "field": { "type": "toggle", "display": "Full width" } },
          { "handle": "poster", "field": { "type": "assets", "max_items": 1 } }
        ]
      }
    }
  }
}
```

`container` limits images to one asset container. `sets` adds your own blocks to the `/` menu, and [needs a renderer](extending.md#render-your-own-sets) to show them on the page.

`buttons` limits the toolbar to the ones you list: `h2`, `h3`, `bold`, `italic`, `underline`, `strikethrough`, `code`, `superscript`, `subscript`, `removeformat`, `unorderedlist`, `orderedlist`, `quote`, `codeblock`, `alignleft`, `aligncenter`, `alignright`, `anchor`, `image`, `table` and `horizontalrule`.

## Taxonomies

Create a taxonomy, add terms, and add a `terms` field to the blueprint. Name the field after the taxonomy: a term's page lists entries whose field with that name contains the term.

## Globals

Each global set holds named values of type text, number, true/false or JSON. Read them in a template with [`cmsGlobal`](templates.md#template-functions).
