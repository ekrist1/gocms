# Assets

## Containers

A container is a library of files on one storage disk. Use several when files need different rules or storage: public images on one, press material on another.

Choose **New container** on the Assets page. It needs permission to configure asset containers.

| Setting | Meaning |
| --- | --- |
| Disk | The Laravel Go disk that holds the files |
| Folder on the disk | Where this container's files are kept |
| Who can open the files | [Access rules and groups](content-access.md#protect-files), if your application has any. They need a private disk |
| Allow uploads, new folders, renaming, moving | What editors may do in the control panel |

Containers on the same disk each need their own folder. The disk and folder can't change once a container has assets.

Removing a container leaves its files on the disk.

## Folders and files

Drop files anywhere on the page to upload them to the open folder. Tick files to move or delete several, or drag them onto a folder. Open a file to rename it, set its title and alternative text, and click the image to set its focal point.

If a name is taken, the new file gets a number: `photo-1.jpg`. Nothing is overwritten.

**Content follows the file.** Moving or renaming updates the entries, terms, globals, revisions and SEO settings that use it. Before you delete a file, its details show where it is used. Deleting it leaves those references broken.

> One exception: references without a container name, inside a Grid, Replicator or similar field, are not updated.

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

## Image sizes

Name the sizes that your templates need when you install GoCMS:

```go
import "github.com/ekrist1/gocms/images"

gocms.New(func(cfg *gocms.Config) {
	cfg.Images = images.Presets{
		"card": {Width: 600, Height: 400, Fit: images.Crop},
		"hero": {Width: 1600},
	}
})
```

| Setting | Meaning |
| --- | --- |
| `Width`, `Height` | In pixels, up to 5000. With one of them, the other follows the image's shape |
| `Fit` | `images.Crop` fills both sides and cuts around the focal point. Without it, the whole image fits within them |
| `Quality` | 1 to 100. The default is 78 |

Then print an image in one of them:

```html
{{with .Fields.photo}}{{.Picture "card"}}{{end}}
```

`Picture` gives an `<img>` with the alternative text, its size, lazy loading, and several widths, so that a phone downloads a smaller file than a large screen. Add attributes as names and values. Load an image at the top of the page at once:

```html
{{with .Fields.photo}}{{.Picture "hero" "class" "rounded" "loading" "eager"}}{{end}}
```

Use `"sizes"` if the image is much narrower than the screen on phones, and `{{.ImageURL "card"}}` if you only need the address. A preset that doesn't exist is an error.

### In rich text

Name a preset for the images in rich text and in the built-in `image` set. Without it, they show the original files:

```go
cfg.RichTextImage = "content"
```

Choose one without cropping that is as wide as your text, such as `"content": {Width: 800}`. In the view of a set of your own, use `.Picture` on its fields: `{{with .Fields.photo}}{{.Picture "card"}}{{end}}`.

### What to expect

- **JPEG, PNG and WebP** become WebP. SVG, GIF and animated WebP files are used as they are. Images are never enlarged.
- **Photos** are turned the right way up and keep their colours. Hidden details, such as where a photo was taken, are left out. The original file still has them.
- **Each size is made the first time someone asks for it**, and kept in the `.gocms` folder on the container's disk. Changing the image, the preset, or the focal point of a cropped image gives it a new address.
- **Addresses can't be guessed.** Only those that your pages or the control panel have shown will work.
- **Images in private containers** get addresses that stop working after one to two hours. This needs a private local or Laravel Cloud disk. GoCMS can't tell whether an S3 bucket is private, so there the addresses keep working. Don't show images from a private S3 bucket on a public page.
- **Images over 50 megapixels or 100 MB** aren't resized. The page shows the original, and the error is reported. Two images are resized at a time, and each can take about 300 MB of memory if the photo is very large.
- **The control panel** uses smaller versions of its own in the asset library, fields and editor, also if you have no presets.

### Make them in advance

To spare the first visitor the wait, for example after an import or when you add a preset, run:

```shell
go run . cms:make-images
```

It makes every size that is missing, one at a time, and deletes those that are no longer used, such as from an old preset or focal point. Add `--container=images` for one container. An image that can't be resized gives a warning. With many large photos it can take a while, so run it in the background.

Deleting or replacing an asset deletes its sizes too. Moving or renaming keeps them. You can also empty `.gocms/images` on the disk at any time, and the sizes are made again when they're needed.

To make images in another way, such as with libvips, set `cfg.ImageDriver` to your own `images.Driver`.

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
