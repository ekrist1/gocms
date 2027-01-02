package api

import (
	"errors"
	"maps"
	"net/http"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/models"
)

// NavigationController handles REST API requests for menus.
type NavigationController struct {
	DefaultSite string
}

type navigationPayload struct {
	Handle   string            `json:"handle"`
	Title    string            `json:"title"`
	MaxDepth *int              `json:"max_depth"`
	Tree     []models.TreeNode `json:"tree"`
}

// serializeNavigation gives the items ready to show, and to users also the tree
// as it is stored, which can name entries that visitors can't see.
func serializeNavigation(r *web.Request, menu models.Tree) (map[string]any, error) {
	items, err := models.ResolveNavigation(r, menu.Tree.V, menu.Site)
	if err != nil {
		return nil, err
	}
	out := map[string]any{
		"handle":     menu.Handle,
		"title":      menu.Title(),
		"site":       menu.Site,
		"max_depth":  menu.MaxDepth(),
		"items":      items,
		"created_at": menu.CreatedAt,
		"updated_at": menu.UpdatedAt,
	}
	all, err := readsAll(r)
	if err != nil {
		return nil, err
	}
	if all {
		out["tree"] = menu.Tree.V
	} else {
		var strip func([]models.NavItem)
		strip = func(nodes []models.NavItem) {
			for i := range nodes {
				nodes[i].Data = nil
				strip(nodes[i].Children)
			}
		}
		strip(items)
	}
	return out, nil
}

func (c *NavigationController) IndexNavigation(r *web.Request) *web.Response {
	menus, err := model.Query[models.Tree]().WhereEq("type", models.Navigation).WhereEq("site", querySite(r, c.DefaultSite)).OrderBy("handle").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	out := make([]map[string]any, 0, len(menus))
	for _, menu := range menus {
		row, err := serializeNavigation(r, menu)
		if err != nil {
			return web.Fail(err)
		}
		out = append(out, row)
	}
	return Envelope(out)
}

func (c *NavigationController) ShowNavigation(r *web.Request) *web.Response {
	menu, err := models.FindNavigation(r, r.PathValue("navigation"), querySite(r, c.DefaultSite))
	if err != nil {
		return web.Fail(err)
	}
	out, err := serializeNavigation(r, menu)
	if err != nil {
		return web.Fail(err)
	}
	return Envelope(out)
}

// apply puts what was sent in a menu, and checks the result.
func (in navigationPayload) apply(menu *models.Tree) error {
	settings := map[string]any{}
	maps.Copy(settings, menu.Settings.V)
	if title := strings.TrimSpace(in.Title); title != "" {
		settings["title"] = title
	}
	if in.MaxDepth != nil {
		if *in.MaxDepth < 0 {
			return models.NavigationError("max_depth can't be negative")
		}
		settings["max_depth"] = *in.MaxDepth
	}
	menu.Settings = db.NewJSON(settings)
	nodes := menu.Tree.V
	if in.Tree != nil {
		nodes = in.Tree
	}
	nodes, err := models.PrepareNavigation(nodes, menu.MaxDepth())
	menu.Tree = db.NewJSON(nodes)
	return err
}

func navigationFailed(err error) *web.Response {
	if problem, ok := errors.AsType[models.NavigationError](err); ok {
		return ErrorJSON(http.StatusUnprocessableEntity, string(problem))
	}
	return web.Fail(err)
}

func (c *NavigationController) StoreNavigation(r *web.Request) *web.Response {
	in, err := r.Bind[navigationPayload]()
	if err != nil {
		return web.Fail(err)
	}
	in.Title = strings.TrimSpace(in.Title)
	in.Handle = ensureHandle(in.Handle, in.Title)
	if in.Title == "" || !isSafeFieldKey(in.Handle) {
		return ErrorJSON(http.StatusUnprocessableEntity, "a title, and a handle of letters, digits, underscores or hyphens, are required")
	}
	menu := models.Tree{Handle: in.Handle, Type: models.Navigation, Site: querySite(r, c.DefaultSite)}
	if err := in.apply(&menu); err != nil {
		return navigationFailed(err)
	}
	if err := model.Create(r, &menu); err != nil {
		if db.IsUniqueViolation(err) {
			return ErrorJSON(http.StatusUnprocessableEntity, "a menu with this handle already exists")
		}
		return web.Fail(err)
	}
	out, err := serializeNavigation(r, menu)
	if err != nil {
		return web.Fail(err)
	}
	return CreatedEnvelope(out)
}

func (c *NavigationController) UpdateNavigation(r *web.Request) *web.Response {
	menu, err := models.FindNavigation(r, r.PathValue("navigation"), querySite(r, c.DefaultSite))
	if err != nil {
		return web.Fail(err)
	}
	in, err := r.Bind[navigationPayload]()
	if err != nil {
		return web.Fail(err)
	}
	if err := in.apply(&menu); err != nil {
		return navigationFailed(err)
	}
	if err := model.Update(r, &menu, db.Values{"tree": menu.Tree, "settings": menu.Settings}); err != nil {
		return web.Fail(err)
	}
	out, err := serializeNavigation(r, menu)
	if err != nil {
		return web.Fail(err)
	}
	return Envelope(out)
}

func (c *NavigationController) DestroyNavigation(r *web.Request) *web.Response {
	menu, err := models.FindNavigation(r, r.PathValue("navigation"), querySite(r, c.DefaultSite))
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &menu); err != nil {
		return web.Fail(err)
	}
	return web.NoContent()
}
