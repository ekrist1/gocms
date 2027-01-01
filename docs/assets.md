# Assets

## Containers

A container is a library of files on one storage disk. Use several when files need different rules or storage: public images on one, press material on another.

Choose **New container** on the Assets page. It needs permission to configure asset containers.

| Setting | Meaning |
| --- | --- |
| Disk | The Laravel Go disk that holds the files |
| Folder on the disk | Where this container's files are kept |
| Allow uploads, new folders, renaming, moving | What editors may do in the control panel |

Containers on the same disk each need their own folder. The disk and folder can't change once a container has assets.

Removing a container leaves its files on the disk.

## Folders and files

Drop files anywhere on the page to upload them to the open folder. Tick files to move or delete several, or drag them onto a folder. Open a file to rename it, set its title and alternative text, and click the image to set its focal point.

If a name is taken, the new file gets a number: `photo-1.jpg`. Nothing is overwritten.

**Content follows the file.** Moving or renaming updates the entries, terms, globals, revisions and SEO settings that use it. Before you delete a file, its details show where it is used. Deleting it leaves those references broken.

> One exception: references without a container name, inside a Grid, Replicator or similar JSON field, are not updated.

HTML and XML files, and SVG files that contain scripts, are refused because they could run code on your site.

### Files added another way

Use **Configure → Sync with disk**, or run:

```shell
go run . cms:sync-assets --container=images
```

Leave out `--container` to sync all of them.

## Asset fields

Add an `assets` field to a blueprint. **Maximum files** limits how many, and **Container** limits where they come from. Editors can browse, upload or drop files, and drag to reorder them.

The stored value depends on both settings:

| Settings | Stored value |
| --- | --- |
| One file | `"images::team/anna.jpg"` |
| Several files | `["images::team/anna.jpg", "images::team/li.jpg"]` |
| Several files from one container | `["team/anna.jpg", "team/li.jpg"]` |

The last form has no container name. This matches Statamic.

## In templates

```html
{{with cmsAssetMeta .Data.photo}}
<img src="{{cmsAsset $.Data.photo}}" alt="{{.Alt}}" width="{{.Width}}" height="{{.Height}}"
     style="object-position: {{.FocusCSS}}">
{{end}}
```

These functions need a reference with a container name. For a field limited to one container, use `cmsAssetURL`:

```html
{{range .Data.gallery}}<img src="{{cmsAssetURL "images" .}}" alt="">{{end}}
```
