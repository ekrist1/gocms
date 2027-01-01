package cp

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/ekrist1/gocms/field"
)

const invalidJSON = "Invalid JSON. Correct it before saving."

// inputText is how a text input shows a value.
func inputText(v any) string {
	switch v := v.(type) {
	case nil:
		return ""
	case string:
		return v
	}
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(b)
}

// ownControl lists the types whose control handles lists and objects.
var ownControl = []string{
	"bard", "assets", "select", "radio", "button_group", "checkboxes", "entries", "terms", "toggle",
	"grid", "group", "replicator", "array", "table",
}

// chooseControl picks the control for values that the type's usual one would
// damage, and for types from other packages. badJSON is set when the submitted
// JSON was refused, so that the person can correct it in the same control.
func (ff *EntryFormField) chooseControl(types *field.Types, badJSON bool) error {
	switch ff.Type {
	case "grid", "group", "replicator", "checkboxes", "select":
		if ff.Type == "select" && !ff.Multiple {
			break
		}
		config, err := json.Marshal(ff.Raw)
		if err != nil {
			return err
		}
		value, err := json.Marshal(ff.Value)
		if err != nil {
			return err
		}
		ff.Control, ff.Config, ff.JSONValue = "form", string(config), string(value)
		return nil
	}
	structured := false
	switch v := ff.Value.(type) {
	case map[string]any:
		structured = true
	case []any:
		// A list of text has its own input. Commas in an item would split it.
		structured = ff.Type != "list" || slices.ContainsFunc(v, func(item any) bool {
			s, ok := item.(string)
			return !ok || slices.Contains([]byte(s), ',')
		})
	}
	if t, ok := types.Get(ff.Type); ok && t.Element != "" {
		config, err := json.Marshal(t.Field(ff.Handle, ff.Display, ff.Raw).Config)
		if err != nil {
			return err
		}
		value, err := json.Marshal(ff.Value)
		if err != nil {
			return err
		}
		ff.Control, ff.Element, ff.Config, ff.JSONValue = "element", t.Element, string(config), string(value)
		return nil
	} else if !ok && !slices.Contains(field.Core, ff.Type) {
		ff.Missing = true
		if structured {
			ff.Control = "kept"
		}
		return nil
	}
	if (structured || badJSON) && !slices.Contains(ownControl, ff.Type) {
		ff.Control = "json"
	}
	return nil
}

// elementTypes describes the types with an element, for fields inside other fields.
func elementTypes(types *field.Types) (string, error) {
	out := map[string]any{}
	for _, t := range types.All() {
		if t.Element != "" {
			out[t.Handle] = map[string]any{"element": t.Element, "config": t.Defaults()}
		}
	}
	b, err := json.Marshal(out)
	return string(b), err
}
