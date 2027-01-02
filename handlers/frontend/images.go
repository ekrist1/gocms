package frontend

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"html/template"
	"io/fs"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/storage"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/assets"
	"github.com/ekrist1/gocms/images"
	"github.com/ekrist1/gocms/models"
)

// ImagePath is where resized images are served.
const ImagePath = "/cms-images"

// Larger files are served as they are.
const maxImageFile = 100 << 20

// Resizing takes memory and processor time, so visitors take turns.
var resizing = make(chan struct{}, 2)

// Sizes for the Control Panel. Presets of a site can't have these names.
const (
	PanelThumb   = "~thumb"
	PanelPreview = "~preview"
)

var panelPresets = images.Presets{
	PanelThumb:   {Width: 480, Height: 360, Fit: images.Crop},
	PanelPreview: {Width: 1200, Height: 1200},
}

func (c *Controller) imagePreset(name string) (images.Preset, bool) {
	if p, ok := panelPresets[name]; ok {
		return p, true
	}
	p, ok := c.Images[name]
	return p, ok
}

// AssetImage returns the address of an asset in a size for the Control Panel, or
// its own address if it can't be resized.
func (c *Controller) AssetImage(ctx context.Context, container *models.AssetContainer, a *models.AssetMeta, preset string) string {
	if !canResize(a) {
		return assets.OpenURL(ctx, container, a.Path)
	}
	return c.imageURL(ctx, a, assets.IsPublic(ctx, container, a.Path), preset, 0)
}

// canResize leaves out SVG, which has no size, and GIF, which may be animated.
func canResize(a *models.AssetMeta) bool {
	return a.ID > 0 && (a.MimeType == "image/jpeg" || a.MimeType == "image/png" || a.MimeType == "image/webp")
}

func sign(ctx context.Context, parts ...any) string {
	mac := hmac.New(sha256.New, []byte(config.From(ctx).App.Key))
	fmt.Fprintf(mac, "%#v", parts) // %q would make large numbers the same
	return hex.EncodeToString(mac.Sum(nil)[:16])
}

// imageKey names one version of an image. It changes with everything that the
// result depends on, so browsers can keep what they have. Moving the file isn't
// one of those.
func (c *Controller) imageKey(ctx context.Context, a *models.AssetMeta, p images.Preset, width int) string {
	var modified int64
	if a.LastModified != nil {
		modified = a.LastModified.UnixMicro()
	}
	focus := ""
	if p.Fit == images.Crop {
		focus = a.FocusCSS()
	}
	return sign(ctx, "image", a.ID, a.Size, modified, focus, p.Width, p.Height, p.Fit, p.Quality, width, c.ImageDriver.Type())
}

// imageProof shows that GoCMS gave out an address, whatever has changed since.
// Without it, people could go through the numbers of assets and see images that
// no page shows, also those in a bucket that is private.
func imageProof(ctx context.Context, id int64, preset string, width int) string {
	return sign(ctx, "address", id, preset, width)
}

// imageURL is the address of an image. Those in private containers work for one
// to two hours, like the addresses of the files themselves.
func (c *Controller) imageURL(ctx context.Context, a *models.AssetMeta, public bool, preset string, width int) string {
	p, _ := c.imagePreset(preset)
	signature, query := c.imageKey(ctx, a, p, width), ""
	if public {
		signature = imageProof(ctx, a.ID, preset, width) + signature
	} else {
		// On the hour, so that pages give the same address for a while.
		expires := strconv.FormatInt(time.Now().Truncate(time.Hour).Add(2*time.Hour).Unix(), 10)
		signature, query = sign(ctx, "private", signature, expires), "?expires="+expires
	}
	_, kind, _ := strings.Cut(c.ImageDriver.Type(), "/")
	return fmt.Sprintf("%s/%s/%d/%s/%d/%s.%s%s", ImagePath, signature, a.ID, preset, width, url.PathEscape(a.Filename), kind, query)
}

