# SEO and redirects

## Page metadata

Use **SEO defaults** to select a site and either the whole site, a collection or a taxonomy. Click **Load defaults** before editing. Each value follows this order.

1. An entry or term override
2. The collection or taxonomy default
3. The site's default
4. The page title, excerpt or the beginning of the content

For a field mapping, enter a blueprint handle such as `excerpt` or `hero_image`. At each level, a mapped value takes precedence over the fixed value. Only map fields intended for public display. The title template takes one `%s` for the page title. Use `%s` alone to omit the site name.

Open the entry's **SEO** tab to preview the search result, Open Graph card and X card without saving. Clear an override to inherit again. **Browse** selects a sharing image that follows the file when it moves. Search engines and social platforms can display different text and crops.

The API uses `site`, `collections::blog` and `taxonomies::tags` as defaults handles. Pass `?site=fr` to select a locale. Entry and term overrides go under `data.seo`. The [REST API](rest-api.md) also serves page metadata. The response includes the formatted title, canonical URL, social overrides and asset references.

## Structured data and crawlers

Set `APP_URL` to the public address. Custom layouts should render `{{head}}` once. Choose Organization or Person for the site identity, optionally add breadcrumbs based on URL segments, or supply a JSON-LD object such as `{"@type":"Article","headline":"A summer guide"}`. The nearest custom object replaces the inherited one. Omit empty properties. Paste verification token values without HTML tags.

The sitemap lists published, public pages for the resolved site. Pages marked noindex, excluded from the sitemap or pointing to a different canonical URL are skipped. Priority and change frequency can be set per page or inherited. Applications can use `Config.SitemapHook` to filter the generated list or append their own `seo.SitemapURL` values.

The default robots.txt points to the sitemap. Site settings can replace it and provide humans.txt. Trailing slash enforcement is optional and redirects matching pages permanently, keeping the query string.

## Reports and missing pages

Run the package migrations when upgrading with `go run . migrate` in the host application. Open **SEO defaults → Reports and 404s** to run a report or send it to the application's queue. An asynchronous queue needs a worker. A synchronous queue runs immediately.

The latest ten reports show scores for public, indexable entries and terms. Each page starts at 100 and loses points for issues such as missing descriptions, duplicate titles and deep URLs. The overall score is the average. These editorial suggestions do not predict rankings. Link checks compare Bard links in the content field with public CMS paths. They do not request external sites or verify application routes.

Enable 404 tracking in site defaults to count missing CMS paths. Query strings are discarded. Up to 1,000 distinct paths are stored per site and the latest 100 are shown. **Create redirect** opens the redirect form with the path filled in. Review the destination and save it.

## Redirects

**Import or export redirects** accepts a CSV file or pasted CSV. Include the header `source,destination`. Optional columns are `response_code`, `enabled`, `description`, `match_type` and `site`. An import updates matching sources for the same site, preserving visits and omitted settings. An invalid row cancels the import.

Enable automatic redirects in site defaults to create a 301 when a public entry moves on save, a collection route changes or a tree is reordered. Earlier automatic redirects follow later moves. Editing a rule manually detaches it from the entry. Working copies do not create redirects.

| Match | Source | Destination |
| --- | --- | --- |
| Exact | `/old-page` | `/new-page` |
| Wildcard | `/blog/*` | `/articles/$1` |
| Regex | `^/p/(\d+)$` | `/products/$1` |

The status can be 301, 302, 307, 308 or 410 (gone). Use 302 while you test, because browsers remember a 301. Each redirect counts its visits, and you can turn one off without deleting it.

Rules are checked from oldest to newest and the first match wins. They run before pages, so a redirect hides a page with the same address. The control panel and API are never redirected.

## Larger sites

The sitemap reads records in batches of 200. Above 10,000 URLs, the root document links to numbered parts. Each part scans the site in ID order. A custom `SitemapHook` receives the complete list before splitting, so allow memory for it. Cache the public XML per host and query string if frequent crawls are expensive.

Use the queue for large audits. The dashboard reads the report summary. The reports screen fetches 50 results at a time and offers the latest ten runs. The job retains up to twenty recent runs per site.

Redirects use a per-application cache with precompiled patterns. Model events invalidate it on local writes. Other workers and direct SQL changes can take five seconds to appear. Rules use creation time and then ID to break ties.
