package cp

import (
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/models"
	"github.com/ekrist1/gocms/panel"
)

// RegisterNav adds GoCMS's own sidebar items and permissions. The menus listed
// are those of site.
func RegisterNav(p *panel.Panel, site string) {
	p.Nav(panel.Main, panel.Item{Title: "Dashboard", Icon: "House", Order: 10})
	p.Nav(panel.Content,
		panel.Item{Title: "Collections", Icon: "Layers", Path: "/collections", Order: 10, Children: func(r *web.Request) ([]panel.Item, error) {
			rows, err := model.Query[models.Collection]().OrderBy("title").Get(r)
			items := make([]panel.Item, 0, len(rows))
			for _, row := range rows {
				items = append(items, panel.Item{Title: row.Title, Path: "/collections/" + row.Handle})
			}
			return items, err
		}},
		panel.Item{Title: "Navigation", Icon: "Link2", Path: "/navigation", Order: 15, Children: func(r *web.Request) ([]panel.Item, error) {
			rows, err := model.Query[models.Tree]().WhereEq("type", models.Navigation).WhereEq("site", site).OrderBy("handle").Get(r)
			items := make([]panel.Item, 0, len(rows))
			for _, row := range rows {
				items = append(items, panel.Item{Title: row.Title(), Path: "/navigation/" + row.Handle})
			}
			return items, err
		}},
		panel.Item{Title: "Taxonomies", Icon: "Tags", Path: "/taxonomies", Order: 20, Children: func(r *web.Request) ([]panel.Item, error) {
			rows, err := model.Query[models.Taxonomy]().OrderBy("title").Get(r)
			items := make([]panel.Item, 0, len(rows))
			for _, row := range rows {
				items = append(items, panel.Item{Title: row.Title, Path: "/taxonomies/" + row.Handle})
			}
			return items, err
		}},
		panel.Item{Title: "Assets", Icon: "Images", Path: "/assets", Order: 30},
		panel.Item{Title: "Globals", Icon: "Globe", Path: "/globals", Order: 40, Children: func(r *web.Request) ([]panel.Item, error) {
			rows, err := model.Query[models.GlobalSet]().OrderBy("title").Get(r)
			items := make([]panel.Item, 0, len(rows))
			for _, row := range rows {
				items = append(items, panel.Item{Title: row.Title, Path: "/globals/" + row.Handle})
			}
			return items, err
		}},
	)
	p.Nav(panel.Fields,
		panel.Item{Title: "Blueprints", Icon: "Columns3", Path: "/blueprints", Permission: "configure blueprints", Order: 10},
		panel.Item{Title: "Fieldsets", Icon: "ListTree", Path: "/blueprints?kind=fieldset", Permission: "configure blueprints", Order: 20},
		panel.Item{Title: "Sets", Icon: "Blocks", Path: "/blueprints?kind=set", Permission: "configure blueprints", Order: 30},
	)
	p.Nav(panel.Tools,
		panel.Item{Title: "SEO defaults", Icon: "Search", Path: "/seo", Permission: "manage seo", Order: 10},
		panel.Item{Title: "Redirects", Icon: "ArrowRightLeft", Path: "/redirects", Permission: "manage redirects", Order: 20},
		panel.Item{Title: "Users & tokens", Icon: "Users", Path: "/users", Permission: "view users", Order: 30},
		panel.Item{Title: "Roles", Icon: "KeyRound", Path: "/roles", Permission: "edit roles", Order: 40},
	)

	allow := func(handle, label string) panel.Permission { return panel.Permission{Handle: handle, Label: label} }
	p.Permissions("Control panel", allow("access cp", "Use the control panel"))
	p.Permissions("Entries",
		allow("create entries", "Create entries"), allow("edit entries", "Edit entries"),
		allow("delete entries", "Delete entries"), allow("reorder entries", "Reorder entries"),
		allow("configure collections", "Configure collections"))
	p.Permissions("Taxonomies and globals",
		allow("edit terms", "Create and edit terms"), allow("delete terms", "Delete terms"),
		allow("configure taxonomies", "Configure taxonomies"),
		allow("edit globals", "Edit globals"), allow("configure globals", "Configure globals"))
	p.Permissions("Navigation",
		allow("edit navigation", "Edit menus"), allow("configure navigation", "Create, configure and delete menus"))
	p.Permissions("Assets",
		allow("upload assets", "Upload files and create folders"), allow("edit assets", "Edit, move and rename files"),
		allow("delete assets", "Delete files and folders"), allow("configure asset containers", "Configure containers"))
	p.Permissions("Site",
		allow("configure blueprints", "Configure blueprints, fieldsets and sets"),
		allow("manage seo", "Manage SEO defaults"), allow("manage redirects", "Manage redirects"))
	p.Permissions("Users",
		allow("view users", "View users"), allow("create users", "Create users"), allow("edit users", "Edit users"),
		allow("delete users", "Delete users"), allow("edit roles", "Edit roles"), allow("edit groups", "Edit groups"))
}
