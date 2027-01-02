package cp

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/pagination"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/handlers/frontend"
	"github.com/ekrist1/gocms/models"
	"github.com/ekrist1/gocms/panel"
)

type EntriesPage struct {
	Previews                 map[string]string
	Search                   string
	Pager                    *pagination.Paginator[models.Entry]
	Bulk                     []panel.Action
	access                   []frontend.AccessChoice
	Site                     string
	Sites                    []string
	Depth                    map[string]int
	OrderItems, OrderEntries string
	Configure                bool
	LayoutData
	Collection models.Collection
	Entries    []models.Entry
	Blueprints []models.Blueprint
	Views      []viewPicker
}

// Protection names who can see an entry, or is empty if everyone can.
func (p EntriesPage) Protection(entry models.Entry) string {
	return strings.Join(frontend.Titles(entry.Protection(&p.Collection), p.access), ", ")
}

func (c *Controller) EntriesIndex(r *web.Request) *web.Response {
	handle := r.PathValue("collection")
	col, err := model.Query[models.Collection]().WhereEq("handle", handle).First(r)
	if err != nil {
		return web.Fail(err)
	}
	access, err := c.Access.Choices(r, false, "")
	if err != nil {
		return web.Fail(err)
	}
	page := EntriesPage{access: access, Configure: r.URL.Query().Get("settings") == "1", LayoutData: c.layout(r, col.Title), Collection: col, Site: c.DefaultSite}
	if col.Settings.V.Structure != nil {
		page.Sites, err = model.Query[models.Entry]().WhereEq("collection", handle).Distinct().Pluck[string](r, "site")
		if err != nil {
			return web.Fail(err)
		}
		if !slices.Contains(page.Sites, c.DefaultSite) {
			page.Sites = append(page.Sites, c.DefaultSite)
		}
		slices.Sort(page.Sites)
		if site := r.URL.Query().Get("site"); site != "" && slices.Contains(page.Sites, site) {
			page.Site = site
		}
		order, err := models.ReadOrder(r, &col, page.Site)
		if err != nil {
			return web.Fail(err)
		}
		page.Entries, page.Depth = order.Entries, order.Depth
		if r.URL.Query().Get("reorder") == "1" && page.Can("reorder entries") {
			items, err := json.Marshal(order.Items)
			if err != nil {
				return web.Fail(err)
			}
			page.OrderItems = string(items)
		}
	} else {
		q := model.Query[models.Entry]().WhereEq("collection", handle)
		if search := r.URL.Query().Get("q"); search != "" {
			page.Search = search
			q = q.WhereGroup(func(q *model.Builder[models.Entry]) *model.Builder[models.Entry] {
				pattern := "%" + search + "%"
				matches := db.Table("cms_entry_index").Select("entry_id").WhereLike("search_text", pattern, false)
				return q.WhereIn("id", matches).
					OrWhereLike("slug", pattern, false).
					OrWhereLike("data->title", pattern, false).
					OrWhereLike("uri", pattern, false)
			})
		}
		listing, err := q.OrderByDesc("updated_at").OrderBy("id").Paginate(r, r.Page(50))
		if err != nil {
			return web.Fail(err)
		}
		page.Entries = listing.Items()
		page.Pager = listing.WithQueryString()
		ids := []string{}
		for _, entry := range page.Entries {
			ids = append(ids, entry.ID)
		}
		previews, err := db.Table("cms_entry_index").WhereIn("entry_id", ids).WhereEq("asset", "").Get[struct{ EntryID, Preview string }](r)
		if err != nil {
			return web.Fail(err)
		}
		page.Previews = map[string]string{}
		for _, p := range previews {
			page.Previews[p.EntryID] = p.Preview
		}
	}
	bps, err := model.Query[models.Blueprint]().WhereEq("namespace", "collections."+handle).OrderBy("handle").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	page.Bulk = c.Panel.Actions(page.LayoutData, true)
	page.Blueprints = bps
	for i := range page.Entries {
		page.Entries[i].Status = page.Entries[i].ComputeStatus(&col, time.Now())
	}
	if page.OrderItems != "" {
		entries, err := json.Marshal(relatedEntries(page.Entries))
		if err != nil {
			return web.Fail(err)
		}
		page.OrderEntries = string(entries)
	}
	if page.Configure {
		if page.Views, err = c.collectionViews(r, col); err != nil {
			return web.Fail(err)
		}
	}
	return web.View("cms::cp.entries", page)
}

// EntryOrder saves one site's complete entry hierarchy.
func (c *Controller) EntryOrder(r *web.Request) *web.Response {
	var in struct {
		Site  string            `json:"site"`
		Items []models.TreeNode `json:"items"`
	}
	if err := r.BindInto(&in); err != nil || in.Items == nil {
		return web.Abort(422)
	}
	if in.Site == "" {
		in.Site = c.DefaultSite
	}
	if _, err := models.SaveOrder(r, r.PathValue("collection"), in.Site, in.Items); err != nil {
		if errors.Is(err, models.ErrStructure) || errors.Is(err, models.ErrRouteConflict) || errors.Is(err, models.ErrInvalidRoute) {
			return web.JSON(map[string]string{"message": err.Error()}).WithStatus(422)
		}
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"items": in.Items})
}
