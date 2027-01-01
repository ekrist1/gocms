# Deployment and upgrades

## Before you go live

- Set a private `APP_KEY`, `APP_DEBUG=false` and the real `APP_URL`.
- Delete the demo administrator if you ran `cms:seed-demo`.
- Use PostgreSQL and object storage if you run more than one instance, with a session store they share.
- Decide whether the [API should be public](rest-api.md#what-is-public).
- Back up the database and the asset disk together. Content refers to files by path.

## Laravel Cloud

1. Attach a PostgreSQL database.
2. Attach an Object Storage bucket named `s3`, or set `CMS_ASSET_DISK` to its disk name.
3. Add `migrate --force` to the deploy commands.
4. Create an administrator with `cms:make-user`.

## Upgrading

1. Back up the database.
2. Update the package: `go get -u github.com/ekrist1/gocms`.
3. Run `go run . migrate`, then rebuild and restart. The control panel's files are embedded in your program.
4. Compare any views you copied to `resources/views/vendor/cms/` with the new ones.

### Changes with asset folders and containers

- Run the migration. It adds the `asset_folders` table.
- If you copied `layout.html`, `assets.html` or `entry_form.html`, start again from the new versions. The scripts need the new markup.
- The control panel's asset addresses now answer with JSON. Scripts should use the [REST API](rest-api.md) instead.
- HTML and XML files, and SVG files with scripts, are now refused, also through the API.
- Containers on the same disk can no longer share or overlap folders.

### Changes with extensions and roles

- The Blueprints, SEO and Redirects pages now need their permission to open. Before, they were only hidden from the sidebar.
- Users can no longer give others more access than they have, also through the API. An integration that creates administrators needs an administrator's token.
- If you copied `layout.html`, `blueprints.html` or `users.html`, start again from the new versions. The sidebar is now built from `.Nav`, and `.ActiveNav` is gone.

### Entries and terms that didn't store changes

Before this version, changing the slug, date, order, blueprint or publish state of an existing entry was not stored, though its other content was. The same went for a term's slug. Check entries you meant to unpublish, and save them again.

### Asset and blueprint screens

The asset browser, asset field and blueprint builder are now custom elements. If you copied `assets.html`, `blueprints.html` or `entry_form.html`, start again from the new versions. The Alpine components `assetManager`, `assetBrowser`, `assetField` and `builder` are gone.
