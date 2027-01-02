# REST API

The API is served below `/api/cms`. Single items are returned as `{"data": …}`, and lists are paginated.

## Authentication

Create a token under **Users & tokens**. It is shown once. Send it with each request:

```shell
curl -H "Authorization: Bearer $TOKEN" https://example.com/api/cms/me
```

A token has the permissions of its user. Use a separate user with a limited role for each integration.

## What is public

All endpoints require a bearer token by default. Set `CMS_API_PUBLIC_READ=true` to allow delivery GETs for published public entries, collection trees, terms, navigation and resolved page metadata. Management resources still require a token with the relevant permission. For example, reading SEO defaults needs `manage seo`.

In the blueprint editor, turn on **Include in delivery API** for each field to publish. In raw definitions, put `"api_visible": true` inside the field configuration. Only the top-level title defaults to visible. Set it to false to hide it. Groups, grids and sets require visibility on both the parent and each child. Undeclared values stay private. Review SEO mappings separately because the resolved title, social fields and structured data are public output.

Delivery excludes drafts, private scheduled or expired entries and protected entries. Filters are limited to `slug`, `id`, `uri` and `date`. Sort on `slug`, `id`, `date`, `created_at`, `updated_at` or `order`. The custom-field query examples below require management access.

When updating an entry, include the integer `version` from its management response. HTTP 409 means someone changed it. Reload and merge changes before retrying. Omitting the version uses the record read at the start of the request and cannot detect earlier edits.

Tokens of users with `access cp` can also read drafts, hidden entries and protected entries. Protected entries have who can see them in `access`, which you can also set: one or more [rules and groups](content-access.md) with commas between, such as `members,group:gold`, or `public`, or empty to follow the collection.

