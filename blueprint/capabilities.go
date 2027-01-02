package blueprint

import (
	"context"
	"strings"

	"github.com/ekrist1/gocms/field"
)

// WalkValues visits stored fields, including nested grids and rich text sets.
func WalkValues(ctx context.Context, fields []ResolvedField, data map[string]any, visit func(ResolvedField, map[string]any) error) error {
	for _, f := range fields {
		if data[f.Handle] == nil {
			continue
		}
		if err := visit(f, data); err != nil {
			return err
		}
		for _, r := range f.rows(ctx, f.Handle, data[f.Handle]) {
			if err := WalkValues(ctx, r.fields, r.data, visit); err != nil {
				return err
			}
		}
	}
	return nil
}

// Migrate applies registered converters in place to an isolated document.
func Migrate(ctx context.Context, s *ResolvedSchema, data map[string]any) error {
	return WalkValues(ctx, s.Fields, data, func(f ResolvedField, row map[string]any) error {
		t, ok := field.From(ctx).Get(f.Type)
		if !ok || t.Migrate == nil {
			return nil
		}
		v, err := t.Migrate(ctx, t.Field(f.Handle, f.Display, f.Raw), row[f.Handle])
		if err == nil {
			row[f.Handle] = v
		}
		return err
	})
}

// Describe returns plain text for search and listing, and qualified asset references.
func Describe(ctx context.Context, s *ResolvedSchema, data map[string]any) (string, string, []string) {
	var search, preview, refs []string
	_ = WalkValues(ctx, s.Fields, data, func(f ResolvedField, row map[string]any) error {
		v := row[f.Handle]
		if f.Type == "assets" {
			if c, _ := f.Raw["container"].(string); c != "" {
				add := func(v any) {
					if path, ok := v.(string); ok && path != "" && !strings.Contains(path, "::") {
						refs = append(refs, c+"::"+path)
					}
				}
				add(v)
				if list, ok := v.([]any); ok {
					for _, p := range list {
						add(p)
					}
				}
			}
		}
		enabled, _ := f.Raw["cp_searchable"].(bool)
		if enabled {
			if text, ok := v.(string); ok {
				search = append(search, text)
			}
		}
		if t, ok := field.From(ctx).Get(f.Type); ok {
			def := t.Field(f.Handle, f.Display, f.Raw)
			if t.Index != nil {
				search = append(search, t.Index(def, v))
			}
			if t.Preview != nil {
				preview = append(preview, t.Preview(def, v))
			}
			if t.References != nil {
				refs = append(refs, t.References(def, v)...)
			}
		}
		return nil
	})
	return strings.Join(search, " "), strings.Join(preview, " · "), refs
}
