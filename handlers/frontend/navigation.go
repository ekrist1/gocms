package frontend

import (
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/models"
)

// NavItem is a menu item as templates see it.
type NavItem struct {
	Title string
	URL   string // empty for a heading
	// NewTab is set for links that should open in a new tab.
	NewTab bool
	// Current is set for a link to this page.
	Current bool
	// Active is also set when the page is below the item, in the menu or by address.
	Active bool
	// Entry is the entry that the item links to, or nil.
	Entry    *Entry
	Data     map[string]any
	Children []*NavItem
}

// navigation returns a menu for cmsNav, or nothing if it doesn't exist.
func (s *resolver) navigation(handle string) ([]*NavItem, error) {
	tree, err := models.FindNavigation(s.ctx, handle, s.site)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return s.resolveTree(tree.Tree.V)
}

func (s *resolver) resolveTree(nodes []models.TreeNode) ([]*NavItem, error) {
	items, err := models.ResolveNavigation(s.ctx, nodes, s.site)
	if err != nil {
		return nil, err
	}
	page := ""
	if r, ok := s.ctx.Value(requestKey{}).(*web.Request); ok {
		page = normalizeURI(r.URL.Path)
	}
	return s.navItems(items, page), nil
}

func (s *resolver) navItems(items []models.NavItem, page string) []*NavItem {
	out := make([]*NavItem, 0, len(items))
	for _, i := range items {
		item := &NavItem{Title: i.Title, URL: i.URL, NewTab: i.NewTab, Data: i.Data, Children: s.navItems(i.Children, page)}
		if i.Entry != nil {
			item.Entry = s.entry(*i.Entry)
		}
		// Links to a part of a page, or to a search, aren't the page itself.
		if page != "" && strings.HasPrefix(i.URL, "/") && !strings.ContainsAny(i.URL, "?#") {
			link := normalizeURI(i.URL)
			item.Current = link == page
			item.Active = item.Current || link != "/" && strings.HasPrefix(page, link+"/")
		}
		for _, child := range item.Children {
			item.Active = item.Active || child.Active
		}
		out = append(out, item)
	}
	return out
}
