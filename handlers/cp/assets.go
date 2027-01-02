package cp

import (
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"path"
	"regexp"
	"slices"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/assets"
	"github.com/ekrist1/gocms/handlers/frontend"
	"github.com/ekrist1/gocms/models"
)

// assetItem is the form of an asset that the browser, pickers and editor use.
type assetItem struct {
	ID     int64  `json:"id"`
	Ref    string `json:"ref"`
	Path   string `json:"path"`
	Folder string `json:"folder"`
	Name   string `json:"name"`
	Stem   string `json:"stem"`
	Ext    string `json:"ext"`
	Mime   string `json:"mime"`
	Size   int64  `json:"size"`
	Width  *int64 `json:"width"`
	Height *int64 `json:"height"`
	Title  string `json:"title"`
	Alt    string `json:"alt"`
	Focus  string `json:"focus"`
	URL    string `json:"url"`
	// Thumb and Preview are smaller versions, or the same as URL.
	Thumb    string `json:"thumb"`
	Preview  string `json:"preview"`
	Image    bool   `json:"image"`
	Modified string `json:"modified"`
}

func (c *Controller) assetItem(r *web.Request, container *models.AssetContainer, m models.AssetMeta) assetItem {
	return assetItem{
		ID: m.ID, Ref: container.Handle + "::" + m.Path, Path: m.Path, Folder: m.Folder, Name: m.Basename,
		Stem: m.Filename, Ext: m.Extension, Mime: m.MimeType, Size: m.Size, Width: m.Width, Height: m.Height,
		Title: m.Title(), Alt: m.Alt(), Focus: m.Focus(), URL: assets.OpenURL(r, container, m.Path), Image: m.IsImage(),
		Thumb: c.AssetImage(r, container, &m, frontend.PanelThumb), Preview: c.AssetImage(r, container, &m, frontend.PanelPreview),
		Modified: m.UpdatedAt.Format("Jan 2, 2006"),
	}
}

type containerItem struct {
	Handle   string                        `json:"handle"`
	Title    string                        `json:"title"`
	Disk     string                        `json:"disk"`
	Settings models.AssetContainerSettings `json:"settings"`
	Count    int                           `json:"count"`
}

func (c *Controller) containers(r *web.Request) ([]models.AssetContainer, error) {
	containers, err := model.Query[models.AssetContainer]().OrderBy("title").Get(r)
	if err != nil || len(containers) > 0 {
		return containers, err
	}
	// Start with one container, so that uploads work without any setup.
	def := models.AssetContainer{Handle: "assets", Title: "Assets", Disk: c.DefaultDisk, Settings: db.NewJSON(models.AssetContainerSettings{
		AllowUploads: true, AllowDownloading: true, AllowRenaming: true, AllowMoving: true, CreateFolders: true,
	})}
	err = model.Create(r, &def)
	return []models.AssetContainer{def}, err
}

func findContainer(r *web.Request, handle string) (*models.AssetContainer, error) {
	c, err := model.Query[models.AssetContainer]().WhereEq("handle", handle).First(r)
	return &c, err
}

func assetProblem(message string) *web.Response {
	return web.JSON(map[string]string{"message": message}).WithStatus(http.StatusUnprocessableEntity)
}

func assetFailure(err error) *web.Response {
	if problem, ok := errors.AsType[assets.Error](err); ok {
		return assetProblem(problem.Error())
	}
	return web.Fail(err)
}

type AssetsPage struct {
	LayoutData
	Disks string
	// Privacy tells which disks can hold protected files, and Rules who may see them.
	Privacy, Rules string
}

func (c *Controller) AssetsIndex(r *web.Request) *web.Response {
	disks := slices.Sorted(maps.Keys(config.From(r).Filesystems.Disks))
	privacy := map[string]assets.Privacy{}
	for _, disk := range disks {
		privacy[disk] = assets.PrivacyOf(r, disk)
	}
	rules, err := c.Access.Choices(r, true, "")
	if err != nil {
		return web.Fail(err)
	}
	page := AssetsPage{LayoutData: c.layout(r, "Assets")}
	for to, v := range map[*string]any{&page.Disks: disks, &page.Privacy: privacy, &page.Rules: rules} {
		b, err := json.Marshal(v)
		if err != nil {
			return web.Fail(err)
		}
		*to = string(b)
	}
	return web.View("cms::cp.assets", page)
}

