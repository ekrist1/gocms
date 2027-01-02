package models

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

var ErrStructure = errors.New("invalid collection structure")

func (s *CollectionStructure) HasRoot() bool {
	return s != nil && (s.Root || s.ExpectsRoot)
}

// CollectionOrder is the tree of one site and its entries in reading order.
type CollectionOrder struct {
	Items   []TreeNode
	Entries []Entry
	Depth   map[string]int
	tree    Tree
}

func orderedRows(ctx context.Context, handle, site string) ([]Entry, error) {
	return model.Query[Entry]().WhereEq("collection", handle).WhereEq("site", site).
		OrderByDesc("updated_at").OrderBy("id").Get(ctx)
}

// ReadOrder also handles imported trees and collections enabled before a tree
// existed. Unplaced entries follow the tree. A missing parent promotes its children.
func ReadOrder(ctx context.Context, col *Collection, site string) (*CollectionOrder, error) {
	rows, err := orderedRows(ctx, col.Handle, site)
	if err != nil {
		return nil, err
	}
	tree, err := model.Query[Tree]().WhereEq("type", "collection").WhereEq("handle", col.Handle).WhereEq("site", site).First(ctx)
	if db.IsNotFound(err) {
		tree = Tree{Handle: col.Handle, Site: site, Type: "collection", Settings: db.NewJSON(map[string]any{})}
	} else if err != nil {
		return nil, err
	}
	byID := make(map[string]Entry, len(rows))
	for _, e := range rows {
		byID[e.ID] = e
	}
	out := &CollectionOrder{tree: tree, Depth: map[string]int{}}
	var walk func([]TreeNode, int) []TreeNode
	walk = func(nodes []TreeNode, depth int) []TreeNode {
		result := []TreeNode{}
		for _, n := range nodes {
			e, ok := byID[n.Entry]
			if !ok {
				result = append(result, walk(n.Children, depth)...)
				continue
			}
			delete(byID, n.Entry)
			out.Entries = append(out.Entries, e)
			out.Depth[e.ID] = depth
			n.Children = walk(n.Children, depth+1)
			result = append(result, n)
		}
		return result
	}
	out.Items = walk(tree.Tree.V, 0)
	if len(byID) == 0 {
		return out, nil
	}
	// Preserve pre-existing order values. Older pages collections use "home"
	// for the root before their first tree has been saved.
	slices.SortStableFunc(rows, func(a, b Entry) int {
		if a.Order != nil && b.Order != nil {
			return cmp.Compare(*a.Order, *b.Order)
		}
		if a.Order != nil {
			return -1
		}
		if b.Order != nil {
			return 1
		}
		if col.Settings.V.Structure.HasRoot() && (a.Slug == "home") != (b.Slug == "home") {
			if a.Slug == "home" {
				return -1
			}
			return 1
		}
		return 0
	})
	for _, e := range rows {
		if _, ok := byID[e.ID]; ok {
			out.Items = append(out.Items, TreeNode{Entry: e.ID})
			out.Entries = append(out.Entries, e)
		}
	}
	return out, nil
}

// SaveOrder replaces the complete tree. A stale list must not silently drop
// entries created in a different tab or move entries from another site.
func SaveOrder(ctx context.Context, handle, site string, items []TreeNode) ([]TreeNode, error) {
	var saved []TreeNode
	err := db.Transaction(ctx, func(tx context.Context) error {
		col, err := lockedCollection(tx, handle)
		if err != nil {
			return err
		}
		if col.Settings.V.Structure == nil {
			return fmt.Errorf("%w: enable ordering first", ErrStructure)
		}
		order, err := ReadOrder(tx, &col, site)
		if err != nil {
			return err
		}
		// Reordering grants no ability to edit an entry's title or metadata.
		// Keep metadata from imported nodes while taking only the new positions.
		original := map[string]TreeNode{}
		var collect func([]TreeNode)
		collect = func(nodes []TreeNode) {
			for _, n := range nodes {
				original[n.Entry] = n
				collect(n.Children)
			}
		}
		collect(order.Items)
		var move func([]TreeNode) []TreeNode
		move = func(nodes []TreeNode) []TreeNode {
			result := make([]TreeNode, 0, len(nodes))
			for _, node := range nodes {
				old := original[node.Entry]
				old.Children = move(node.Children)
				result = append(result, old)
			}
			return result
		}
		order.Items = move(items)
		if err := order.write(tx, &col, false); err != nil {
			return err
		}
		saved = order.Items
		return nil
	})
	return saved, err
}

