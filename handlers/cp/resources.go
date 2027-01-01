package cp

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/assets"
	"github.com/ekrist1/gocms/blueprint"
	"github.com/ekrist1/gocms/models"
)

// --- Taxonomies & Terms ---

type TaxonomiesPage struct {
	LayoutData
	TermCounts map[string]int
}

func (c *Controller) TaxonomiesIndex(r *web.Request) *web.Response {
	page := TaxonomiesPage{
		LayoutData: c.layout(r, "Taxonomies", "taxonomies"),
		TermCounts: map[string]int{},
	}
	for _, t := range page.Taxonomies {
		n, _ := model.Query[models.Term]().WhereEq("taxonomy", t.Handle).Count(r)
		page.TermCounts[t.Handle] = n
	}
	return web.View("cms::cp.taxonomies", page)
}

func (c *Controller) TaxonomyStore(r *web.Request) *web.Response {
	var form struct {
		Title  string `json:"title"`
		Handle string `json:"handle"`
	}
	if err := r.BindInto(&form); err != nil {
		return web.Fail(err)
	}
	title := strings.TrimSpace(form.Title)
	handle := strings.ToLower(strings.TrimSpace(form.Handle))
	if handle == "" {
		handle = slugify(title)
	}
	if title == "" || handle == "" {
		c.flashError(r, "Taxonomy title is required.")
		return web.Redirect(c.CPPrefix + "/taxonomies")
	}
	tax := models.Taxonomy{Handle: handle, Title: title, Settings: db.NewJSON(models.TaxonomySettings{})}
	if err := model.Create(r, &tax); err != nil {
		c.flashError(r, "Could not create taxonomy: "+err.Error())
		return web.Redirect(c.CPPrefix + "/taxonomies")
	}
	c.flash(r, "Taxonomy \""+title+"\" created.")
	return web.Redirect(c.CPPrefix + "/taxonomies/" + handle)
}

type TermsPage struct {
	LayoutData
	Taxonomy models.Taxonomy
	Terms    []models.Term
}

func (c *Controller) TermsIndex(r *web.Request) *web.Response {
	handle := r.PathValue("taxonomy")
	tax, err := model.Query[models.Taxonomy]().WhereEq("handle", handle).First(r)
	if err != nil {
		return web.Fail(err)
	}
	terms, err := model.Query[models.Term]().WhereEq("taxonomy", handle).OrderBy("slug").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	return web.View("cms::cp.terms", TermsPage{
		LayoutData: c.layout(r, tax.Title, "taxonomy:"+handle),
		Taxonomy:   tax,
		Terms:      terms,
	})
}

func (c *Controller) TermStore(r *web.Request) *web.Response {
	handle := r.PathValue("taxonomy")
	tax, err := model.Query[models.Taxonomy]().WhereEq("handle", handle).First(r)
	if err != nil {
		return web.Fail(err)
	}
	var form struct {
		Title       string `json:"title"`
		Slug        string `json:"slug"`
		Description string `json:"description"`
	}
	if err := r.BindInto(&form); err != nil {
		return web.Fail(err)
	}
	title := strings.TrimSpace(form.Title)
	slug := strings.TrimSpace(form.Slug)
	if slug == "" {
		slug = slugify(title)
	}
	if slug == "" {
		c.flashError(r, "Term title or slug is required.")
		return web.Redirect(c.CPPrefix + "/taxonomies/" + handle)
	}
	if id := r.PathValue("term"); id != "" {
		term, err := model.Find[models.Term](r, id)
		if err != nil {
			return web.Fail(err)
		}
		if term.Taxonomy != handle {
			return web.Abort(404)
		}
		data := map[string]any{}
		maps.Copy(data, term.Data.V)
		data["title"] = title
		data["description"] = strings.TrimSpace(form.Description)
		term.Slug = slug
		if err := model.Update(r, &term, db.Values{"data": db.NewJSON(data), "slug": slug, "uri": term.ComputeURI(&tax)}); err != nil {
			return web.Fail(err)
		}
		c.flash(r, "Term saved.")
		return web.Redirect(c.CPPrefix + "/taxonomies/" + handle)
	}
	term := models.Term{
		Site:      c.DefaultSite,
		Slug:      slug,
		Taxonomy:  handle,
		Blueprint: handle,
		Data:      db.NewJSON(map[string]any{"title": title, "description": strings.TrimSpace(form.Description)}),
	}
	term.URI = term.ComputeURI(&tax)
	if err := model.Create(r, &term); err != nil {
		c.flashError(r, "Could not create term: "+err.Error())
		return web.Redirect(c.CPPrefix + "/taxonomies/" + handle)
	}
	c.flash(r, "Term \""+title+"\" created.")
	return web.Redirect(c.CPPrefix + "/taxonomies/" + handle)
}