// Image serves an image in one of the presets, and makes it the first time.
func (c *Controller) Image(r *web.Request) *web.Response {
	notFound := web.Abort(http.StatusNotFound)
	id, err := strconv.ParseInt(r.PathValue("asset"), 10, 64)
	width, widthErr := strconv.Atoi(r.PathValue("width"))
	name := r.PathValue("preset")
	preset, ok := c.imagePreset(name)
	if err != nil || widthErr != nil || !ok || !preset.Allows(width) {
		return notFound
	}
	asset, err := model.Find[models.AssetMeta](r, id)
	if err != nil {
		return web.Fail(err)
	}
	if !canResize(&asset) {
		return notFound
	}
	container, err := model.Query[models.AssetContainer]().WhereEq("handle", asset.Container).First(r)
	if err != nil {
		return web.Fail(err)
	}

	key, signature := c.imageKey(r, &asset, preset, width), r.PathValue("signature")
	caching := "public, max-age=31536000, immutable"
	if assets.IsPublic(r, &container, asset.Path) {
		proof := imageProof(r, asset.ID, name, width)
		if len(signature) != len(proof)+len(key) || !hmac.Equal([]byte(signature[:len(proof)]), []byte(proof)) {
			return notFound
		}
		if signature[len(proof):] != key {
			// The image has changed since the page was made.
			return web.Redirect(c.imageURL(r, &asset, true, name, width)).WithHeader("Cache-Control", "no-store")
		}
	} else {
		expires := r.URL.Query().Get("expires")
		until, _ := strconv.ParseInt(expires, 10, 64)
		left := until - time.Now().Unix()
		if left <= 0 || !hmac.Equal([]byte(signature), []byte(sign(r, "private", key, expires))) {
			return notFound
		}
		caching = fmt.Sprintf("private, max-age=%d", left)
	}

	disk := assets.DiskFor(r, &container)
	stored := assets.MadeFrom(asset.ID) + "/" + key
	data, err := disk.GetWithLimit(r, stored, maxImageFile)
	if errors.Is(err, fs.ErrNotExist) {
		data, err = c.makeImage(r, disk, stored, &container, &asset, images.Job{Preset: preset, Width: width})
		if errors.Is(err, fs.ErrNotExist) {
			return notFound
		}
		if r.Context().Err() != nil {
			return web.Fail(err)
		}
		if err != nil {
			if !errors.Is(err, images.ErrUnsupported) {
				laravel.Report(r, fmt.Errorf("resize %s::%s: %w", asset.Container, asset.Path, err))
			}
			// The page is better off with the original than without an image.
			return web.Redirect(assets.OpenURL(r, &container, asset.Path)).WithHeader("Cache-Control", "private, max-age=300")
		}
	}
	if err != nil {
		return web.Fail(err)
	}
	return web.Text(string(data)).
		WithHeader("Content-Type", c.ImageDriver.Type()).
		WithHeader("X-Content-Type-Options", "nosniff").
		WithHeader("Cache-Control", caching)
}

