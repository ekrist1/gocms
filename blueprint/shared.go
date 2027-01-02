package blueprint

import (
	"context"
	"maps"
	"regexp"
	"slices"

	"go.laravel.com/model"

	"github.com/ekrist1/gocms/models"
)

// A field uses a shared set by naming it, as in {"video": {"shared": true}}.

// How deep shared sets resolve inside each other. Sets that hold each other
// would otherwise multiply.
const sharedDepth = 3

const sharedKey = "set:" // tells sets from fieldsets among those being resolved

func isShared(set any) bool {
	config, ok := set.(map[string]any)
	return ok && config["shared"] == true
}

// expandSets resolves the sets of a field, or of a group of sets. Shared sets
// that don't exist, or that contain themselves, are left out.
func expandSets(ctx context.Context, sets map[string]any, stack []string) map[string]any {
	depth := 0
	for _, name := range stack {
		if len(name) > len(sharedKey) && name[:len(sharedKey)] == sharedKey {
			depth++
		}
	}
	var wanted []string
	for handle, set := range sets {
		if isShared(set) && depth < sharedDepth && !slices.Contains(stack, sharedKey+handle) {
			wanted = append(wanted, handle)
		}
	}
	found := map[string]map[string]any{}
	if len(wanted) > 0 {
		rows, err := model.Query[models.SharedSet]().WhereIn("handle", wanted).Get(ctx)
		if err != nil {
			fieldsetError(ctx, "shared sets", err)
		}
		for _, row := range rows {
			found[row.Handle] = row.Data.V
		}
	}
	out := make(map[string]any, len(sets))
	for handle, set := range sets {
		if isShared(set) {
			data, ok := found[handle]
			if !ok {
				continue
			}
			config := maps.Clone(data)
			if config == nil {
				config = map[string]any{}
			}
			// Each field has an order of its own.
			delete(config, "order")
			if order, ok := set.(map[string]any)["order"]; ok {
				config["order"] = order
			}
			out[handle] = expand(ctx, config, append(slices.Clone(stack), sharedKey+handle))
			continue
		}
		if config, ok := set.(map[string]any); ok {
			set = expand(ctx, config, stack)
		}
		out[handle] = set
	}
	return out
}

var sharedHandle = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

// CheckSharedSet returns what is wrong with a shared set, or "".
func CheckSharedSet(handle string, data map[string]any) string {
	if !sharedHandle.MatchString(handle) {
		return "Use letters, digits, underscores or hyphens for the handle."
	}
	items, ok := data["fields"].([]any)
	if !ok {
		return "A set needs a list of fields."
	}
	for _, item := range items {
		// Blocks and sets store these themselves.
		row, _ := item.(map[string]any)
		if name := stringVal(row["handle"]); slices.Contains([]string{"id", "type", "enabled"}, name) {
			return "“" + name + "” is used by the set itself. Choose another handle for the field."
		}
	}
	return ""
}

// SharedSetUses returns the titles of the blueprints, fieldsets and shared sets
// that use a shared set.
func SharedSetUses(ctx context.Context, handle string) ([]string, error) {
	var uses []string
	blueprints, err := model.Query[models.Blueprint]().OrderBy("namespace").OrderBy("handle").Get(ctx)
	if err != nil {
		return nil, err
	}
	for _, row := range blueprints {
		if usesShared(row.Data.V, handle) {
			uses = append(uses, row.Title())
		}
	}
	fieldsets, err := model.Query[models.Fieldset]().OrderBy("handle").Get(ctx)
	if err != nil {
		return nil, err
	}
	for _, row := range fieldsets {
		if usesShared(row.Data.V, handle) {
			uses = append(uses, row.Title())
		}
	}
	sets, err := model.Query[models.SharedSet]().OrderBy("handle").Get(ctx)
	if err != nil {
		return nil, err
	}
	for _, row := range sets {
		// A set that only holds itself can go.
		if row.Handle != handle && usesShared(row.Data.V, handle) {
			uses = append(uses, row.Title())
		}
	}
	return uses, nil
}

func usesShared(v any, handle string) bool {
	switch v := v.(type) {
	case map[string]any:
		if sets, ok := v["sets"].(map[string]any); ok && isShared(sets[handle]) {
			return true
		}
		for _, inner := range v {
			if usesShared(inner, handle) {
				return true
			}
		}
	case []any:
		return slices.ContainsFunc(v, func(inner any) bool { return usesShared(inner, handle) })
	}
	return false
}