func lockedCollection(ctx context.Context, handle string) (Collection, error) {
	return model.Query[Collection]().WhereEq("handle", handle).LockForUpdate().First(ctx)
}

func treeRoutes(col *Collection, site string) bool {
	pattern := col.RoutePattern(site)
	if col.Settings.V.Structure == nil {
		return false
	}
	if col.Settings.V.Structure.HasRoot() {
		return true
	}
	for _, token := range routeVariable.FindAllString(pattern, -1) {
		switch strings.Trim(token, "{} \t") {
		case "parent_uri", "depth":
			return true
		}
	}
	return false
}

// syncOrder materializes tree order for paginated queries without changing
// editorial timestamps. Called inside the same transaction as the source change.
func syncOrder(ctx context.Context, col *Collection, site string, reroute bool) error {
	order, err := ReadOrder(ctx, col, site)
	if err != nil {
		return err
	}
	return order.write(ctx, col, reroute)
}

func (o *CollectionOrder) write(ctx context.Context, col *Collection, reroute bool) error {
	s := col.Settings.V.Structure
	reroute = reroute || treeRoutes(col, o.tree.Site)
	byID := make(map[string]*Entry, len(o.Entries))
	for i := range o.Entries {
		e := &o.Entries[i]
		byID[e.ID] = e
	}
	seen := map[string]bool{}
	var index int64
	var visit func([]TreeNode, int, string) error
	visit = func(nodes []TreeNode, depth int, parent string) error {
		if len(nodes) > 0 && s.MaxDepth > 0 && depth > s.MaxDepth {
			if s.MaxDepth == 1 {
				return fmt.Errorf("%w: move all entries to the top level before choosing a flat list", ErrStructure)
			}
			return fmt.Errorf("%w: this collection allows at most %d levels", ErrStructure, s.MaxDepth)
		}
		for _, n := range nodes {
			e := byID[n.Entry]
			if e == nil {
				return fmt.Errorf("%w: each entry must occur exactly once in its own collection and site", ErrStructure)
			}
			delete(byID, n.Entry)
			index++
			changes := db.Values{}
			if e.Order == nil || *e.Order != index {
				changes["order"] = index
			}
			if reroute {
				uri := e.computeURI(col, parent, depth, index == 1 && s.HasRoot())
				if uri != nil && !ValidRoute(*uri) {
					return ErrInvalidRoute
				}
				if !equalURI(e.URI, uri) {
					moved := *e
					moved.URI = uri
					if err := redirectMovedEntry(ctx, col, &moved, e); err != nil {
						return err
					}
					changes["uri"] = uri
					changes["version"] = e.Version + 1
				}
				e.URI = uri
			}
			path := ""
			if e.URI != nil {
				path = *e.URI
				if seen[path] {
					return fmt.Errorf("%w: %s", ErrRouteConflict, path)
				}
				seen[path] = true
			}
			if len(changes) > 0 {
				if _, err := db.Table("entries").WhereEq("id", e.ID).Update(ctx, changes); err != nil {
					return err
				}
			}
			if err := visit(n.Children, depth+1, path); err != nil {
				return err
			}
		}
		return nil
	}
	if err := visit(o.Items, 1, ""); err != nil {
		return err
	}
	if len(byID) != 0 {
		return fmt.Errorf("%w: the entry list changed, reload before saving", ErrStructure)
	}
	if len(seen) > 0 {
		paths := slices.Collect(maps.Keys(seen))
		for batch := range slices.Chunk(paths, 500) {
			n, err := model.Query[Entry]().WhereEq("site", o.tree.Site).WhereNe("collection", col.Handle).WhereIn("uri", batch).Count(ctx)
			if err != nil {
				return err
			}
			if n > 0 {
				return ErrRouteConflict
			}
		}
	}
	if o.Items == nil {
		o.Items = []TreeNode{}
	}
	if o.tree.ID == 0 {
		o.tree.Tree = db.NewJSON(o.Items)
		return model.Create(ctx, &o.tree)
	}
	return model.Update(ctx, &o.tree, db.Values{"tree": db.NewJSON(o.Items)})
}

func equalURI(a, b *string) bool { return a == b || a != nil && b != nil && *a == *b }
