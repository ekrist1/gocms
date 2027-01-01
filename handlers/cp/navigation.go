package cp

import (
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/models"
)

type NavigationPage struct {
	LayoutData
	Menus []models.Tree
}

type NavigationEditPage struct {
	LayoutData
	Menu    models.Tree
	Items   string // JSON, for the editor
	Entries string // JSON, for the editor
}

func (c *Controller) NavigationIndex(r *web.Request) *web.Response {
	menus, err := model.Query[models.Tree]().WhereEq("type", models.Navigation).WhereEq("site", c.DefaultSite).OrderBy("handle").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	return web.View("cms::cp.navigation", NavigationPage{LayoutData: c.layout(r, "Navigation"), Menus: menus})
}

func (c *Controller) NavigationStore(r *web.Request) *web.Response {
	var form struct {
		Title  string `json:"title"`
		Handle string `json:"handle"`
	}
	if err := r.BindInto(&form); err != nil {
		return web.Fail(err)
	}
	title, handle := strings.TrimSpace(form.Title), strings.TrimSpace(form.Handle)
	if handle == "" {
		handle = slugify(title)
	}
	if title == "" || !definitionHandle.MatchString(handle) {
		c.flashError(r, "Enter a title, and a handle of letters, digits, underscores or hyphens.")
		return web.Redirect(c.CPPrefix + "/navigation")
	}
	menu := models.Tree{
		Handle: handle, Type: models.Navigation, Site: c.DefaultSite,
		Tree: db.NewJSON([]models.TreeNode{}), Settings: db.NewJSON(map[string]any{"title": title}),
	}
	if err := model.Create(r, &menu); err != nil {
		return c.saveFailed(r, err, "/navigation", "A menu with the handle “"+handle+"” already exists.")
	}
	return web.Redirect(c.CPPrefix + "/navigation/" + handle)
}

func (c *Controller) NavigationEdit(r *web.Request) *web.Response {
	menu, err := models.FindNavigation(r, r.PathValue("navigation"), c.DefaultSite)
	if err != nil {
		return web.Fail(err)
	}
	entries := []related{}
	if ids := models.NavigationEntries(menu.Tree.V); len(ids) > 0 {
		rows, err := model.Query[models.Entry]().WhereIn("id", ids).Get(r)
		if err != nil {
			return web.Fail(err)
		}
		entries = relatedEntries(rows)
	}
	page := NavigationEditPage{LayoutData: c.layout(r, menu.Title()), Menu: menu}
	nodes := menu.Tree.V
	if nodes == nil {
		nodes = []models.TreeNode{}
	}
	for target, value := range map[*string]any{&page.Items: nodes, &page.Entries: entries} {
		b, err := json.Marshal(value)
		if err != nil {
			return web.Fail(err)
		}
		*target = string(b)
	}
	return web.View("cms::cp.navigation_edit", page)
}

func navigationFailed(err error) *web.Response {
	if problem, ok := errors.AsType[models.NavigationError](err); ok {
		return web.JSON(map[string]string{"message": string(problem)}).WithStatus(http.StatusUnprocessableEntity)
	}
	return web.Fail(err)
}

func (c *Controller) NavigationSave(r *web.Request) *web.Response {
	var in struct {
		Items []models.TreeNode `json:"items"`
	}
	if err := r.BindInto(&in); err != nil {
		return web.Fail(err)
	}
	menu, err := models.FindNavigation(r, r.PathValue("navigation"), c.DefaultSite)
	if err != nil {
		return web.Fail(err)
	}
	items, err := models.PrepareNavigation(in.Items, menu.MaxDepth())
	if err != nil {
		return navigationFailed(err)
	}
	if err := model.Update(r, &menu, db.Values{"tree": db.NewJSON(items)}); err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"items": items})
}

func (c *Controller) NavigationSettings(r *web.Request) *web.Response {
	var in struct {
		Title    string `json:"title"`
		MaxDepth int    `json:"max_depth"`
	}
	if err := r.BindInto(&in); err != nil {
		return web.Fail(err)
	}
	menu, err := models.FindNavigation(r, r.PathValue("navigation"), c.DefaultSite)
	if err != nil {
		return web.Fail(err)
	}
	title := strings.TrimSpace(in.Title)
	if title == "" || in.MaxDepth < 0 {
		return navigationFailed(models.NavigationError("Enter a title, and levels as a whole number."))
	}
	if _, err := models.PrepareNavigation(menu.Tree.V, in.MaxDepth); err != nil {
		return navigationFailed(err)
	}
	settings := map[string]any{}
	maps.Copy(settings, menu.Settings.V)
	settings["title"] = title
	settings["max_depth"] = in.MaxDepth
	if err := model.Update(r, &menu, db.Values{"settings": db.NewJSON(settings)}); err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"title": title, "max_depth": in.MaxDepth})
}

func (c *Controller) NavigationDelete(r *web.Request) *web.Response {
	menu, err := models.FindNavigation(r, r.PathValue("navigation"), c.DefaultSite)
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &menu); err != nil {
		return web.Fail(err)
	}
	c.flash(r, "“"+menu.Title()+"” was deleted.")
	return web.JSON(map[string]bool{"deleted": true})
}
