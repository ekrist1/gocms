package cp

import (
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/web"

	"github.com/ekrist1/gocms/blueprint"
	"github.com/ekrist1/gocms/field"
)

// EntryFormField prepares a Blueprint field with its current value for the CP form.
type EntryFormField struct {
	blueprint.ResolvedField
	Value     any
	TextValue string
	JSONValue string
	BoolValue bool
	Required  bool
	Choices   string
	Multiple  bool
	Container string
	MaxItems  int
	From      string // collections or taxonomies to choose from
	Related   string // JSON, the chosen entries or terms
	// Control overrides the control for the type: "element", "form", "json" or "kept".
	Control string
	// Missing is set when no package provides the type.
	Missing  bool
	Element  string
	Config   string // JSON, for the element
	Problems string // JSON, messages for the fields inside this one
}

// FieldForm is the part of a page that holds a blueprint's fields, for entries,
// terms and globals. The view cms::cp.fields shows it.
type FieldForm struct {
	Site       string
	Library    string
	FieldTypes string // JSON, for fields inside rich text sets
	Scripts    []field.Asset
	Fields     map[string]EntryFormField
	Tabs       []blueprint.ResolvedTab
	Active     int
	Errors     blueprint.ValidationErrors
}

// fieldForm prepares the fields of schema with the values in data, which value
// reads. Fields in skip have a control of their own on the page.
func (c *Controller) fieldForm(r *web.Request, schema *blueprint.ResolvedSchema, data map[string]any, value func(string) any, site string, errs blueprint.ValidationErrors, skip ...string) (FieldForm, error) {
	types := field.From(r)
	typesJSON, err := elementTypes(types)
	if err != nil {
		return FieldForm{}, err
	}
	formFields := map[string]EntryFormField{}
	library, err := c.assetLibrary(r, data)
	if err != nil {
		return FieldForm{}, err
	}
	active := 0
tabs:
	for i, t := range schema.Tabs {
		for _, f := range schema.Fields {
			if f.Tab == t.Handle && len(errs.In(f.Handle)) > 0 {
				active = i
				break tabs
			}
		}
	}
	for _, f := range schema.Fields {
		if slices.Contains(skip, f.Handle) {
			continue
		}
		val := value(f.Handle)
		if val == nil && f.Default != nil {
			val = f.Default
		}
		ff := EntryFormField{
			ResolvedField: f,
			Value:         val,
		}
		ff.TextValue = inputText(val)
		switch v := val.(type) {
		case string:
		case bool:
			ff.BoolValue = v
		case nil:
		default:
			if b, err := json.Marshal(v); err == nil {
				ff.JSONValue = string(b)
			}
		}
		if f.Type == "bard" && ff.JSONValue == "" {
			if s, ok := val.(string); ok && strings.TrimSpace(s) != "" {
				if strings.HasPrefix(strings.TrimSpace(s), "[") {
					ff.JSONValue = s
				} else {
					b, _ := json.Marshal([]map[string]any{
						{"type": "paragraph", "content": []map[string]any{{"type": "text", "text": s}}},
					})
					ff.JSONValue = string(b)
				}
			} else {
				ff.JSONValue = `[]`
			}
		}
		if f.Width < 1 || f.Width > 100 {
			ff.Width = 100
		}
		ff.Required = slices.Contains(f.Validate, "required")
		if ff.JSONValue == "" {
			b, _ := json.Marshal(val)
			ff.JSONValue = string(b)
		}
		switch f.Type {
		case "select", "radio", "button_group", "checkboxes":
			choices := map[string]any{}
			maps.Copy(choices, f.Options)
			if options, ok := f.Raw["options"].([]any); ok {
				for _, option := range options {
					switch v := option.(type) {
					case string:
						choices[v] = v
					case map[string]any:
						if key, ok := v["key"].(string); ok {
							choices[key] = v["value"]
						} else if key, ok := v["value"].(string); ok {
							choices[key] = v["label"]
						}
					}
				}
			}
			ff.Multiple = f.Type == "checkboxes" || f.Raw["multiple"] == true
			b, _ := json.Marshal(choices)
			ff.Choices = string(b)
		case "entries", "terms":
			if err := ff.loadRelated(r, site, val); err != nil {
				return FieldForm{}, err
			}
		case "assets":
			ff.Multiple = f.Raw["max_items"] != float64(1)
			if single, _ := val.(string); single != "" && f.Raw["max_items"] == nil {
				ff.Multiple = false
			}
			ff.Container, _ = f.Raw["container"].(string)
			if n, ok := f.Raw["max_items"].(float64); ok {
				ff.MaxItems = int(n)
			}
		case "list":
			if values, ok := val.([]any); ok {
				var parts []string
				for _, v := range values {
					if str, ok := v.(string); ok {
						parts = append(parts, str)
					}
				}
				ff.TextValue = strings.Join(parts, ", ")
			}
		}
		if len(errs[f.Handle]) > 0 && ff.Choices == "" && ff.Related == "" {
			if raw, ok := val.(string); ok && !json.Valid([]byte(raw)) {
				ff.JSONValue = raw
			}
		}
		if err := ff.chooseControl(types, slices.Contains(errs[f.Handle], invalidJSON)); err != nil {
			return FieldForm{}, err
		}
		if ff.Control == "form" || f.Type == "bard" {
			b, err := json.Marshal(errs.In(f.Handle))
			if err != nil {
				return FieldForm{}, err
			}
			ff.Problems = string(b)
		}
		formFields[f.Handle] = ff
	}
	return FieldForm{
		Site:       site,
		Library:    library,
		FieldTypes: typesJSON,
		Scripts:    types.Scripts(),
		Fields:     formFields,
		Tabs:       schema.Tabs,
		Active:     active,
		Errors:     errs,
	}, nil
}