func (c *Controller) TermDelete(r *web.Request) *web.Response {
	handle := r.PathValue("taxonomy")
	term, err := model.Find[models.Term](r, r.PathValue("term"))
	if err != nil {
		return web.Fail(err)
	}
	if term.Taxonomy != handle {
		return web.Abort(404)
	}
	if err := model.Delete(r, &term); err != nil {
		return web.Fail(err)
	}
	c.flash(r, "Term deleted.")
	return web.Redirect(c.CPPrefix + "/taxonomies/" + handle)
}

// --- Globals ---

type GlobalItem struct {
	Set      models.GlobalSet
	DataJSON string
}

type GlobalsPage struct {
	LayoutData
	Items []GlobalItem
}

func (c *Controller) GlobalsIndex(r *web.Request) *web.Response {
	ld := c.layout(r, "Globals", "globals")
	items := make([]GlobalItem, 0, len(ld.Globals))
	for _, s := range ld.Globals {
		gv, _ := model.Query[models.GlobalVariables]().
			WhereEq("handle", s.Handle).
			WhereEq("site", c.DefaultSite).
			First(r)
		data := gv.Data.V
		if data == nil {
			data = map[string]any{}
		}
		b, _ := json.MarshalIndent(data, "", "  ")
		items = append(items, GlobalItem{Set: s, DataJSON: string(b)})
	}
	return web.View("cms::cp.globals", GlobalsPage{LayoutData: ld, Items: items})
}

func (c *Controller) GlobalStore(r *web.Request) *web.Response {
	var form struct {
		Title  string `json:"title"`
		Handle string `json:"handle"`
	}
	if err := r.BindInto(&form); err != nil {
		return web.Fail(err)
	}
	title := strings.TrimSpace(form.Title)
	handle := strings.ToLower(strings.TrimSpace(form.Handle))
	if handle == "" {
		handle = slugify(title)
	}
	if title == "" || handle == "" {
		c.flashError(r, "Global set title is required.")
		return web.Redirect(c.CPPrefix + "/globals")
	}
	gs := models.GlobalSet{Handle: handle, Title: title, Settings: db.NewJSON(map[string]any{})}
	if err := model.Create(r, &gs); err != nil {
		c.flashError(r, err.Error())
		return web.Redirect(c.CPPrefix + "/globals")
	}
	gv := models.GlobalVariables{Handle: handle, Site: c.DefaultSite, Data: db.NewJSON(map[string]any{})}
	_ = model.Create(r, &gv)
	c.flash(r, "Global set \""+title+"\" created.")
	return web.Redirect(c.CPPrefix + "/globals")
}

func (c *Controller) GlobalSave(r *web.Request) *web.Response {
	handle := r.PathValue("global")
	var form struct {
		DataJSON string `json:"data_json"`
	}
	if err := r.BindInto(&form); err != nil {
		return web.Fail(err)
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(form.DataJSON), &parsed); err != nil {
		c.flashError(r, "Invalid JSON: "+err.Error())
		return web.Redirect(c.CPPrefix + "/globals")
	}
	gv, err := model.Query[models.GlobalVariables]().
		WhereEq("handle", handle).
		WhereEq("site", c.DefaultSite).
		First(r)
	if err == nil {
		err = model.Update(r, &gv, db.Values{"data": db.NewJSON(parsed)})
	} else {
		gv = models.GlobalVariables{Handle: handle, Site: c.DefaultSite, Data: db.NewJSON(parsed)}
		err = model.Create(r, &gv)
	}
	if err != nil {
		return web.Fail(err)
	}
	c.flash(r, "Globals \""+handle+"\" saved.")
	return web.Redirect(c.CPPrefix + "/globals")
}

