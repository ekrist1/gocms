package blueprint

import (
	"context"
	"maps"
	"strconv"
	"strings"
)

// expand resolves the fieldsets inside a field's own fields and sets, so that
// whoever reads the configuration finds plain fields. stack holds the fieldsets
// being resolved. One that contains itself is left out.
func expand(ctx context.Context, config map[string]any, stack []string) map[string]any {
	_, hasFields := config["fields"].([]any)
	_, hasSets := config["sets"].(map[string]any)
	if !hasFields && !hasSets {
		return config
	}
	out := maps.Clone(config)
	if items, ok := config["fields"].([]any); ok {
		out["fields"] = expandItems(ctx, items, stack)
	}
	if sets, ok := config["sets"].(map[string]any); ok {
		// A group of sets has sets too, so this handles both.
		expanded := make(map[string]any, len(sets))
		for name, set := range sets {
			if config, ok := set.(map[string]any); ok {
				set = expand(ctx, config, stack)
			}
			expanded[name] = set
		}
		out["sets"] = expanded
	}
	return out
}

func expandItems(ctx context.Context, items []any, stack []string) []any {
	out := make([]any, 0, len(items))
	for _, item := range items {
		row, ok := item.(map[string]any)
		if !ok {
			continue
		}
		_, isReference := row["field"].(string)
		if isReference || stringVal(row["import"]) != "" {
			for _, f := range resolveFieldList(ctx, "", "", []any{row}, "", stack) {
				out = append(out, map[string]any{"handle": f.Handle, "field": f.Raw})
			}
			continue
		}
		if config, ok := row["field"].(map[string]any); ok {
			row = maps.Clone(row)
			row["field"] = expand(ctx, config, stack)
		}
		out = append(out, row)
	}
	return out
}

// FindSet finds a set by name. Statamic may put sets in groups.
func FindSet(sets map[string]any, name string) map[string]any {
	if set, ok := sets[name].(map[string]any); ok && set["sets"] == nil {
		return set
	}
	for _, group := range sets {
		if group, ok := group.(map[string]any); ok {
			if inner, ok := group["sets"].(map[string]any); ok {
				if set := FindSet(inner, name); set != nil {
					return set
				}
			}
		}
	}
	return nil
}

// row is a group, a row of a grid or replicator, or a set in rich text.
type row struct {
	path   string // such as "blocks.0" or "content.2.attrs.values"
	fields []ResolvedField
	data   map[string]any
}

// rows returns the values inside a grid, group, replicator or rich text with
// their fields.
func (f ResolvedField) rows(ctx context.Context, path string, value any) []row {
	fieldsOf := func(config map[string]any) []ResolvedField {
		items, _ := config["fields"].([]any)
		return ResolveFields(ctx, items)
	}
	switch f.Type {
	case "group":
		data, ok := value.(map[string]any)
		if ok || value == nil {
			// An empty group can still have required fields.
			return []row{{path, fieldsOf(f.Raw), data}}
		}
	case "grid", "replicator":
		items, _ := value.([]any)
		var out []row
		for i, item := range items {
			data, ok := item.(map[string]any)
			if !ok {
				continue
			}
			config := f.Raw
			if f.Type == "replicator" {
				config = FindSet(f.Sets, stringVal(data["type"]))
			}
			out = append(out, row{path + "." + strconv.Itoa(i), fieldsOf(config), data})
		}
		return out
	case "bard":
		if doc, ok := value.(map[string]any); ok {
			path, value = path+".content", doc["content"]
		}
		var out []row
		// Sets can be inside other blocks, such as quotes and table cells.
		var walk func(path string, nodes any)
		walk = func(path string, nodes any) {
			list, _ := nodes.([]any)
			for i, item := range list {
				node, _ := item.(map[string]any)
				at := path + "." + strconv.Itoa(i)
				if node["type"] != "set" {
					walk(at+".content", node["content"])
					continue
				}
				attrs, _ := node["attrs"].(map[string]any)
				if values, ok := attrs["values"].(map[string]any); ok {
					config := FindSet(f.Sets, stringVal(values["type"]))
					out = append(out, row{at + ".attrs.values", fieldsOf(config), values})
				}
			}
		}
		walk(path, value)
		return out
	}
	return nil
}

// In returns the messages for a field and for the fields inside it, which have
// keys such as "blocks.0.title".
func (e ValidationErrors) In(handle string) ValidationErrors {
	out := ValidationErrors{}
	for key, messages := range e {
		if key == handle || strings.HasPrefix(key, handle+".") {
			out[key] = messages
		}
	}
	return out
}

// Remove takes the refused values out of data.
func (e ValidationErrors) Remove(data map[string]any) {
	for key := range e {
		path := strings.Split(key, ".")
		var at any = data
		for _, part := range path[:len(path)-1] {
			switch v := at.(type) {
			case map[string]any:
				at = v[part]
			case []any:
				at = nil
				if i, err := strconv.Atoi(part); err == nil && i < len(v) {
					at = v[i]
				}
			}
		}
		if row, ok := at.(map[string]any); ok {
			delete(row, path[len(path)-1])
		}
	}
}