const assetsPerPage = 48

// AssetsBrowse lists one folder, or searches a whole container.
func (c *Controller) AssetsBrowse(r *web.Request) *web.Response {
	all, err := c.containers(r)
	if err != nil {
		return web.Fail(err)
	}
	query := r.URL.Query()
	active := &all[0]
	if handle := query.Get("container"); handle != "" {
		i := slices.IndexFunc(all, func(c models.AssetContainer) bool { return c.Handle == handle })
		if i < 0 {
			return web.JSON(map[string]string{"message": "That asset container no longer exists."}).WithStatus(http.StatusNotFound)
		}
		active = &all[i]
	}
	folders, err := assets.Folders(r, active)
	if err != nil {
		return web.Fail(err)
	}
	folder := strings.Trim(query.Get("folder"), "/")
	if folder != "" && !slices.Contains(folders, folder) {
		folder = ""
	}

	q := model.Query[models.AssetMeta]().WhereEq("container", active.Handle)
	if search := strings.TrimSpace(query.Get("q")); search != "" {
		like := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(strings.ToLower(search)) + "%"
		q = q.WhereRaw(`(LOWER(path) LIKE ? ESCAPE '\' OR LOWER(COALESCE(data->>'alt', '')) LIKE ? ESCAPE '\' OR LOWER(COALESCE(data->>'title', '')) LIKE ? ESCAPE '\')`, like, like, like)
	} else {
		q = q.WhereEq("folder", folder)
	}
	if query.Get("type") == "image" {
		q = q.WhereLike("mime_type", "image/%", true)
	}
	total, err := q.Count(r)
	if err != nil {
		return web.Fail(err)
	}
	switch query.Get("sort") {
	case "newest":
		q = q.OrderByDesc("created_at")
	case "size":
		q = q.OrderByDesc("size")
	default:
		q = q.OrderByRaw("LOWER(basename)")
	}
	page := max(1, r.Page(assetsPerPage).Number)
	rows, err := q.OrderBy("id").ForPage(page, assetsPerPage).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	items := make([]assetItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, c.assetItem(r, active, row))
	}
	summaries := make([]containerItem, 0, len(all))
	for _, item := range all {
		n, err := model.Query[models.AssetMeta]().WhereEq("container", item.Handle).Count(r)
		if err != nil {
			return web.Fail(err)
		}
		summaries = append(summaries, containerItem{item.Handle, item.Title, item.Disk, item.Settings.V, n})
	}
	can := c.layout(r, "").Can
	return web.JSON(map[string]any{
		"containers": summaries, "container": active.Handle, "folder": folder, "folders": folders,
		"assets": items, "total": total, "page": page, "pages": max(1, (total+assetsPerPage-1)/assetsPerPage),
		"maxUpload": c.MaxUpload,
		"can": map[string]bool{
			"upload": can("upload assets"), "edit": can("edit assets"),
			"delete": can("delete assets"), "configure": can("configure asset containers"),
		},
	}).WithHeader("Cache-Control", "no-store")
}

func (c *Controller) AssetUpload(r *web.Request) *web.Response {
	var form struct {
		Container string      `json:"container"`
		Folder    string      `json:"folder"`
		File      *web.Upload `json:"file"`
	}
	if err := r.BindInto(&form); err != nil {
		return web.Fail(err)
	}
	if form.File == nil {
		return assetProblem("Choose a file to upload.")
	}
	all, err := c.containers(r)
	if err != nil {
		return web.Fail(err)
	}
	container := &all[0]
	if form.Container != "" {
		if container, err = findContainer(r, form.Container); err != nil {
			return web.Fail(err)
		}
	}
	if !container.Settings.V.AllowUploads {
		return assetProblem("Uploads are switched off for this container.")
	}
	name, err := assets.AvailableName(r, container, form.Folder, form.File.Name)
	if err != nil {
		return assetFailure(err)
	}
	f, err := form.File.Open()
	if err != nil {
		return web.Fail(err)
	}
	defer f.Close()
	view, err := assets.Upload(r, container, form.Folder, name, f, form.File.ContentType(), nil)
	if err != nil {
		return assetFailure(err)
	}
	return web.JSON(c.assetItem(r, container, view.AssetMeta)).WithStatus(http.StatusCreated)
}

