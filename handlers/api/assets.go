package api

import (
	"errors"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/assets"
	"github.com/ekrist1/gocms/models"
)

// AssetsController handles REST API endpoints for Statamic asset containers and S3 assets.
type AssetsController struct {
	DefaultDisk string
	// Access are the handles of the rules that can protect containers.
	Access []string
}

// readable finds the container of a request. Protected ones don't exist for
// those who can't see everything, because the API doesn't ask the rules.
func (c *AssetsController) readable(r *web.Request) (models.AssetContainer, error) {
	container, err := model.Query[models.AssetContainer]().WhereEq("handle", r.PathValue("container")).First(r)
	if err != nil || !container.Protected() {
		return container, err
	}
	all, err := readsAll(r)
	if err == nil && !all {
		err = &web.Error{Status: http.StatusNotFound}
	}
	return container, err
}

// refuses answers a container with a rule that can't protect it.
func (c *AssetsController) refuses(r *web.Request, container *models.AssetContainer) *web.Response {
	if !container.Protected() {
		return nil
	}
	if !slices.Contains(c.Access, container.Settings.V.Access) {
		return ErrorJSON(http.StatusUnprocessableEntity, "There is no access rule for files named "+strconv.Quote(container.Settings.V.Access)+".")
	}
	if err := assets.CheckAccess(r, container); err != nil {
		return assetFailure(err)
	}
	return nil
}

type containerPayload struct {
	Handle   string                        `json:"handle"`
	Title    string                        `json:"title"`
	Disk     string                        `json:"disk"`
	Settings models.AssetContainerSettings `json:"settings"`
}

// assetFailure reports problems the client can fix as 422 responses.
func assetFailure(err error) *web.Response {
	if problem, ok := errors.AsType[assets.Error](err); ok {
		return ErrorJSON(http.StatusUnprocessableEntity, problem.Error())
	}
	return web.Fail(err)
}

func (c *AssetsController) IndexContainers(r *web.Request) *web.Response {
	items, err := model.Query[models.AssetContainer]().OrderBy("title").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	all, err := readsAll(r)
	if err != nil {
		return web.Fail(err)
	}
	if !all {
		items = slices.DeleteFunc(items, models.AssetContainer.Protected)
	}
	return Envelope(items)
}

func (c *AssetsController) ShowContainer(r *web.Request) *web.Response {
	item, err := c.readable(r)
	if err != nil {
		return web.Fail(err)
	}
	return Envelope(item)
}

func (c *AssetsController) StoreContainer(r *web.Request) *web.Response {
	in, err := r.Bind[containerPayload]()
	if err != nil {
		return web.Fail(err)
	}
	in.Title = strings.TrimSpace(in.Title)
	in.Handle = ensureHandle(in.Handle, in.Title)
	if in.Handle == "" || in.Title == "" {
		return ErrorJSON(http.StatusUnprocessableEntity, "handle and title are required")
	}
	if in.Disk == "" {
		in.Disk = c.DefaultDisk
	}
	container := models.AssetContainer{
		Handle:   in.Handle,
		Title:    in.Title,
		Disk:     in.Disk,
		Settings: db.NewJSON(in.Settings),
	}
	if refused := c.refuses(r, &container); refused != nil {
		return refused
	}
	if err := assets.CheckContainer(r, &container); err != nil {
		return assetFailure(err)
	}
	if err := model.Create(r, &container); err != nil {
		return web.Fail(err)
	}
	return CreatedEnvelope(container)
}

func (c *AssetsController) UpdateContainer(r *web.Request) *web.Response {
	container, err := model.Query[models.AssetContainer]().WhereEq("handle", r.PathValue("container")).First(r)
	if err != nil {
		return web.Fail(err)
	}
	in, err := r.Bind[containerPayload]()
	if err != nil {
		return web.Fail(err)
	}
	// Changing where a container with assets keeps its files would orphan them.
	if in.Settings.Root == "" {
		in.Settings.Root = container.Settings.V.Root
	}
	// Leaving the rule out keeps it, so that nothing opens by accident. Send
	// "public" to remove it.
	if in.Settings.Access == "" {
		in.Settings.Access = container.Settings.V.Access
	}
	next := container
	next.Settings = db.NewJSON(in.Settings)
	if disk := strings.TrimSpace(in.Disk); disk != "" {
		next.Disk = disk
	}
	if in.Settings.Access != container.Settings.V.Access || next.Disk != container.Disk {
		if refused := c.refuses(r, &next); refused != nil {
			return refused
		}
	}
	if next.Disk != container.Disk || next.Settings.V.Root != container.Settings.V.Root {
		n, err := model.Query[models.AssetMeta]().WhereEq("container", container.Handle).Count(r)
		if err != nil {
			return web.Fail(err)
		}
		if n > 0 {
			return ErrorJSON(http.StatusUnprocessableEntity, "the disk and root of a container with assets can't change")
		}
		if err := assets.CheckContainer(r, &next); err != nil {
			return assetFailure(err)
		}
	}
	vals := db.Values{"settings": db.NewJSON(in.Settings)}
	if strings.TrimSpace(in.Title) != "" {
		vals["title"] = strings.TrimSpace(in.Title)
	}
	if strings.TrimSpace(in.Disk) != "" {
		vals["disk"] = strings.TrimSpace(in.Disk)
	}
	if err := model.Update(r, &container, vals); err != nil {
		return web.Fail(err)
	}
	return Envelope(container)
}

