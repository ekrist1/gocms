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
	Menus []MenuRow
	Form  CreateForm
}

// MenuRow is a menu in the list.
type MenuRow struct {
	models.Tree
	Items int // at every level
}

func countItems(nodes []models.TreeNode) int {
	n := len(nodes)
	for _, node := range nodes {
		n += countItems(node.Children)
	}
	return n
}

type NavigationEditPage struct {
	LayoutData
	Menu    models.Tree
	Items   string // JSON, for the editor
	Entries string // JSON, for the editor
}

func (c *Controller) NavigationIndex(r *web.Request) *web.Response {
	return c.navigationPage(r, CreateForm{})
}

func (c *Controller) navigationPage(r *web.Request, form CreateForm) *web.Response {
	menus, err := model.Query[models.Tree]().WhereEq("type", models.Navigation).WhereEq("site", c.DefaultSite).OrderBy("handle").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	page := NavigationPage{LayoutData: c.layout(r, "Navigation"), Form: form}
	for _, menu := range menus {
		page.Menus = append(page.Menus, MenuRow{Tree: menu, Items: countItems(menu.Tree.V)})
	}
	return formPage("cms::cp.navigation", page, form.Error)
}

func (c *Controller) NavigationStore(r *web.Request) *web.Response {
	var form CreateForm
	if err := r.BindInto(&form); err != nil {
		return web.Fail(err)
	}
	typed := strings.TrimSpace(form.Handle)
	form.Error = form.prepare()
	if typed != "" {
		form.Handle = typed // menus keep capital letters
	}
	if form.Error != "" {
		return c.navigationPage(r, form)
	}
	title, handle := form.Title, form.Handle
	menu := models.Tree{
		Handle: handle, Type: models.Navigation, Site: c.DefaultSite,
		Tree: db.NewJSON([]models.TreeNode{}), Settings: db.NewJSON(map[string]any{"title": title}),
	}
	if err := model.Create(r, &menu); err != nil {
		if !db.IsUniqueViolation(err) {
			return web.Fail(err)
		}
		form.Error = "A menu with the handle “" + handle + "” already exists."
		return c.navigationPage(r, form)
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
