package blueprint

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/ekrist1/gocms/field"
	"github.com/ekrist1/gocms/models"
)

// ResolvedField represents a single flattened field definition resolved from a
// Statamic Blueprint (including imported Fieldsets).
type ResolvedField struct {
	Handle       string         `json:"handle"`
	Tab          string         `json:"tab"`
	Section      string         `json:"section"`
	Type         string         `json:"type"`
	Display      string         `json:"display"`
	Instructions string         `json:"instructions,omitempty"`
	Placeholder  string         `json:"placeholder,omitempty"`
	Default      any            `json:"default,omitempty"`
	Width        int            `json:"width,omitempty"`
	Validate     []string       `json:"validate,omitempty"`
	Options      map[string]any `json:"options,omitempty"`
	Sets         map[string]any `json:"sets,omitempty"`
	Raw          map[string]any `json:"raw,omitempty"`
}

// ResolvedTab represents a tab containing sections and fields for rendering in the CP.
type ResolvedTab struct {
	Handle   string            `json:"handle"`
	Display  string            `json:"display"`
	Sections []ResolvedSection `json:"sections"`
}

// ResolvedSection groups fields inside a tab.
type ResolvedSection struct {
	Display      string          `json:"display"`
	Instructions string          `json:"instructions,omitempty"`
	Fields       []ResolvedField `json:"fields"`
}

// ResolvedSchema is the fully expanded Statamic blueprint (with fieldset imports resolved).
type ResolvedSchema struct {
	Handle    string          `json:"handle"`
	Namespace string          `json:"namespace"`
	Title     string          `json:"title"`
	Tabs      []ResolvedTab   `json:"tabs"`
	Fields    []ResolvedField `json:"fields"`
}

// CoreFieldtypes lists the Statamic-compatible fieldtypes supported by gocms.
var CoreFieldtypes = field.Core

// FindAndResolve loads a blueprint from the database by namespace & handle and resolves
// all tabs, sections, fields, and fieldset imports.
func FindAndResolve(ctx context.Context, namespace, handle string) (*ResolvedSchema, error) {
	bp, err := model.Query[models.Blueprint]().
		WhereEq("namespace", namespace).
		WhereEq("handle", handle).
		First(ctx)
	if err != nil {
		if !db.IsNotFound(err) || (handle != "" && !strings.HasSuffix(namespace, "."+handle)) {
			return nil, err
		}
		bp, err = model.Query[models.Blueprint]().
			WhereEq("namespace", namespace).
			OrderBy("id").
			First(ctx)
		if err != nil {
			return nil, err
		}
	}
	return Resolve(ctx, &bp)
}

// ErrDefinition identifies a blueprint that cannot safely be used for editing.
var ErrDefinition = errors.New("invalid blueprint")

// CheckDefinition validates the same proposed definition in both management interfaces.
func CheckDefinition(ctx context.Context, bp models.Blueprint) error {
	if strings.TrimSpace(bp.Namespace) == "" || strings.TrimSpace(bp.Handle) == "" {
		return fmt.Errorf("%w: namespace and handle are required", ErrDefinition)
	}
	s, err := Resolve(ctx, &bp)
	if err != nil {
		return err
	}
	if len(s.Tabs) == 0 {
		return fmt.Errorf("%w: add a tab, section or field list", ErrDefinition)
	}
	seen := map[string]bool{}
	for _, f := range s.Fields {
		if seen[f.Handle] {
			return fmt.Errorf("%w: duplicate field %q", ErrDefinition, f.Handle)
		}
		seen[f.Handle] = true
	}
	return nil
}

// Resolve expands a models.Blueprint into a ResolvedSchema, resolving any `import`
// references against the `fieldsets` table.
func Resolve(ctx context.Context, bp *models.Blueprint) (*ResolvedSchema, error) {
	var failure error
	ctx = context.WithValue(ctx, resolutionKey{}, &failure)
	schema, err := resolve(ctx, bp)
	if failure != nil {
		return nil, failure
	}
	return schema, err
}

type resolutionKey struct{}

func fieldsetError(ctx context.Context, handle string, err error) {
	if p, ok := ctx.Value(resolutionKey{}).(*error); ok && *p == nil {
		if db.IsNotFound(err) {
			*p = fmt.Errorf("%w: fieldset %q does not exist", ErrDefinition, handle)
		} else {
			*p = fmt.Errorf("resolve %q: %w", handle, err)
		}
	}
}