var focalPoint = regexp.MustCompile(`^(\d{1,3}-\d{1,3}(-\d+(\.\d+)?)?)?$`)

// AssetSave updates an asset's details, and renames the file if its name changed.
func (c *Controller) AssetSave(r *web.Request) *web.Response {
	meta, err := model.Find[models.AssetMeta](r, r.PathValue("asset"))
	if err != nil {
		return web.Fail(err)
	}
	container, err := findContainer(r, meta.Container)
	if err != nil {
		return web.Fail(err)
	}
	var form struct {
		Name  string `json:"name"`
		Title string `json:"title"`
		Alt   string `json:"alt"`
		Focus string `json:"focus"`
	}
	if err := r.BindInto(&form); err != nil {
		return web.Fail(err)
	}
	if !focalPoint.MatchString(strings.TrimSpace(form.Focus)) {
		return assetProblem("Use a focal point like 50-50.")
	}
	if stem := strings.TrimSpace(form.Name); stem != "" && stem != meta.Filename {
		if !container.Settings.V.AllowRenaming {
			return assetProblem("Renaming is switched off for this container.")
		}
		if err := assets.Rename(r, container, &meta, stem); err != nil {
			return assetFailure(err)
		}
		if meta, err = model.Find[models.AssetMeta](r, meta.ID); err != nil {
			return web.Fail(err)
		}
	}
	data := map[string]any{}
	maps.Copy(data, meta.Data.V)
	data["title"] = strings.TrimSpace(form.Title)
	data["alt"] = strings.TrimSpace(form.Alt)
	data["focus"] = strings.TrimSpace(form.Focus)
	if err := model.Update(r, &meta, db.Values{"data": db.NewJSON(data)}); err != nil {
		return web.Fail(err)
	}
	return web.JSON(c.assetItem(r, container, meta))
}

func (c *Controller) AssetUsage(r *web.Request) *web.Response {
	meta, err := model.Find[models.AssetMeta](r, r.PathValue("asset"))
	if err != nil {
		return web.Fail(err)
	}
	found, err := assets.Usages(r, meta.Container, meta.Path)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(found)
}

type assetSelection struct {
	Container string  `json:"container"`
	IDs       []int64 `json:"ids"`
	Folder    string  `json:"folder"`
}

func selectedAssets(r *web.Request) (in assetSelection, c *models.AssetContainer, items []models.AssetMeta, err error) {
	if err = r.BindInto(&in); err != nil {
		return
	}
	if c, err = findContainer(r, in.Container); err != nil {
		return
	}
	if len(in.IDs) > 0 {
		items, err = model.Query[models.AssetMeta]().WhereEq("container", c.Handle).WhereIn("id", in.IDs).Get(r)
	}
	return
}

func (c *Controller) AssetsMove(r *web.Request) *web.Response {
	in, container, items, err := selectedAssets(r)
	if err != nil {
		return web.Fail(err)
	}
	if !container.Settings.V.AllowMoving {
		return assetProblem("Moving is switched off for this container.")
	}
	if err := assets.Move(r, container, items, in.Folder); err != nil {
		return assetFailure(err)
	}
	return web.JSON(map[string]int{"moved": len(items)})
}

func (c *Controller) AssetsDelete(r *web.Request) *web.Response {
	_, container, items, err := selectedAssets(r)
	if err != nil {
		return web.Fail(err)
	}
	for _, item := range items {
		if err := assets.Delete(r, container, item.Path); err != nil {
			return web.Fail(err)
		}
	}
	return web.JSON(map[string]int{"deleted": len(items)})
}

