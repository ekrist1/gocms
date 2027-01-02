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

### Content services and extensions

- Migration 13 adds entry versions, search and reference indexes, and individual SEO report results. After migrating, run `go run . cms:doctor` and `go run . cms:reindex`. The latter rebuilds derived data. Use `--migrate` only when you explicitly intend to run installed field converters.
- Review `CMS_API_PUBLIC_READ`. Anonymous delivery is off by default. If you enable it, check the [visible fields and SEO mappings](rest-api.md#what-is-public). Give management integrations a token with the required permissions.
- Update customized entry forms to include the current entry version. SEO inputs now use `extension[seo][key]` and the preview query is `?component=seo`. Update any copied dashboard and listing templates to render the registered components and pagination.
- Rebuild and restart the web application and queue workers together. Run a new SEO report and check the sitemap on each configured host.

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

### Template and layout selection

- A collection's or taxonomy's `layout` setting is now used. It was stored but ignored before, also for content imported from Statamic. If a view with that name exists and shows `.Content`, pages will use it.
- To choose a template and layout in the control panel, [list them](templates.md#let-people-choose). If you copied `entries.html`, `entry_form.html` or `frontend/layout.html`, add the changes to your copies.

### Entries in templates

- `cmsCollection`, `cmsEntry`, term pages and the sitemap no longer include entries that their collection hides as scheduled or expired.
- Entries in templates now have `.Fields`. Everything they had before still works. If your own template functions take entries from these lists, they now receive `*frontend.Entry`, which contains the `models.Entry`.

### Scheduled entries in the API

Without a token, the API no longer returns entries that their collection hides as scheduled or expired, and a collection's tree leaves out those entries and drafts. An integration that needs them must send a token.

### Field types

- **Damaged values:** saving an entry in the control panel used to turn some values into text, even if nothing was changed. This affected lists and objects in `users` fields and in types GoCMS doesn't know, and numbers in `range` fields. Values that are already damaged aren't repaired. Check entries that use such fields.
- Lists and objects in these fields are now edited as JSON, or kept unchanged if the type isn't installed.
- If you have overridden `layout.html`, `entry_form.html` or `blueprints.html`, start again from the new versions. Otherwise custom field types won't work.

### Navigation

- Roles need `edit navigation` to change menus, and `configure navigation` to create and delete them. Add these to the roles that should have them.
- The built-in public layout prints the menu `main` if there is one.
- If a package of yours has a control panel page at `/navigation` or `/entry-search`, move it. GoCMS uses these addresses now, and `/term-search`.

### New control panel design

- The control panel has a new design, and its font is now Schibsted Grotesk. `geist.woff2` is no longer included.
- If you have overridden any view in `cp`, compare it with the new version. `layout.html`, `login.html` and `dashboard.html` were rewritten.
- The top bar is only there on small screens or when the sidebar is hidden. Search, the link to the site, the theme and log out are in the sidebar.
- Entries and terms are now chosen with a search field. Add `cms-relation-field` to your copy of `entry_form.html` if you have one. `max_items` is now a limit in the form for these fields.
- Styles of your own for the control panel should use the [design's variables](extending.md#the-panels-design). `--shadow` is gone.

### Forms for groups, rows and blocks

- Group, Grid and Replicator fields now have forms instead of JSON, and `checkboxes` fields have real checkboxes. If you copied `entry_form.html`, start again from the new version.
- Validation rules and the checks of custom field types now apply inside these fields and in rich text sets, also through the API. An entry that was accepted before can be refused until its nested values are corrected, including one with a required field in an empty group.

### Full-width lists in the control panel

- If you copied `collections.html`, `globals.html`, `redirects.html`, `seo.html`, `taxonomies.html`, `terms.html`, `navigation.html`, `users.html` or `roles.html`, start again from the new versions. Each global set and role now has its own page, `global_edit.html` and `role_edit.html`.
- Saving a global set returns to that set's page instead of the list.
- The redirect form now refuses rules that can't work, such as an invalid pattern or a missing destination. Existing rules keep working as they did, and the API accepts what it did before.

### Blueprints for terms and globals

- If a taxonomy or global set already has a blueprint, for example from a Statamic import, its form is now used in the control panel. The blueprint's rules also apply through the API, so a term or set that was accepted before can be refused until it's corrected.
- If you copied `entry_form.html` or `terms.html`, start again from the new versions. The fields themselves are now in `fields.html`, which entries, terms and globals share.
- `cmsTaxonomy` now returns terms with `.Fields`. Everything else on them works as before.
- Slugs and handles made from a title now convert letters such as æ, ø and é instead of leaving them out. Existing ones don't change.

### Sets

- Sets can now be shown by a view such as `sets/video.html`. If your application already has views in a `sets` folder, check that none of them has the name of a set.
- If you copied `blueprints.html`, add the `shown-sets` attribute from the new version.
- Your own sets now come before the built-in ones in the `/` menu.

### Shared sets

Run the migrations: shared sets have a table of their own, `shared_sets`.

### Image sizes

- Templates and rich text can now show images in [smaller sizes](assets.md#image-sizes). Your pages don't change until you add presets and use them.
- The control panel makes smaller versions of images itself. The first visit to a folder with many large photos takes longer, while they are made. Run `go run . cms:make-images` after upgrading to [make them in advance](assets.md#make-them-in-advance).
- GoCMS keeps the images it makes in a folder named `.gocms` at the top of each disk. Files of your own in a folder with that name are no longer synced.
- The stored width and height of a photo are now those it's shown with. Photos that were uploaded before are corrected the first time they're resized.

### UI-SDK on your pages

- UI-SDK's components now get their own borders and spacing on pages with GoCMS's layout. If you copied `views/frontend/layout.html`, take over how the new version loads the stylesheet.

### Sign-in and protected content

- Run the migrations. They add two-factor sign-in, `cms_tokens` and the access of entries.
- **Everyone signs in again**, because the control panel now has a session of its own.
- **Create new API tokens.** The old ones stop working. Reading drafts through the API now needs a token from a user with `access cp`.
- The `RegisterAuth` option is gone, and its environment variable. GoCMS no longer adds `auth.Session` to your application, and the route name `login` is yours. If your own pages use GoCMS's users, add `auth.Session` with its `models.User` yourself.
- If you copied `layout.html`, `login.html`, `users.html`, `entries.html` or `entry_form.html`, start again from the new versions.