func resolve(ctx context.Context, bp *models.Blueprint) (*ResolvedSchema, error) {
	if bp == nil {
		return nil, fmt.Errorf("blueprint: nil blueprint")
	}

	out := &ResolvedSchema{
		Handle:    bp.Handle,
		Namespace: bp.Namespace,
		Title:     bp.Title(),
	}

	data := bp.Data.V
	if data == nil {
		return out, nil
	}

	// Statamic blueprints organize fields under tabs -> sections -> fields,
	// or directly under sections -> fields, or flat fields.
	if tabsRaw, ok := data["tabs"].(map[string]any); ok {
		// Order "main" first, then remaining keys alphabetically for deterministic rendering.
		tabKeys := make([]string, 0, len(tabsRaw))
		for k := range tabsRaw {
			tabKeys = append(tabKeys, k)
		}
		slices.SortFunc(tabKeys, func(a, b string) int {
			if a == "main" {
				return -1
			}
			if b == "main" {
				return 1
			}
			return strings.Compare(a, b)
		})

		for _, tabHandle := range tabKeys {
			tabMap, _ := tabsRaw[tabHandle].(map[string]any)
			if tabMap == nil {
				continue
			}
			tabDisplay := stringVal(tabMap["display"])
			if tabDisplay == "" {
				tabDisplay = titleCase(tabHandle)
			}
			rtab := ResolvedTab{Handle: tabHandle, Display: tabDisplay}

			if sectionsSlice, ok := tabMap["sections"].([]any); ok {
				for _, secAny := range sectionsSlice {
					secMap, _ := secAny.(map[string]any)
					if secMap == nil {
						continue
					}
					rsec := resolveSection(ctx, tabHandle, secMap)
					rtab.Sections = append(rtab.Sections, rsec)
					out.Fields = append(out.Fields, rsec.Fields...)
				}
			} else if fieldsSlice, ok := tabMap["fields"].([]any); ok {
				rsec := ResolvedSection{Display: tabDisplay}
				rsec.Fields = resolveFieldList(ctx, tabHandle, tabDisplay, fieldsSlice, "", nil)
				rtab.Sections = append(rtab.Sections, rsec)
				out.Fields = append(out.Fields, rsec.Fields...)
			}
			out.Tabs = append(out.Tabs, rtab)
		}
		return out, nil
	}

	if sectionsSlice, ok := data["sections"].([]any); ok {
		rtab := ResolvedTab{Handle: "main", Display: "Main"}
		for _, secAny := range sectionsSlice {
			secMap, _ := secAny.(map[string]any)
			if secMap == nil {
				continue
			}
			rsec := resolveSection(ctx, "main", secMap)
			rtab.Sections = append(rtab.Sections, rsec)
			out.Fields = append(out.Fields, rsec.Fields...)
		}
		out.Tabs = append(out.Tabs, rtab)
		return out, nil
	}

	if fieldsSlice, ok := data["fields"].([]any); ok {
		fields := resolveFieldList(ctx, "main", "Main", fieldsSlice, "", nil)
		out.Tabs = []ResolvedTab{{
			Handle:   "main",
			Display:  "Main",
			Sections: []ResolvedSection{{Display: "Main", Fields: fields}},
		}}
		out.Fields = fields
	}

	return out, nil
}

func resolveSection(ctx context.Context, tabHandle string, secMap map[string]any) ResolvedSection {
	secDisplay := stringVal(secMap["display"])
	rsec := ResolvedSection{
		Display:      secDisplay,
		Instructions: stringVal(secMap["instructions"]),
	}
	if fieldsSlice, ok := secMap["fields"].([]any); ok {
		rsec.Fields = resolveFieldList(ctx, tabHandle, secDisplay, fieldsSlice, "", nil)
	}
	return rsec
}

// ResolveFields resolves the fields inside a grid, group or set.
func ResolveFields(ctx context.Context, items []any) []ResolvedField {
	return resolveFieldList(ctx, "", "", items, "", nil)
}

