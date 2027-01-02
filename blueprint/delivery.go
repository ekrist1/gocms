package blueprint

import (
	"context"

	"github.com/ekrist1/gocms/field"
)

// Deliver includes explicitly public fields and the conventional title. Nested
// records have their own allowlist. Unknown structured values stay private.
func Deliver(ctx context.Context, schema *ResolvedSchema, data map[string]any) (map[string]any, error) {
	var fields []ResolvedField
	if schema != nil {
		fields = schema.Fields
	}
	out, err := project(ctx, fields, data, true)
	if err != nil {
		return nil, err
	}
	for _, f := range fields {
		if f.Handle == "title" {
			return out, nil
		}
	}
	if title, ok := data["title"].(string); ok {
		out["title"] = title
	}
	return out, nil
}

func project(ctx context.Context, fields []ResolvedField, data map[string]any, top bool) (map[string]any, error) {
	out := map[string]any{}
	for _, f := range fields {
		visible, explicit := f.Raw["api_visible"].(bool)
		if !visible && (explicit || !top || f.Handle != "title") {
			continue
		}
		v, ok := data[f.Handle]
		if !ok {
			continue
		}
		if t, ok := field.From(ctx).Get(f.Type); ok && t.Serialize != nil {
			result, err := t.Serialize(ctx, t.Field(f.Handle, f.Display, f.Raw), v)
			if err != nil {
				return nil, err
			}
			out[f.Handle] = result
			continue
		}
		switch f.Type {
		case "bard":
			rich, err := richText(ctx, f, v)
			if err != nil {
				return nil, err
			}
			out[f.Handle] = rich
		case "grid", "group", "replicator":
			list := []map[string]any{}
			for _, row := range f.rows(ctx, f.Handle, v) {
				child, err := project(ctx, row.fields, row.data, false)
				if err != nil {
					return nil, err
				}
				if f.Type == "group" {
					out[f.Handle] = child
					continue
				}
				if f.Type == "replicator" {
					child["type"] = stringVal(row.data["type"])
				}
				list = append(list, child)
			}
			if f.Type != "group" {
				out[f.Handle] = list
			}
		default:
			if scalar(v) {
				out[f.Handle] = v
			} else if list, ok := v.([]any); ok {
				values := []any{}
				for _, x := range list {
					if scalar(x) {
						values = append(values, x)
					}
				}
				out[f.Handle] = values
			}
		}
	}
	return out, nil
}

func scalar(v any) bool {
	switch v.(type) {
	case nil, string, bool, int, int64, float64:
		return true
	}
	return false
}

// Rich text has both editor nodes and embedded sets. Only the formatting
// attributes below are public. Set values use their own field definitions.
func richText(ctx context.Context, f ResolvedField, v any) (any, error) {
	switch node := v.(type) {
	case []any:
		list := make([]any, 0, len(node))
		for _, child := range node {
			x, err := richText(ctx, f, child)
			if err != nil {
				return nil, err
			}
			if x != nil {
				list = append(list, x)
			}
		}
		return list, nil
	case map[string]any:
		kind := stringVal(node["type"])
		out := map[string]any{"type": kind}
		if text, ok := node["text"].(string); ok && kind == "text" {
			out["text"] = text
		}
		attrs, _ := node["attrs"].(map[string]any)
		if kind == "set" {
			values, _ := attrs["values"].(map[string]any)
			name := stringVal(values["type"])
			config := FindSet(f.Sets, name)
			if config == nil || values["enabled"] == false {
				return nil, nil
			}
			items, _ := config["fields"].([]any)
			data, err := project(ctx, ResolveFields(ctx, items), values, false)
			if err != nil {
				return nil, err
			}
			data["type"] = name
			out["attrs"] = map[string]any{"values": data}
			return out, nil
		}
		allowed := map[string]any{}
		for _, key := range []string{"level", "href", "target", "rel", "src", "alt", "title", "start", "colspan", "rowspan"} {
			if value, ok := attrs[key]; ok && scalar(value) {
				allowed[key] = value
			}
		}
		if len(allowed) > 0 {
			out["attrs"] = allowed
		}
		for _, key := range []string{"content", "marks"} {
			if children, ok := node[key].([]any); ok {
				result, err := richText(ctx, f, children)
				if err != nil {
					return nil, err
				}
				out[key] = result
			}
		}
		return out, nil
	case string:
		return node, nil
	}
	return nil, nil
}