// --- Blueprints & Fieldsets ---

type definition struct {
	ID                             int64
	Kind, Namespace, Handle, Title string
	Data                           map[string]any
}

type BlueprintsPage struct {
	LayoutData
	Catalog string
}

func (c *Controller) BlueprintsIndex(r *web.Request) *web.Response {
	layout := c.layout(r, "Blueprints", "blueprints")
	if r.URL.Query().Get("kind") == "fieldset" {
		layout.Title = "Fieldsets"
		layout.ActiveNav = "fieldsets"
	}
	bps, err := model.Query[models.Blueprint]().OrderBy("namespace").OrderBy("handle").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	sets, err := model.Query[models.Fieldset]().OrderBy("handle").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	items := []definition{}
	namespaces := map[string]bool{}
	for _, bp := range bps {
		namespaces[bp.Namespace] = true
		items = append(items, definition{bp.ID, "Blueprint", bp.Namespace, bp.Handle, bp.Title(), bp.Data.V})
	}
	// Show the same built-in forms that editors see, without writing on a GET.
	for _, col := range layout.Collections {
		ns := "collections." + col.Handle
		if !namespaces[ns] {
			items = append(items, definition{0, "Blueprint", ns, col.Handle, col.Title, blueprint.DefaultEntryData(col.Title, col.Settings.V.Taxonomies...)})
		}
	}
	for _, fs := range sets {
		items = append(items, definition{fs.ID, "Fieldset", "", fs.Handle, fs.Title(), fs.Data.V})
	}
	catalog, err := json.Marshal(items)
	if err != nil {
		return web.Fail(err)
	}
	return web.View("cms::cp.blueprints", BlueprintsPage{layout, string(catalog)})
}

var definitionHandle = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

func (c *Controller) BlueprintSave(r *web.Request) *web.Response {
	var form struct {
		ID        int64  `json:"id"`
		Kind      string `json:"kind"`
		Namespace string `json:"namespace"`
		Handle    string `json:"handle"`
		DataJSON  string `json:"data_json"`
	}
	if err := r.BindInto(&form); err != nil {
		return web.Fail(err)
	}
	var data map[string]any
	if json.Unmarshal([]byte(form.DataJSON), &data) != nil || data == nil {
		return web.Abort(422)
	}
	handle := strings.TrimSpace(form.Handle)
	ns := strings.TrimSpace(form.Namespace)
	if form.ID == 0 && !definitionHandle.MatchString(handle) {
		return web.Abort(422)
	}
	var err error
	if form.Kind == "Fieldset" {
		if _, ok := data["fields"].([]any); !ok {
			return web.Abort(422)
		}
		fs := models.Fieldset{Handle: handle, Data: db.NewJSON(data)}
		if form.ID > 0 {
			fs, err = model.Find[models.Fieldset](r, form.ID)
			if err == nil {
				err = model.Update(r, &fs, db.Values{"data": db.NewJSON(data)})
			}
		} else {
			err = model.Create(r, &fs)
		}
	} else {
		bp := models.Blueprint{Handle: handle, Namespace: ns, Data: db.NewJSON(data)}
		if form.ID > 0 {
			bp, err = model.Find[models.Blueprint](r, form.ID)
			if err != nil {
				return web.Fail(err)
			}
			bp.Data = db.NewJSON(data)
		}
		if bp.Namespace == "" {
			return web.Abort(422)
		}
		resolved, errResolve := blueprint.Resolve(r, &bp)
		if errResolve != nil || len(resolved.Tabs) == 0 {
			return web.Abort(422)
		}
		seen := map[string]bool{}
		for _, field := range resolved.Fields {
			if seen[field.Handle] {
				return web.Abort(422)
			}
			seen[field.Handle] = true
		}
		if form.ID > 0 {
			err = model.Update(r, &bp, db.Values{"data": bp.Data})
		} else {
			err = model.Create(r, &bp)
		}
	}
	if err != nil {
		return web.Fail(err)
	}
	c.flash(r, "Changes saved.")
	return web.Redirect(c.CPPrefix + "/blueprints")
}

// --- Assets ---

type AssetsPage struct {
	LayoutData
	Containers      []models.AssetContainer
	ActiveContainer *models.AssetContainer
	Assets          []assets.AssetView
}

