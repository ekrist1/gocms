# Search

GoCMS uses SQLite FTS5 or PostgreSQL full-text search with a GIN index. The control panel automatically indexes entries. Site search is opt-in. The example application serves a working search form at `/search`.

## Register an index

In a Laravel Go package's Register method, import `github.com/ekrist1/gocms/search` and register the fields visitors may discover.

```go
return search.For(app).Register(search.Index{
    Handle:      "site",
    Collections: []string{"pages", "blog"},
    Title:       "title",
    Summary:     []string{"excerpt"},
    Body:        []string{"content"},
    Synonyms:    map[string][]string{"bike": {"bicycle"}},
    Vocabulary:  []string{"bicycle", "mountain"},
    API:         true,
})
```

Keep the field list narrow. **These fields authorize disclosure through search**, independently of the blueprint delivery API switch. The title appears in results. Summary and body can appear in excerpts. Each index has its own field selection. Use separate indexes if the same field has different privacy requirements across collections. Register indexes during application startup.

Strings are indexed directly. Bard text nodes are included and embedded sets are skipped. For structured fields, use `Transform` with an explicit extractor that returns only safe text. Change `Version` when a transform changes. A changed document definition invalidates stored matches until the next save or rebuild.

## Query from Go

```go
results, err := search.From(ctx).Search(ctx, "site", search.Query{
    Text: "mountain bikes", Page: 1, PerPage: 20,
    Collections: []string{"blog"}, Facets: true,
})
```

The default site comes from the request. Go callers may pass Site explicitly. Search checks current entry visibility and requires a route before counting, faceting and paginating. The [template helper](templates.md#search) uses the visitor's list permissions. Go Search and the [REST endpoint](rest-api.md#search) use public visibility. Protected content remains in the local database so authorized templates can find it. Per-entry rules that cannot be evaluated in list queries stay excluded.

Input is plain text. Up to twelve words must all match, with prefix matching for autocomplete. For suggestions, request a small page and render its titles. Ranking gives more weight to the title, then summary, then body. Engines can differ in tokenization and scoring. Both use language-neutral tokenization. Synonyms expand individual lowercase words in one direction. Vocabulary enables single-character typo tolerance for words of at least four characters using a curated list of up to 1,000 public words.

## Editors

Press Ctrl+K or Cmd+K to find entries, terms, assets and navigation links. The control panel can include drafts. Text fields can opt into control panel indexing in the blueprint editor. Custom field types can supply their own Index callback. Rebuild the control panel index after changing these settings.

Use **Exclude from site search** in Publishing to hide an entry from visitor search. This setting is independent of SEO robots directives. Working copies do not replace live search documents.

## Maintenance

After upgrading an existing installation, run the migration and build the indexes.

```sh
go run . migrate
go run . cms:search:reindex
go run . cms:search:status
```

Use **Tools → Search indexes** to inspect document counts and rebuild one index. This requires permission to configure collections. Counts cover all sites and include protected and scheduled documents. A stale count means stored documents have an older definition. Rebuilds are synchronous transactions. For larger sites run the command during a quiet period.

```sh
go run . cms:search:reindex --index=site --site=default
go run . cms:search:clear --index=site
go run . cms:search:reindex --index=_panel
```

The full `cms:reindex` command also refreshes search. Use `content.Save` for live updates. Rebuild after direct database changes. The importer and demo seeder rebuild automatically.

## Extensions

- Set an index's `Driver` to supply up to 300 ranked entry IDs from a host-managed engine. GoCMS intersects them with current local documents and list permissions before computing totals and paging. Counts apply to that candidate set. The host manages remote synchronization. Keep protected content on trusted infrastructure.
- Call `RegisterSource(handle, source, api)` to supply a separate named index for non-CMS data. The source owns storage, access checks, site filtering, counts and pagination. Its API access is an explicit opt-in.
- Set the registry's `Observe` callback during registration for aggregate analytics. It receives the index, site and visible result count. Count observations with a zero total to monitor unsuccessful searches. The callback runs synchronously and must be safe for concurrent requests. GoCMS stores no visitor search history.
