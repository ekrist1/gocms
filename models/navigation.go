package models

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/google/uuid"
	"go.laravel.com/model"
)

// Navigation is the Type of trees that are menus.
const Navigation = "navigation"

// NewTab is the key in a menu item's data for links that open in a new tab.
const NewTab = "new_tab"

// Title returns the name of a menu.
func (t Tree) Title() string {
	if s, _ := t.Settings.V["title"].(string); s != "" {
		return s
	}
	return t.Handle
}

// MaxDepth returns how many levels a menu can have, or 0 for no limit.
func (t Tree) MaxDepth() int {
	switch n := t.Settings.V["max_depth"].(type) {
	case float64:
		return int(n)
	case int:
		return n
	}
	return 0
}

// FindNavigation returns a menu of a site.
func FindNavigation(ctx context.Context, handle, site string) (Tree, error) {
	return model.Query[Tree]().WhereEq("type", Navigation).WhereEq("handle", handle).WhereEq("site", site).First(ctx)
}

// NavigationError tells what is wrong with a menu, for the person editing it.
type NavigationError string

func (e NavigationError) Error() string { return string(e) }

// PrepareNavigation checks the items of a menu and gives each its own ID.
func PrepareNavigation(nodes []TreeNode, maxDepth int) ([]TreeNode, error) {
	return prepareNodes(nodes, maxDepth, 1, map[string]bool{})
}

func prepareNodes(nodes []TreeNode, maxDepth, level int, seen map[string]bool) ([]TreeNode, error) {
	if len(nodes) > 0 && maxDepth > 0 && level > maxDepth {
		return nil, NavigationError(fmt.Sprintf("This menu can have %d levels at most.", maxDepth))
	}
	out := make([]TreeNode, 0, len(nodes))
	for _, n := range nodes {
		n.Title, n.URL = strings.TrimSpace(n.Title), strings.TrimSpace(n.URL)
		if n.Entry == "" && n.Title == "" {
			return nil, NavigationError("Every item needs a title.")
		}
		if n.Entry != "" {
			n.URL = "" // the entry's own address is used
		}
		if !ValidLink(n.URL) {
			return nil, NavigationError(fmt.Sprintf("“%s” needs an address such as /about, https://example.com or mailto:hello@example.com.", n.Title))
		}
		if n.ID == "" || seen[n.ID] {
			n.ID = uuid.NewString()
		}
		seen[n.ID] = true
		var err error
		if n.Children, err = prepareNodes(n.Children, maxDepth, level+1, seen); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, nil
}

// ValidLink reports whether an address is safe and complete enough to link to.
// An empty one is valid, since an item can be a heading.
func ValidLink(link string) bool {
	if link == "" || strings.HasPrefix(link, "#") || strings.HasPrefix(link, "?") {
		return true
	}
	u, err := url.Parse(link)
	if err != nil {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "":
		return strings.HasPrefix(link, "/")
	case "http", "https":
		return u.Host != ""
	case "mailto", "tel":
		return u.Opaque != ""
	}
	return false
}

// NavItem is a menu item ready to show.
type NavItem struct {
	ID       string         `json:"id"`
	Title    string         `json:"title"`
	URL      string         `json:"url"` // empty for a heading
	EntryID  string         `json:"entry,omitempty"`
	NewTab   bool           `json:"new_tab"`
	Data     map[string]any `json:"data,omitempty"`
	Children []NavItem      `json:"children"`
	Entry    *Entry         `json:"-"`
}

// ResolveNavigation fills in the titles and addresses of entries. Items whose
// entry isn't published are left out, with what is below them. Protected entries
// stay, because a menu often leads visitors to where they can sign in.
func ResolveNavigation(ctx context.Context, nodes []TreeNode, site ...string) ([]NavItem, error) {
	entries := map[string]*Entry{}
	if ids := NavigationEntries(nodes); len(ids) > 0 {
		q, err := PublishedEntries(ctx)
		if err != nil {
			return nil, err
		}
		if len(site) > 0 {
			q = q.WhereEq("site", site[0])
		}
		rows, err := q.WhereIn("id", ids).Get(ctx)
		if err != nil {
			return nil, err
		}
		for i := range rows {
			entries[rows[i].ID] = &rows[i]
		}
	}
	return resolveNodes(nodes, entries), nil
}

func resolveNodes(nodes []TreeNode, entries map[string]*Entry) []NavItem {
	items := []NavItem{}
	for _, n := range nodes {
		item := NavItem{ID: n.ID, Title: n.Title, URL: n.URL, EntryID: n.Entry, Data: n.Data}
		item.NewTab, _ = n.Data[NewTab].(bool)
		if n.Entry != "" {
			entry, ok := entries[n.Entry]
			if !ok {
				continue
			}
			item.Entry, item.URL = entry, ""
			if item.Title == "" {
				item.Title = entry.Title()
			}
			if entry.URI != nil {
				item.URL = *entry.URI
			}
		} else if !ValidLink(n.URL) {
			item.URL = "" // stored without a check, such as by an import
		}
		item.Children = resolveNodes(n.Children, entries)
		items = append(items, item)
	}
	return items
}

// KeepEntries leaves out the entries that aren't in ids, and what is below them.
func KeepEntries(nodes []TreeNode, ids []string) []TreeNode {
	out := []TreeNode{}
	for _, node := range nodes {
		if node.Entry != "" && !slices.Contains(ids, node.Entry) {
			continue
		}
		node.Children = KeepEntries(node.Children, ids)
		out = append(out, node)
	}
	return out
}

// NavigationEntries returns the IDs of the entries that items link to.
func NavigationEntries(nodes []TreeNode) []string {
	var ids []string
	for _, n := range nodes {
		if n.Entry != "" && !slices.Contains(ids, n.Entry) {
			ids = append(ids, n.Entry)
		}
		for _, id := range NavigationEntries(n.Children) {
			if !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
	}
	return ids
}