func (c *Controller) AssetsIndex(r *web.Request) *web.Response {
	containers, _ := model.Query[models.AssetContainer]().OrderBy("title").Get(r)
	if len(containers) == 0 {
		// Ensure a default asset container exists
		def := models.AssetContainer{
			Handle: "assets",
			Title:  "Assets",
			Disk:   c.DefaultDisk,
			Settings: db.NewJSON(models.AssetContainerSettings{
				AllowUploads:     true,
				AllowDownloading: true,
				AllowRenaming:    true,
				AllowMoving:      true,
				CreateFolders:    true,
			}),
		}
		if err := model.Create(r, &def); err == nil {
			containers = []models.AssetContainer{def}
		}
	}

	activeHandle := r.URL.Query().Get("container")
	var active *models.AssetContainer
	for i := range containers {
		if activeHandle == "" || containers[i].Handle == activeHandle {
			active = &containers[i]
			break
		}
	}

	var views []assets.AssetView
	if active != nil {
		metas, _ := model.Query[models.AssetMeta]().
			WhereEq("container", active.Handle).
			OrderByDesc("updated_at").
			Get(r)
		for _, m := range metas {
			views = append(views, assets.AssetView{
				AssetMeta: m,
				URL:       assets.URLFor(r, active, m.Path),
			})
		}
	}

	return web.View("cms::cp.assets", AssetsPage{
		LayoutData:      c.layout(r, "Assets", "assets"),
		Containers:      containers,
		ActiveContainer: active,
		Assets:          views,
	})
}

func (c *Controller) AssetUpload(r *web.Request) *web.Response {
	var form struct {
		Container string      `json:"container"`
		Folder    string      `json:"folder"`
		Alt       string      `json:"alt"`
		File      *web.Upload `json:"file"`
	}
	if err := r.BindInto(&form); err != nil {
		return web.Fail(err)
	}
	if form.File == nil {
		c.flashError(r, "Please select a file to upload.")
		return web.Redirect(c.CPPrefix + "/assets")
	}
	handle := form.Container
	if handle == "" {
		handle = "assets"
	}
	container, err := model.Query[models.AssetContainer]().WhereEq("handle", handle).First(r)
	if err != nil {
		return web.Fail(err)
	}
	f, err := form.File.Open()
	if err != nil {
		return web.Fail(err)
	}
	defer f.Close()

	meta := map[string]any{}
	if strings.TrimSpace(form.Alt) != "" {
		meta["alt"] = strings.TrimSpace(form.Alt)
	}
	if _, err := assets.Upload(r, &container, form.Folder, form.File.Name, f, form.File.ContentType(), meta); err != nil {
		c.flashError(r, "Upload failed: "+err.Error())
		return web.Redirect(c.CPPrefix + "/assets?container=" + handle)
	}
	c.flash(r, "Uploaded "+form.File.Name)
	return web.Redirect(c.CPPrefix + "/assets?container=" + handle)
}

func (c *Controller) AssetSave(r *web.Request) *web.Response {
	meta, err := model.Find[models.AssetMeta](r, r.PathValue("asset"))
	if err != nil {
		return web.Fail(err)
	}
	var form struct {
		Alt   string `json:"alt"`
		Focus string `json:"focus"`
	}
	if err := r.BindInto(&form); err != nil {
		return web.Fail(err)
	}
	data := map[string]any{}
	maps.Copy(data, meta.Data.V)
	data["alt"] = strings.TrimSpace(form.Alt)
	data["focus"] = strings.TrimSpace(form.Focus)
	if err := model.Update(r, &meta, db.Values{"data": db.NewJSON(data)}); err != nil {
		return web.Fail(err)
	}
	c.flash(r, "Asset details saved.")
	return web.Redirect(c.CPPrefix + "/assets?container=" + url.QueryEscape(meta.Container))
}

func (c *Controller) AssetDelete(r *web.Request) *web.Response {
	id, err := r.PathInt("asset")
	if err != nil {
		return web.Fail(err)
	}
	meta, err := model.Find[models.AssetMeta](r, id)
	if err != nil {
		return web.Fail(err)
	}
	container, err := model.Query[models.AssetContainer]().WhereEq("handle", meta.Container).First(r)
	if err == nil {
		_ = assets.Delete(r, &container, meta.Path)
	}
	c.flash(r, "Asset deleted.")
	return web.Redirect(c.CPPrefix + "/assets?container=" + meta.Container)
}