func (c *AssetsController) DestroyContainer(r *web.Request) *web.Response {
	handle := r.PathValue("container")
	container, err := model.Query[models.AssetContainer]().WhereEq("handle", handle).First(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := assets.DeleteContainer(r, &container); err != nil {
		return web.Fail(err)
	}
	return web.NoContent()
}

// --- Assets inside a container ---

func (c *AssetsController) IndexAssets(r *web.Request) *web.Response {
	handle := r.PathValue("container")
	container, err := c.readable(r)
	if err != nil {
		return web.Fail(err)
	}
	q := model.Query[models.AssetMeta]().WhereEq("container", handle)
	if folder := strings.TrimSpace(r.URL.Query().Get("folder")); folder != "" {
		q = q.WhereEq("folder", strings.Trim(folder, "/"))
	}
	page, err := q.OrderByDesc("updated_at").Paginate(r, r.Page(queryLimit(r, 30)))
	if err != nil {
		return web.Fail(err)
	}
	mapped := page.WithQueryString().Map(func(m models.AssetMeta) assets.AssetView {
		return assets.AssetView{
			AssetMeta: m,
			URL:       assets.OpenURL(r, &container, m.Path),
		}
	})
	return web.JSON(mapped)
}

func (c *AssetsController) ShowAsset(r *web.Request) *web.Response {
	handle := r.PathValue("container")
	assetPath := strings.TrimPrefix(r.PathValue("path"), "/")
	container, err := c.readable(r)
	if err != nil {
		return web.Fail(err)
	}
	meta, err := model.Query[models.AssetMeta]().
		WhereEq("container", handle).
		WhereEq("path", assetPath).
		First(r)
	if err != nil {
		return web.Fail(err)
	}
	return Envelope(assets.AssetView{
		AssetMeta: meta,
		URL:       assets.OpenURL(r, &container, meta.Path),
	})
}

type assetUploadForm struct {
	File   *web.Upload `json:"file"`
	Folder string      `json:"folder"`
	Alt    string      `json:"alt"`
	Title  string      `json:"title"`
}

func (c *AssetsController) UploadAsset(r *web.Request) *web.Response {
	handle := r.PathValue("container")
	container, err := model.Query[models.AssetContainer]().WhereEq("handle", handle).First(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Bind[assetUploadForm]()
	if err != nil {
		return web.Fail(err)
	}
	if form.File == nil {
		return ErrorJSON(http.StatusUnprocessableEntity, "file upload is required")
	}
	f, err := form.File.Open()
	if err != nil {
		return web.Fail(err)
	}
	defer f.Close()

	meta := map[string]any{}
	if form.Alt != "" {
		meta["alt"] = form.Alt
	}
	if form.Title != "" {
		meta["title"] = form.Title
	}

	view, err := assets.Upload(r, &container, form.Folder, form.File.Name, f, form.File.ContentType(), meta)
	if err != nil {
		return assetFailure(err)
	}
	return CreatedEnvelope(view)
}

type presignPayload struct {
	Path        string `json:"path"`
	ContentType string `json:"content_type"`
}

func (c *AssetsController) PresignAsset(r *web.Request) *web.Response {
	handle := r.PathValue("container")
	container, err := model.Query[models.AssetContainer]().WhereEq("handle", handle).First(r)
	if err != nil {
		return web.Fail(err)
	}
	in, err := r.Bind[presignPayload]()
	if err != nil {
		return web.Fail(err)
	}
	signed, err := assets.PresignUpload(r, &container, in.Path, in.ContentType, 15*time.Minute)
	if err != nil {
		return assetFailure(err)
	}
	return Envelope(map[string]any{
		"url":     signed.URL,
		"method":  signed.Method,
		"headers": signed.Header,
	})
}

func (c *AssetsController) UpdateAsset(r *web.Request) *web.Response {
	handle := r.PathValue("container")
	assetPath := strings.TrimPrefix(r.PathValue("path"), "/")
	container, err := model.Query[models.AssetContainer]().WhereEq("handle", handle).First(r)
	if err != nil {
		return web.Fail(err)
	}
	meta, err := model.Query[models.AssetMeta]().
		WhereEq("container", handle).
		WhereEq("path", assetPath).
		First(r)
	if err != nil {
		return web.Fail(err)
	}
	var in struct {
		Data map[string]any `json:"data"`
	}
	if err := r.BindInto(&in); err != nil {
		return web.Fail(err)
	}
	merged := map[string]any{}
	maps.Copy(merged, meta.Data.V)
	if in.Data != nil {
		maps.Copy(merged, in.Data)
	}
	if err := model.Update(r, &meta, db.Values{"data": db.NewJSON(merged)}); err != nil {
		return web.Fail(err)
	}
	return Envelope(assets.AssetView{
		AssetMeta: meta,
		URL:       assets.OpenURL(r, &container, meta.Path),
	})
}

func (c *AssetsController) DestroyAsset(r *web.Request) *web.Response {
	handle := r.PathValue("container")
	assetPath := strings.TrimPrefix(r.PathValue("path"), "/")
	container, err := model.Query[models.AssetContainer]().WhereEq("handle", handle).First(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := assets.Delete(r, &container, assetPath); err != nil {
		return web.Fail(err)
	}
	return web.NoContent()
}

func (c *AssetsController) SyncAssets(r *web.Request) *web.Response {
	handle := r.PathValue("container")
	container, err := model.Query[models.AssetContainer]().WhereEq("handle", handle).First(r)
	if err != nil {
		return web.Fail(err)
	}
	count, err := assets.SyncContainer(r, &container)
	if err != nil {
		return web.Fail(err)
	}
	return Envelope(map[string]any{"synced": count, "container": handle})
}