type folderForm struct {
	Container string `json:"container"`
	Folder    string `json:"folder"`
	Parent    string `json:"parent"`
	Name      string `json:"name"`
}

func (c *Controller) folderRequest(r *web.Request) (in folderForm, container *models.AssetContainer, err error) {
	if err = r.BindInto(&in); err == nil {
		container, err = findContainer(r, in.Container)
	}
	return
}

func (c *Controller) AssetFolderStore(r *web.Request) *web.Response {
	in, container, err := c.folderRequest(r)
	if err != nil {
		return web.Fail(err)
	}
	if !container.Settings.V.CreateFolders {
		return assetProblem("New folders are switched off for this container.")
	}
	folder, err := assets.CreateFolder(r, container, in.Parent, in.Name)
	if err != nil {
		return assetFailure(err)
	}
	return web.JSON(map[string]string{"folder": folder}).WithStatus(http.StatusCreated)
}

func (c *Controller) AssetFolderMove(r *web.Request) *web.Response {
	in, container, err := c.folderRequest(r)
	if err != nil {
		return web.Fail(err)
	}
	folder := strings.Trim(in.Folder, "/")
	parent := path.Dir(folder)
	if parent == "." {
		parent = ""
	}
	if path.Base(folder) != strings.TrimSpace(in.Name) && !container.Settings.V.AllowRenaming {
		return assetProblem("Renaming is switched off for this container.")
	}
	if parent != strings.Trim(in.Parent, "/") && !container.Settings.V.AllowMoving {
		return assetProblem("Moving is switched off for this container.")
	}
	to, err := assets.MoveFolder(r, container, in.Folder, in.Parent, in.Name)
	if err != nil {
		return assetFailure(err)
	}
	return web.JSON(map[string]string{"folder": to})
}

func (c *Controller) AssetFolderDelete(r *web.Request) *web.Response {
	in, container, err := c.folderRequest(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := assets.DeleteFolder(r, container, in.Folder); err != nil {
		return assetFailure(err)
	}
	return web.JSON(map[string]string{"folder": in.Folder})
}

var containerHandle = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

func (c *Controller) AssetContainerSave(r *web.Request) *web.Response {
	var in struct {
		Title    string                        `json:"title"`
		Handle   string                        `json:"handle"`
		Disk     string                        `json:"disk"`
		Settings models.AssetContainerSettings `json:"settings"`
	}
	if err := r.BindInto(&in); err != nil {
		return web.Fail(err)
	}
	in.Title = strings.TrimSpace(in.Title)
	if in.Title == "" {
		return assetProblem("Enter a title for the container.")
	}
	if _, ok := config.From(r).Filesystems.Disks[in.Disk]; !ok {
		return assetProblem("Choose a disk from your filesystem configuration.")
	}
	in.Settings.Root = strings.TrimPrefix(path.Clean("/"+strings.TrimSpace(in.Settings.Root)), "/")

	if handle := r.PathValue("container"); handle != "" {
		old, err := findContainer(r, handle)
		if err != nil {
			return web.Fail(err)
		}
		next := *old
		next.Disk = in.Disk
		in.Settings.SearchIndex = old.Settings.V.SearchIndex
		if in.Settings.Access != old.Settings.V.Access {
			if problem := c.chooseFileAccess(r, &in.Settings.Access, old.Settings.V.Access); problem != nil {
				return problem
			}
		}
		next.Settings = db.NewJSON(in.Settings)
		if in.Settings.Access != old.Settings.V.Access {
			if err := assets.CheckAccess(r, &next); err != nil {
				return assetFailure(err)
			}
		}
		if next.Disk != old.Disk || in.Settings.Root != old.Settings.V.Root {
			n, err := model.Query[models.AssetMeta]().WhereEq("container", handle).Count(r)
			if err != nil {
				return web.Fail(err)
			}
			if n > 0 {
				return assetProblem("The disk and folder can't change while the container has assets.")
			}
			if err := errors.Join(assets.CheckContainer(r, &next), assets.CheckAccess(r, &next)); err != nil {
				return assetFailure(err)
			}
		}
		if err := model.Update(r, old, db.Values{"title": in.Title, "disk": in.Disk, "settings": next.Settings}); err != nil {
			return web.Fail(err)
		}
		return web.JSON(map[string]string{"container": handle})
	}

	handle := strings.ToLower(strings.TrimSpace(in.Handle))
	if handle == "" {
		handle = strings.ReplaceAll(slugify(in.Title), "-", "_")
	}
	// "asset" marks asset references in Statamic documents.
	if !containerHandle.MatchString(handle) || handle == "asset" {
		return assetProblem("Use lowercase letters, numbers, dashes and underscores in the handle.")
	}
	if n, err := model.Query[models.AssetContainer]().WhereEq("handle", handle).Count(r); err != nil {
		return web.Fail(err)
	} else if n > 0 {
		return assetProblem("Another container already uses this handle.")
	}
	if problem := c.chooseFileAccess(r, &in.Settings.Access, ""); problem != nil {
		return problem
	}
	container := models.AssetContainer{Handle: handle, Title: in.Title, Disk: in.Disk, Settings: db.NewJSON(in.Settings)}
	if err := assets.CheckAccess(r, &container); err != nil {
		return assetFailure(err)
	}
	if err := assets.CheckContainer(r, &container); err != nil {
		return assetFailure(err)
	}
	if err := model.Create(r, &container); err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]string{"container": handle}).WithStatus(http.StatusCreated)
}