// --- Users, Roles & Tokens ---

type UsersPage struct {
	LayoutData
	Users         []models.User
	Roles         []models.Role
	Groups        []models.Group
	NewPlainToken string
}

func (c *Controller) UsersIndex(r *web.Request) *web.Response {
	users, _ := model.Query[models.User]().OrderBy("name").Get(r)
	roles, _ := model.Query[models.Role]().OrderBy("title").Get(r)
	groups, _ := model.Query[models.Group]().OrderBy("title").Get(r)
	plainTok, _ := r.Session().Value[string]("cms_new_token")

	return web.View("cms::cp.users", UsersPage{
		LayoutData:    c.layout(r, "Users & Permissions", "users"),
		Users:         users,
		Roles:         roles,
		Groups:        groups,
		NewPlainToken: plainTok,
	})
}

func (c *Controller) UserStore(r *web.Request) *web.Response {
	var form struct {
		Name     string `json:"name"`
		Email    string `json:"email"`
		Password string `json:"password"`
		Super    bool   `json:"super"`
		Roles    string `json:"roles"`
	}
	if err := r.BindInto(&form); err != nil {
		return web.Fail(err)
	}
	if strings.TrimSpace(form.Email) == "" || len(form.Password) < 8 {
		c.flashError(r, "Email and password (min 8 chars) are required.")
		return web.Redirect(c.CPPrefix + "/users")
	}
	hashed, err := hash.Make(r, form.Password)
	if err != nil {
		return web.Fail(err)
	}
	var roles []string
	for _, rName := range strings.Split(form.Roles, ",") {
		if rName = strings.TrimSpace(rName); rName != "" {
			roles = append(roles, rName)
		}
	}
	if roles == nil {
		roles = []string{}
	}
	u := models.User{
		Name:        strings.TrimSpace(form.Name),
		Email:       strings.ToLower(strings.TrimSpace(form.Email)),
		Password:    hashed,
		Super:       form.Super,
		Roles:       db.NewJSON(roles),
		Groups:      db.NewJSON([]string{}),
		Preferences: db.NewJSON(map[string]any{}),
		Data:        db.NewJSON(map[string]any{}),
	}
	if err := model.Create(r, &u); err != nil {
		c.flashError(r, err.Error())
		return web.Redirect(c.CPPrefix + "/users")
	}
	c.flash(r, "User \""+u.Name+"\" created.")
	return web.Redirect(c.CPPrefix + "/users")
}

func (c *Controller) TokenStore(r *web.Request) *web.Response {
	user := auth.User[models.User](r)
	if user == nil {
		return web.Fail(auth.ErrUnauthenticated)
	}
	var form struct {
		Name string `json:"name"`
	}
	_ = r.BindInto(&form)
	name := strings.TrimSpace(form.Name)
	if name == "" {
		name = "CP API Token"
	}
	tok, err := auth.CreateToken(r, user, name)
	if err != nil {
		c.flashError(r, err.Error())
		return web.Redirect(c.CPPrefix + "/users")
	}
	r.Session().Flash("cms_new_token", tok.PlainText())
	c.flash(r, "API token created. Copy it now — it will only be shown once.")
	return web.Redirect(c.CPPrefix + "/users")
}

// --- SEO & Redirects ---

type SEOPage struct {
	LayoutData
	SiteSEO models.SEODefaultData
}

func (c *Controller) SEOIndex(r *web.Request) *web.Response {
	rec, _ := model.Query[models.SEODefault]().
		WhereEq("handle", "site").
		WhereEq("site", c.DefaultSite).
		First(r)
	return web.View("cms::cp.seo", SEOPage{
		LayoutData: c.layout(r, "SEO Settings", "seo"),
		SiteSEO:    rec.Data.V,
	})
}