[Protected asset containers](content-access.md#protect-files) and their files are only shown to these users too. The `url` of such a file works for one to two hours without asking the rules, so don't pass it on to visitors.

A container or collection has the same in `settings.access`. Leave it out of an update to keep it, and send `public` to remove it.

## Endpoints

Paths are relative to `/api/cms`. Writes need a token and the permission listed in [Users and permissions](users-and-permissions.md#permissions).

| Resource | Endpoints |
| --- | --- |
| Collections | `GET`, `POST /collections` · `GET`, `PUT`, `DELETE /collections/{collection}` · `GET`, `PUT /collections/{collection}/tree` |
| Entries | `GET`, `POST /collections/{collection}/entries` · `GET`, `PUT`, `PATCH`, `DELETE /collections/{collection}/entries/{entry}` |
| Taxonomies | `GET`, `POST /taxonomies` · `GET`, `PUT`, `DELETE /taxonomies/{taxonomy}` |
| Terms | `GET`, `POST /taxonomies/{taxonomy}/terms` · `GET`, `PUT`, `PATCH`, `DELETE /taxonomies/{taxonomy}/terms/{term}` |
| Globals | `GET`, `POST /globals` · `GET`, `PUT`, `PATCH`, `DELETE /globals/{global}` |
| Menus | `GET`, `POST /navigation` · `GET`, `PUT`, `DELETE /navigation/{navigation}` |
| Blueprints | `GET`, `POST /blueprints` · `GET`, `PUT`, `DELETE /blueprints/{blueprint}` |
| Fieldsets | `GET`, `POST /fieldsets` · `GET`, `PUT`, `DELETE /fieldsets/{fieldset}` |
| Shared sets | `GET`, `POST /sets` · `GET`, `PUT`, `DELETE /sets/{set}` |
| Asset containers | `GET`, `POST /assets/containers` · `GET`, `PUT`, `DELETE /assets/containers/{container}` |
| Assets | `GET`, `POST /assets/{container}` · `GET`, `PUT`, `DELETE /assets/{container}/{path...}` · `POST /assets/{container}/presign` · `POST /assets/{container}/sync` |
| Users | `GET`, `POST /users` · `GET`, `PUT`, `PATCH`, `DELETE /users/{user}` |
| Roles | `GET`, `POST /roles` · `PUT`, `DELETE /roles/{role}` |
| Groups | `GET`, `POST /groups` · `PUT`, `DELETE /groups/{group}` |
| SEO | `GET /seo` · `GET`, `PUT /seo/{handle}` |
| Page metadata | `GET /collections/{collection}/entries/{entry}/seo` · `GET /taxonomies/{taxonomy}/terms/{term}/seo` |
| Redirects | `GET`, `POST /redirects` · `GET`, `PUT`, `DELETE /redirects/{redirect}` |
| Account | `GET /me` · `POST /tokens` |

## Collection ordering

Set `settings.structure` to an object to enable [ordering](content-modelling.md#ordering), for example `{"max_depth":2,"expects_root":true}`. Omit the limit or use 0 for unlimited depth. Use `null` to disable ordering.

Read the current tree with an authenticated `GET /collections/{collection}/tree`. Send the complete tree with `PUT /collections/{collection}/tree` and the `reorder entries` permission. Use `?site=fr` to select a site. Include each entry ID once, including drafts. The server rejects missing, duplicate, foreign or overly deep entries.

```json
{"tree":[{"entry":"PARENT_ID","children":[{"entry":"CHILD_ID"}]},{"entry":"NEXT_ID"}]}
```

Ordered lists default to the configured site. The tree determines each entry’s numeric `order` before pagination. Use `sort` to override it for a query.

## Find entries

```text
GET /api/cms/collections/blog/entries?filter[title:contains]=Go&sort=-date&limit=10&fields=title,slug,uri
```

- **Filter** with `filter[field]=value` or `filter[field:operator]=value`. The operators are `is`, `not`, `contains`, `starts_with`, `ends_with`, `gt`, `gte`, `lt`, `lte` and `in`, which takes a comma-separated list.
- **Sort** with `sort=title` or `sort=-date`. Separate several with commas.
- **Page** with `limit`, from 1 to 200 (25 if left out), and `page`.

## Create an entry

```shell
curl -X POST https://example.com/api/cms/collections/blog/entries \
  -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  -d '{"slug":"hello","published":true,"data":{"title":"Hello","excerpt":"A first post"}}'
```

Entries are checked against their blueprint and by any [extension that checks them](extending.md#check-or-change-an-entry-before-it-is-saved). Problems are returned with status 422. Terms and global sets are checked too if they have a blueprint.

## Menus

A menu's `items` are ready to show, with titles and addresses filled in, and without entries that visitors can't see. With a token you also get `tree`, which is what is stored.

```shell
curl -X PUT https://example.com/api/cms/navigation/main \
  -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  -d '{"tree":[{"entry":"ENTRY_ID"},{"title":"Shop","url":"/shop","children":[{"title":"Sale","url":"/shop/sale","data":{"new_tab":true}}]}]}'
```

`tree` replaces all items. Leave it out to change only `title` or `max_depth`.

## Upload an asset

```shell
curl -X POST https://example.com/api/cms/assets/images \
  -H "Authorization: Bearer $TOKEN" \
  -F file=@anna.jpg -F folder=team -F alt="Anna at her desk"
```

> Unlike the control panel, an API upload **replaces** a file with the same name.

For large files on S3, ask `/presign` for an address and upload straight to the bucket. Then call `/sync` so GoCMS finds the file.

Creating folders, and moving or renaming files, is only possible in the control panel.

## Search

GET `/search/{index}` requires a [search index](search.md) with `API: true`. It follows the usual read authentication setting and returns only publicly visible entries on the resolved site, including for token holders. The index field list separately authorizes the search text and excerpts. Check it before enabling delivery.

Example request `/api/cms/search/site?q=mountain&collection=blog&page=1&per_page=20&facets=1`. Use `site=fr` to select a site explicitly. Repeat `collection` for additional collections. Results include `data`, `page`, `per_page`, `total` and optional collection counts. The endpoint accepts 60 requests per minute, at most 512 bytes of query text and up to 100 results per page.
