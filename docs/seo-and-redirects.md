# SEO and redirects

## Page metadata

GoCMS fills in the title, description and sharing image of each page. It uses the first value it finds:

1. The **SEO** tab of the entry
2. The defaults for its collection or taxonomy
3. The site defaults on the **SEO defaults** page
4. The entry's title, and its excerpt or the start of its content

Collection and taxonomy defaults are set through the API, at `/seo/collections::blog` and `/seo/taxonomies::tags`.

Use **Browse** to choose a sharing image from your assets. It follows the file if you move it.

`/sitemap.xml` and `/robots.txt` are generated. Write your own robots text on the SEO defaults page if you need to.

Set `APP_URL` to the public address, so that links in metadata and the sitemap are correct.

## Redirects

| Match | Source | Destination |
| --- | --- | --- |
| Exact | `/old-page` | `/new-page` |
| Wildcard | `/blog/*` | `/articles/$1` |
| Regex | `^/p/(\d+)$` | `/products/$1` |

The status can be 301, 302, 307, 308 or 410 (gone). Use 302 while you test, because browsers remember a 301. Each redirect counts its visits, and you can turn one off without deleting it.

Rules are checked from oldest to newest and the first match wins. They run before pages, so a redirect hides a page with the same address. The control panel and API are never redirected.
