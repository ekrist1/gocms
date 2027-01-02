# Importing from Statamic

```shell
go run . migrate
go run . cms:import-statamic --path=/path/to/statamic-site --dry-run
go run . cms:import-statamic --path=/path/to/statamic-site
go run . cms:doctor
go run . cms:reindex
```

This reads collections, entries, trees, menus, taxonomies, terms, globals, blueprints, fieldsets, asset containers, users, roles and groups from the project's `content`, `resources` and `users` folders. The importer runs in a transaction. An error rolls back every database write. A dry run executes the same import and always rolls it back.

**Files are not copied.** Copy them to the container's disk, check its disk and folder under **Assets → Configure**, and then run `go run . cms:sync-assets`.

Check these afterwards:

- **Templates.** Antlers and Blade don't run here. Rewrite them as [Go templates](templates.md).
- **Routes.** `{slug}` and `{{ slug }}` work. Other Antlers expressions don't.
- **Protected content.** `protect` is kept as the name of a rule. Nobody can see the content until you add [a rule](content-access.md) with that name.
- **Custom field types** and custom sets need your own code.
- **Array and Table fields** are kept but edited as JSON. Replicator, Grid and Group fields have forms.
- **Passwords are not imported.** Set a new one for each user with `PUT /api/cms/users/{user}`. Existing users keep their local password.
- **Addresses.** Compare the sitemap with the old one and add redirects for what changed.

Menus are imported for the default site. Links with an address GoCMS can't use, such as one that doesn't start with `/`, show as headings until you correct them.

Conditional fields and collaborative editing are not supported.