func (c *Controller) makeImage(ctx context.Context, disk *storage.Disk, stored string, container *models.AssetContainer, asset *models.AssetMeta, job images.Job) ([]byte, error) {
	select {
	case resizing <- struct{}{}:
		defer func() { <-resizing }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	// Someone else may have made it while this request waited.
	if data, err := disk.GetWithLimit(ctx, stored, maxImageFile); err == nil {
		return data, nil
	}
	source, err := disk.GetWithLimit(ctx, assets.ObjectKey(container, asset.Path), maxImageFile)
	if err != nil {
		return nil, err
	}
	job.FocusX, job.FocusY = asset.FocusPoint()
	result, err := c.ImageDriver.Resize(source, job)
	if err != nil {
		return nil, err
	}
	if err := disk.Put(ctx, stored, result.Data); err != nil {
		laravel.Report(ctx, err) // the visitor can still have it
	}
	// Files that were synced have no size yet, and older photos may have it sideways.
	w, h := int64(result.SourceWidth), int64(result.SourceHeight)
	if asset.Width == nil || asset.Height == nil || *asset.Width != w || *asset.Height != h {
		if err := model.Update(ctx, asset, db.Values{"width": &w, "height": &h}); err != nil {
			laravel.Report(ctx, err)
		}
	}
	return result.Data, nil
}

// MakeProgress tells what MakeImages did.
type MakeProgress struct{ Made, Kept, Removed, Failed int }

// MakeImages makes the images of containers that don't exist yet, in every
// preset. It removes those that are no longer used, such as from an earlier
// preset or focal point. failed is told about each image that can't be made.
func (c *Controller) MakeImages(ctx context.Context, containers []models.AssetContainer, failed func(ref string, err error)) (MakeProgress, error) {
	var done MakeProgress
	byDisk := map[string][]*models.AssetContainer{}
	for i := range containers {
		byDisk[containers[i].Disk] = append(byDisk[containers[i].Disk], &containers[i])
	}
	for _, name := range slices.Sorted(maps.Keys(byDisk)) {
		disk := assets.DiskFor(ctx, byDisk[name][0])
		there := map[int64]map[string]bool{}
		for file, err := range disk.AllFiles(ctx, assets.MadeImages) {
			if err != nil {
				return done, err
			}
			if id, ok := assets.MadeID(file); ok {
				if there[id] == nil {
					there[id] = map[string]bool{}
				}
				there[id][file] = true
			}
		}
		for _, container := range byDisk[name] {
			for asset, err := range model.Query[models.AssetMeta]().WhereEq("container", container.Handle).LazyByID(ctx, 200) {
				if err != nil {
					return done, err
				}
				used, err := c.makeAll(ctx, disk, container, &asset, there[asset.ID], &done)
				if ctx.Err() != nil {
					return done, ctx.Err()
				}
				if err != nil {
					done.Failed++
					failed(asset.Container+"::"+asset.Path, err)
				}
				for file := range used {
					delete(there[asset.ID], file)
				}
				if err := c.removeMade(ctx, disk, there[asset.ID], &done); err != nil {
					return done, err
				}
				delete(there, asset.ID)
			}
		}
		// What is left belongs to other containers, or to assets that are gone.
		for ids := range slices.Chunk(slices.Collect(maps.Keys(there)), 500) {
			known, err := model.Query[models.AssetMeta]().WhereIn("id", ids).Pluck[int64](ctx, "id")
			if err != nil {
				return done, err
			}
			for _, id := range ids {
				if !slices.Contains(known, id) {
					if err := c.removeMade(ctx, disk, there[id], &done); err != nil {
						return done, err
					}
				}
			}
		}
	}
	return done, nil
}

// makeAll makes the images of one asset, and returns the files that are in use.
func (c *Controller) makeAll(ctx context.Context, disk *storage.Disk, container *models.AssetContainer, asset *models.AssetMeta, there map[string]bool, done *MakeProgress) (map[string]bool, error) {
	used := map[string]bool{}
	if !canResize(asset) {
		return used, nil
	}
	var problem error
	use := func(preset images.Preset, width int) {
		stored := assets.MadeFrom(asset.ID) + "/" + c.imageKey(ctx, asset, preset, width)
		used[stored] = true
		if there[stored] {
			done.Kept++
		} else if problem == nil {
			// After one failure, the others would fail in the same way.
			if _, problem = c.makeImage(ctx, disk, stored, container, asset, images.Job{Preset: preset, Width: width}); problem == nil {
				done.Made++
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(panelPresets)) {
		use(panelPresets[name], 0)
	}
	for _, name := range slices.Sorted(maps.Keys(c.Images)) {
		preset := c.Images[name]
		use(preset, 0)
		// The size is known by now, since making an image stores it.
		if asset.Width != nil && asset.Height != nil && *asset.Width > 0 && *asset.Height > 0 {
			for _, width := range preset.Widths(int(*asset.Width), int(*asset.Height)) {
				use(preset, width)
			}
		}
	}
	if errors.Is(problem, images.ErrUnsupported) {
		problem = nil
	}
	return used, problem
}

func (c *Controller) removeMade(ctx context.Context, disk *storage.Disk, files map[string]bool, done *MakeProgress) error {
	if len(files) == 0 {
		return nil
	}
	done.Removed += len(files)
	return disk.DeleteMany(ctx, slices.Collect(maps.Keys(files)))
}

func (a *Asset) preset(name string) (images.Preset, error) {
	preset, ok := a.s.c.Images[name]
	if !ok {
		return preset, fmt.Errorf("there is no image preset %q; add it to Images in the GoCMS configuration", name)
	}
	return preset, nil
}

// ImageURL returns the address of the image in a preset. Files that can't be
// resized, such as SVG and GIF, keep their own address. It is empty if the
// visitor may not see the image.
func (a *Asset) ImageURL(preset string) (string, error) {
	if _, err := a.preset(preset); err != nil {
		return "", err
	}
	if ok, err := a.Allowed(); err != nil || !ok {
		return "", err
	}
	if !canResize(&a.AssetMeta) {
		return a.URL, nil
	}
	return a.s.c.imageURL(a.s.ctx, &a.AssetMeta, a.public, preset, 0), nil
}

var attributeName = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// Picture returns an img element for the image in a preset, with other widths
// for browsers to choose from. Attributes follow as names and values, and
// replace its own. It is empty for files that aren't images, and for those that
// the visitor may not see.
func (a *Asset) Picture(preset string, attributes ...string) (template.HTML, error) {
	p, err := a.preset(preset)
	if err != nil {
		return "", err
	}
	if len(attributes)%2 != 0 {
		return "", errors.New("Picture: each attribute needs a name and a value")
	}
	if !a.IsImage() {
		return "", nil
	}
	if ok, err := a.Allowed(); err != nil || !ok {
		return "", err
	}
	own := map[string]string{"src": a.URL, "alt": a.Alt(), "loading": "lazy", "decoding": "async"}
	for i := 0; i < len(attributes); i += 2 {
		if !attributeName.MatchString(attributes[i]) {
			return "", fmt.Errorf("Picture: %q is not an attribute name", attributes[i])
		}
		own[attributes[i]] = attributes[i+1]
	}
	set := func(name, value string) {
		if _, ok := own[name]; !ok {
			own[name] = value
		}
	}
	known := a.Width != nil && a.Height != nil && *a.Width > 0 && *a.Height > 0
	if canResize(&a.AssetMeta) {
		address := func(width int) string { return a.s.c.imageURL(a.s.ctx, &a.AssetMeta, a.public, preset, width) }
		replaced := own["src"] != a.URL
		if !replaced {
			own["src"] = address(0)
		}
		if known {
			w, h := p.Size(int(*a.Width), int(*a.Height), 0)
			set("width", strconv.Itoa(w))
			set("height", strconv.Itoa(h))
			if widths := p.Widths(int(*a.Width), int(*a.Height)); len(widths) > 0 && !replaced {
				srcset := fmt.Sprintf("%s %dw", address(0), w)
				for _, width := range widths {
					srcset += fmt.Sprintf(", %s %dw", address(width), width)
				}
				set("srcset", srcset)
				sizes := fmt.Sprintf("(max-width: %dpx) 100vw, %dpx", w, w)
				if own["loading"] == "lazy" {
					// Newer browsers then use the width that the image has on the page.
					sizes = "auto, " + sizes
				}
				set("sizes", sizes)
			}
		}
	} else if known {
		set("width", strconv.FormatInt(*a.Width, 10))
		set("height", strconv.FormatInt(*a.Height, 10))
	}
	return element("img", own), nil
}

func element(tag string, attributes map[string]string) template.HTML {
	var out strings.Builder
	out.WriteString("<" + tag)
	// sizes and srcset come first, since browsers may start loading at src.
	first := []string{"loading", "sizes", "srcset", "src", "alt", "width", "height"}
	write := func(name string) {
		if value, ok := attributes[name]; ok {
			fmt.Fprintf(&out, ` %s="%s"`, name, html.EscapeString(value))
			delete(attributes, name)
		}
	}
	for _, name := range first {
		write(name)
	}
	for _, name := range slices.Sorted(maps.Keys(attributes)) {
		write(name)
	}
	out.WriteString(">")
	return template.HTML(out.String())
}