// Laravel Go normalizes blank form values to null. A nullable map value
// distinguishes an explicitly cleared field from a field absent on this form.
type formValues map[string]*string

func (fields formValues) strings() map[string]string {
	out := make(map[string]string, len(fields))
	for k, v := range fields {
		if v != nil {
			out[k] = *v
		} else {
			out[k] = ""
		}
	}
	return out
}

// FieldInput is what a form with a blueprint's fields sends.
type FieldInput struct {
	FieldValues formValues `json:"field"`
	JSONFields  formValues `json:"json_field"`
	BoolFields  formValues `json:"bool_field"`
	ListFields  formValues `json:"list_field"`
}

// fill puts the submitted values in data, which holds the stored ones.
func (form FieldInput) fill(data map[string]any) blueprint.ValidationErrors {
	errs := blueprint.ValidationErrors{}
	for k, v := range form.FieldValues.strings() {
		// A text input can show a value that isn't text, such as a number. Keep the
		// value itself unless the text was changed.
		if stored, ok := data[k]; ok && inputText(stored) == v {
			continue
		}
		data[k] = v
	}
	for k, rawJSON := range form.JSONFields.strings() {
		rawJSON = strings.TrimSpace(rawJSON)
		if rawJSON == "" {
			data[k] = []any{}
			continue
		}
		var parsed any
		if err := json.Unmarshal([]byte(rawJSON), &parsed); err == nil {
			data[k] = parsed
		} else {
			errs[k] = []string{invalidJSON}
			data[k] = rawJSON
		}
	}
	for k, v := range form.BoolFields.strings() {
		data[k] = v == "true" || v == "1" || v == "on"
	}
	for k, v := range form.ListFields.strings() {
		items := []any{}
		for _, part := range strings.Split(v, ",") {
			if part = strings.TrimSpace(part); part != "" {
				items = append(items, part)
			}
		}
		data[k] = items
	}
	return errs
}

// convert turns submitted text into the type of its field.
func (form FieldInput) convert(schema *blueprint.ResolvedSchema, data map[string]any, errs blueprint.ValidationErrors) {
	for _, f := range schema.Fields {
		if f.Type == "bard" {
			if _, sent := form.JSONFields[f.Handle]; sent {
				switch v := data[f.Handle].(type) {
				case []any:
				case map[string]any:
					if _, ok := v["content"].([]any); !ok || v["type"] != "doc" {
						errs[f.Handle] = []string{"Use a Bard document or array."}
					}
				default:
					errs[f.Handle] = []string{"Use a Bard document or array."}
				}
			}
		}
		v, ok := data[f.Handle].(string)
		if !ok {
			continue
		}
		switch f.Type {
		case "integer", "float", "range":
			if v == "" {
				data[f.Handle] = nil
				continue
			}
			if f.Type == "integer" {
				if n, err := strconv.ParseInt(v, 10, 64); err == nil {
					data[f.Handle] = n
					continue
				}
			} else if n, err := strconv.ParseFloat(v, 64); err == nil && json.Valid([]byte(v)) {
				data[f.Handle] = n
				continue
			}
			errs[f.Handle] = []string{"Enter a valid number."}
		}
	}
}