// chooseFileAccess tidies what someone chose, or answers that it can't be used.
// What is in current may be kept, also when it's gone.
func (c *Controller) chooseFileAccess(r *web.Request, access *string, current string) *web.Response {
	stored, ok, err := c.Access.Clean(r, *access, current, true)
	if err != nil {
		return web.Fail(err)
	}
	if !ok {
		return assetProblem("Choose who can open the files from the list.")
	}
	if stored == models.Public {
		stored = ""
	}
	*access = stored
	return nil
}

func (c *Controller) AssetContainerDelete(r *web.Request) *web.Response {
	container, err := findContainer(r, r.PathValue("container"))
	if err != nil {
		return web.Fail(err)
	}
	if err := assets.DeleteContainer(r, container); err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]string{"container": container.Handle})
}

func (c *Controller) AssetContainerSync(r *web.Request) *web.Response {
	container, err := findContainer(r, r.PathValue("container"))
	if err != nil {
		return web.Fail(err)
	}
	n, err := assets.SyncContainer(r, container)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]int{"synced": n})
}

// assetLibrary describes every asset that a document refers to, keyed by its
// "container::path" reference, so that forms can show thumbnails.
func (c *Controller) assetLibrary(r *web.Request, data any) (string, error) {
	paths := map[string]bool{}
	var collect func(any)
	collect = func(v any) {
		switch v := v.(type) {
		case string:
			if len(v) > 512 || !strings.Contains(v, ".") || strings.ContainsAny(v, "\n<") {
				return
			}
			if _, p, ok := assets.SplitRef(v); ok {
				v = p
			}
			paths[v] = true
		case []any:
			for _, item := range v {
				collect(item)
			}
		case map[string]any:
			for _, item := range v {
				collect(item)
			}
		}
	}
	collect(data)
	library := map[string]assetItem{}
	if len(paths) > 0 {
		containers, err := model.Query[models.AssetContainer]().Get(r)
		if err != nil {
			return "", err
		}
		for chunk := range slices.Chunk(slices.Collect(maps.Keys(paths)), 500) {
			rows, err := model.Query[models.AssetMeta]().WhereIn("path", chunk).Get(r)
			if err != nil {
				return "", err
			}
			for _, row := range rows {
				for i := range containers {
					if containers[i].Handle == row.Container {
						library[row.Container+"::"+row.Path] = c.assetItem(r, &containers[i], row)
					}
				}
			}
		}
	}
	b, err := json.Marshal(library)
	return string(b), err
}