func (c *Controller) SEOSave(r *web.Request) *web.Response {
	var form struct {
		SiteName          string `json:"site_name"`
		TitleSeparator    string `json:"title_separator"`
		Description       string `json:"description"`
		Robots            string `json:"robots"`
		OGImage           string `json:"og_image"`
		TwitterCard       string `json:"twitter_card"`
		TwitterHandle     string `json:"twitter_handle"`
		SitemapChangeFreq string `json:"sitemap_changefreq"`
		RobotsTxt         string `json:"robots_txt"`
	}
	if err := r.BindInto(&form); err != nil {
		return web.Fail(err)
	}
	data := models.SEODefaultData{
		SiteName:          strings.TrimSpace(form.SiteName),
		TitleSeparator:    strings.TrimSpace(form.TitleSeparator),
		Description:       strings.TrimSpace(form.Description),
		Robots:            strings.TrimSpace(form.Robots),
		OGImage:           strings.TrimSpace(form.OGImage),
		TwitterCard:       strings.TrimSpace(form.TwitterCard),
		TwitterHandle:     strings.TrimSpace(form.TwitterHandle),
		SitemapChangeFreq: strings.TrimSpace(form.SitemapChangeFreq),
		RobotsTxt:         form.RobotsTxt,
	}
	existing, err := model.Query[models.SEODefault]().
		WhereEq("handle", "site").
		WhereEq("site", c.DefaultSite).
		First(r)
	if err == nil {
		_ = model.Update(r, &existing, db.Values{"data": db.NewJSON(data)})
	} else {
		rec := models.SEODefault{Handle: "site", Site: c.DefaultSite, Data: db.NewJSON(data)}
		_ = model.Create(r, &rec)
	}
	c.flash(r, "SEO settings saved.")
	return web.Redirect(c.CPPrefix + "/seo")
}

type RedirectsPage struct {
	LayoutData
	Redirects []models.Redirect
}

func (c *Controller) RedirectsIndex(r *web.Request) *web.Response {
	items, _ := model.Query[models.Redirect]().OrderBy("source").Get(r)
	return web.View("cms::cp.redirects", RedirectsPage{
		LayoutData: c.layout(r, "Redirects", "redirects"),
		Redirects:  items,
	})
}

func (c *Controller) RedirectStore(r *web.Request) *web.Response {
	var form struct {
		Source      string `json:"source"`
		Destination string `json:"destination"`
		Type        int64  `json:"type"`
		MatchType   string `json:"match_type"`
		Description string `json:"description"`
	}
	if err := r.BindInto(&form); err != nil {
		return web.Fail(err)
	}
	src := strings.TrimSpace(form.Source)
	if src == "" {
		c.flashError(r, "Source path is required.")
		return web.Redirect(c.CPPrefix + "/redirects")
	}
	if form.Type == 0 {
		form.Type = http.StatusMovedPermanently
	}
	if form.MatchType == "" {
		form.MatchType = "exact"
	}
	var desc *string
	if d := strings.TrimSpace(form.Description); d != "" {
		desc = &d
	}
	rec := models.Redirect{
		Source:      src,
		Destination: strings.TrimSpace(form.Destination),
		Type:        form.Type,
		MatchType:   form.MatchType,
		Enabled:     true,
		Description: desc,
	}
	if id := r.PathValue("redirect"); id != "" {
		old, err := model.Find[models.Redirect](r, id)
		if err != nil {
			return web.Fail(err)
		}
		if err := model.Update(r, &old, db.Values{"source": src, "destination": rec.Destination, "type": rec.Type, "match_type": rec.MatchType, "description": desc}); err != nil {
			return web.Fail(err)
		}
		c.flash(r, "Redirect saved.")
		return web.Redirect(c.CPPrefix + "/redirects")
	}
	if err := model.Create(r, &rec); err != nil {
		c.flashError(r, err.Error())
		return web.Redirect(c.CPPrefix + "/redirects")
	}
	c.flash(r, "Redirect created.")
	return web.Redirect(c.CPPrefix + "/redirects")
}

func (c *Controller) RedirectDelete(r *web.Request) *web.Response {
	rec, err := model.Find[models.Redirect](r, r.PathValue("redirect"))
	if err != nil {
		return web.Fail(err)
	}
	_ = model.Delete(r, &rec)
	c.flash(r, "Redirect deleted.")
	return web.Redirect(c.CPPrefix + "/redirects")
}