func resolveFieldList(ctx context.Context, tabHandle, secDisplay string, items []any, prefix string, stack []string) []ResolvedField {
	var fields []ResolvedField
	for _, itemAny := range items {
		item, _ := itemAny.(map[string]any)
		if item == nil {
			continue
		}

		// Handle Statamic fieldset import: { import: "seo", prefix: "seo_" }
		if importHandle := stringVal(item["import"]); importHandle != "" {
			if slices.Contains(stack, importHandle) || len(stack) >= 16 {
				continue
			}
			importPrefix := prefix + stringVal(item["prefix"])
			fs, err := model.Query[models.Fieldset]().WhereEq("handle", importHandle).First(ctx)
			if err != nil {
				fieldsetError(ctx, importHandle, err)
			}
			if err == nil && fs.Data.V != nil {
				if fsFields, ok := fs.Data.V["fields"].([]any); ok {
					fields = append(fields, resolveFieldList(ctx, tabHandle, secDisplay, fsFields, importPrefix, append(slices.Clone(stack), importHandle))...)
				}
			}
			continue
		}

		handle := prefix + stringVal(item["handle"])
		if handle == "" {
			continue
		}

		fieldCfg := map[string]any{}
		inside := stack
		switch f := item["field"].(type) {
		case map[string]any:
			fieldCfg = f
		case string:
			// Statamic single-field import syntax: `field: common.title`
			if fsHandle, fieldHandle, ok := strings.Cut(f, "."); ok && !slices.Contains(stack, fsHandle) {
				inside = append(slices.Clone(stack), fsHandle)
				found := false
				fs, err := model.Query[models.Fieldset]().WhereEq("handle", fsHandle).First(ctx)
				if err != nil {
					fieldsetError(ctx, fsHandle, err)
				}
				if err == nil && fs.Data.V != nil {
					if fsFields, ok := fs.Data.V["fields"].([]any); ok {
						for _, subAny := range fsFields {
							sub, _ := subAny.(map[string]any)
							if sub != nil && stringVal(sub["handle"]) == fieldHandle {
								if subCfg, ok := sub["field"].(map[string]any); ok {
									fieldCfg = subCfg
									found = true
								}
							}
						}
					}
				}
				if !found && err == nil {
					fieldsetError(ctx, f, fmt.Errorf("%w: no such field", ErrDefinition))
				}
			}
		}

		fieldCfg = expand(ctx, fieldCfg, inside)
		rf := ResolvedField{
			Handle:       handle,
			Tab:          tabHandle,
			Section:      secDisplay,
			Type:         stringVal(fieldCfg["type"]),
			Display:      stringVal(fieldCfg["display"]),
			Instructions: stringVal(fieldCfg["instructions"]),
			Placeholder:  stringVal(fieldCfg["placeholder"]),
			Default:      fieldCfg["default"],
			Width:        intVal(fieldCfg["width"], 100),
			Validate:     parseValidate(fieldCfg["validate"]),
			Raw:          fieldCfg,
		}
		if rf.Type == "" {
			rf.Type = "text"
		}
		if rf.Display == "" {
			rf.Display = titleCase(handle)
		}
		if opts, ok := fieldCfg["options"].(map[string]any); ok {
			rf.Options = opts
		}
		if sets, ok := fieldCfg["sets"].(map[string]any); ok {
			rf.Sets = sets
		}
		fields = append(fields, rf)
	}
	return fields
}

// SetsJSON returns a field's Bard/Replicator sets as JSON for the CP frontend editor.
func (f ResolvedField) SetsJSON() string {
	if len(f.Sets) == 0 {
		return "{}"
	}
	b, err := json.Marshal(f.Sets)
	if err != nil {
		return "{}"
	}
	return string(b)
}

// EditorJSON returns the settings that the rich text editor reads from a Bard field.
func (f ResolvedField) EditorJSON() string {
	settings := map[string]any{}
	for _, key := range []string{"buttons", "builtin_sets", "container", "placeholder"} {
		if v, ok := f.Raw[key]; ok && v != nil {
			settings[key] = v
		}
	}
	b, err := json.Marshal(settings)
	if err != nil {
		return "{}"
	}
	return string(b)
}

func parseValidate(v any) []string {
	switch val := v.(type) {
	case string:
		if val == "" {
			return nil
		}
		parts := strings.Split(val, "|")
		out := make([]string, 0, len(parts))
		for _, p := range parts {
			if p = strings.TrimSpace(p); p != "" {
				out = append(out, p)
			}
		}
		return out
	case []any:
		out := make([]string, 0, len(val))
		for _, item := range val {
			if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
		return out
	case []string:
		return val
	default:
		return nil
	}
}

func stringVal(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func intVal(v any, fallback int) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	default:
		return fallback
	}
}

func titleCase(handle string) string {
	parts := strings.FieldsFunc(handle, func(r rune) bool {
		return r == '_' || r == '-'
	})
	for i, p := range parts {
		if len(p) > 0 {
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return strings.Join(parts, " ")
}
