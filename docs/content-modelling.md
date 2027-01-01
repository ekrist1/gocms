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

### Ordering

Turn on **Orderable** under **Collections → Configure**. Save, then choose **Reorder** on the entry list. Drag a handle up or down to change position. Move it right to nest an entry under the one above, or left to move it out. The arrow keys on a focused handle do the same. Children move with their parent. Choose **Save order** to apply the changes. Editors need the `reorder entries` permission.

- Leave **Maximum depth** blank for unlimited nesting. Set it to 1 for a flat list, or 2 for parents and children. Move deeper entries up before reducing the limit.
- **Expect a root page** removes the first entry’s slug from its route. For example, `/docs/{slug}` gives the first entry `/docs`.
- Ordering by itself keeps the existing route. To include ancestors, use `/{parent_uri}/{slug}`. A child named `team` under `about` gets `/about/team`. The `{depth}` placeholder starts at 1. Moving or renaming a parent updates descendant URLs. Add redirects for old URLs you still need.
- Each site has its own order. New entries go at the end. Deleting a parent promotes its children in place. Turning ordering off keeps the tree for later.

Use [`cmsTree`](templates.md#menus) to render nested entries. The saved order also applies to flat lists and pagination unless you specify a sort.

### Revisions

With revisions on, **Save working copy** stores your changes without touching the live page. **Publish changes** puts them live. Open **Revision history** to load an earlier version, check it, and save it to apply it. Turning revisions off keeps the history. Deleting an entry deletes its versions.

### Scheduling

An entry dated in the future is public unless the collection's `future_date_behavior` is `private`. `past_date_behavior` works the same way for past dates. Both need **Publish dates** and are set through the [API](rest-api.md), not the control panel.

Entries hidden this way are also left out of lists in templates, term pages, the sitemap, and the API without a token.

## Navigation

A menu is a list of links that editors arrange themselves. Create one under **Navigation**, such as *main* or *footer*, and print it with [`cmsNav`](templates.md#menus).

- **Entries** follow the entry: a new title or address shows up in the menu. Give the item its own title if the menu needs a shorter one.
- **Links** go to any other address, such as `/shop?sale=1`, `https://example.com` or `mailto:hello@example.com`.
- **Headings** are items without an address.

Drag an item to move it, and sideways to put it below another. You can also use the buttons, or the arrow keys on its handle. What is below an item moves with it. Nothing changes on the site until you choose **Save menu**.

Entries that are drafts, scheduled or deleted are marked in the editor. Visitors don't see them, or what is below them.

**Settings** has the menu's title and how many levels it can have.

## Blueprints

A blueprint defines the form for an entry. Each collection has a built-in form with a title, excerpt and content. Open it under **Blueprints** and save it to make it your own.

Fields are arranged in tabs and sections. Drag to reorder them. **Apply** keeps your change to a field, and **Save changes** stores the blueprint.

A collection can have several blueprints, such as *article* and *interview*. Give them the same namespace (`collections.blog`) and different handles. Editors then choose one when they create an entry.

### Add a field

Choose **Add field** in a section, then pick a type. Search by what the field holds, such as “photo” or “price”, and use the arrow keys and Enter to choose. The right side shows what editors will see and how the value is stored.

The name and handle are filled in from the type. Type a new name and the handle follows, until you change the handle yourself. **Add and choose another** adds the field and opens the list of types again.

To change the type later, open the field and use the button with its type at the top. Stored values aren't converted, and they stay under the old handle if you change the handle.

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
| `group` | One set of values |
| `grid` | List of rows |
| `replicator` | List of blocks, each with its `type` |

Array and Table fields from Statamic are kept, and edited as JSON.

Packages can [add more types](extending.md#add-a-field-type). If a blueprint uses a type that isn't installed, the form says so, and its values are kept when you save.

Editors choose `entries` and `terms` by searching, so these fields work with any number of them. **Maximum items** limits how many. Limit what can be chosen with `collections` or `taxonomies` in the blueprint's JSON. Chosen entries can be dragged into order, and templates get them in that order.

### Fields inside fields

Three types hold other fields:

- **Group** (`group`) keeps a few fields together, such as an address.
- **Rows** (`grid`) repeats the same fields, such as opening hours.
- **Blocks** (`replicator`) lets editors build a page from different blocks, in any order.

Add one to a blueprint, then open it to add what it holds. Blocks and rows can hold any field type, including more blocks and fieldsets. Rich text fields work the same way: open one to add its [sets](#sets).

Editors can drag, fold, copy and remove rows. Hidden blocks stay in the entry but aren't on the page. If you remove a block from the blueprint, its content is kept.

In a template, `.Fields` has the values ready to use:

```html
{{range .Fields.blocks}}
  {{if eq .type "hero"}}<h2>{{.heading}}</h2>{{end}}
{{end}}
{{range .Fields.hours}}<p>{{.day}}: {{.from}}</p>{{end}}
{{.Fields.address.city}}
```

`max_rows` and `max_sets` limit how many an editor can add in the form. They aren't checked for entries from the API; use the `max` rule for that.

### Validation

Separate rules with a pipe: `required|max:120`. The rules are `required`, `email`, `url`, `integer`, `numeric`, `min`, `max` and `in`. They also apply to entries created through the API, and to the fields inside groups, rows, blocks and rich text sets. From the API, those messages have the path to the value as their key, such as `blocks.0.heading` or, in a set, `content.2.attrs.values.heading`. Sets in rich text that is stored as a string aren't checked.

### Fieldsets

A fieldset is a group of fields to reuse. Create it under **Fieldsets**, then link it from a blueprint. Give each link its own prefix if you use the same fieldset twice.

### Sets

Sets are blocks with their own fields that editors add to rich text, such as a video or a product. Each rich text field has its own:

1. Open the blueprint and choose **Add sets** on the rich text field, or **Edit sets** in its settings.
2. Choose **Add set**. Give it a name, an icon and a description for the `/` menu.
3. Add its fields. Any field type works, including images, rows and fieldsets.
4. Save, then [add a template](extending.md#render-your-own-sets) that shows it on the page. Until then the page lists the set's names and values.

The arrows on each set change its place in the menu. To use the same fields in several different sets, put them in a [fieldset](#fieldsets).

Under **Built-in sets**, choose which of the ready-made ones the field offers. Text that already has a set keeps it when you turn the set off or remove it.

### Shared sets

A shared set is defined once and used in any blueprint. When you change it, the change applies everywhere.

- **Create one** under **Sets** in the sidebar, or choose **Share set** on a set that a field already has. Save the blueprint afterwards.
- **Use it** by opening a rich text or blocks field and choosing **Use shared sets**.
- **See where it's used** on its page. A set can be deleted once nothing uses it.

If two blueprints have their own set with the same handle, share the first. Then choose **Share set** on the second to make it use the shared one.

Shared sets can hold rich text or blocks that use other shared sets, up to three levels deep. A set can't hold itself.

In a blueprint's JSON, a shared set is stored by its handle:

```json
"sets": {
  "video": { "shared": true, "order": 1 }
}
```

### Rich text settings

The other settings go in the field's JSON:

```json
{
  "handle": "content",
  "field": {
    "type": "bard",
    "container": "images",
    "placeholder": "Tell the story…",
    "buttons": ["h2", "h3", "bold", "italic", "anchor", "image", "table"],
    "builtin_sets": ["callout", "quote"],
    "sets": {
      "video": {
        "display": "Video",
        "icon": "Video",
        "order": 1,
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

`container` limits images to one asset container. `sets` holds your [sets](#sets), and `builtin_sets` lists the built-in ones to offer. Leave it out to offer all of them.

`buttons` limits the toolbar to the ones you list: `h2`, `h3`, `bold`, `italic`, `underline`, `strikethrough`, `code`, `superscript`, `subscript`, `removeformat`, `unorderedlist`, `orderedlist`, `quote`, `codeblock`, `alignleft`, `aligncenter`, `alignright`, `anchor`, `image`, `table` and `horizontalrule`.

## Taxonomies

Create a taxonomy, add terms, and add a `terms` field to the blueprint. Name the field after the taxonomy: a term's page lists entries whose field with that name contains the term.

Terms have a title and a description. To give them more fields, open the taxonomy and choose **Edit fields**, or find it under **Blueprints**, and save the form. Each term then has its own page with every [field type](#blueprints). The slug has its own input, so the blueprint doesn't need one.

## Globals

Each global set has its own page under **Globals**. It holds named values: text, long text, numbers, switches and data, which is JSON. Read them in a template with [`cmsGlobal`](templates.md#template-functions).

To edit a set in a form instead, with images, rich text and other [field types](#blueprints), choose **Make a form** on its page. GoCMS suggests a field for each value the set has. Change them as you like and save. Values that aren't on the form are kept, and listed beside it. Read them with [`cmsGlobalFields`](templates.md#field-values), which prepares each value for templates.
