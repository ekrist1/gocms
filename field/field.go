// Package field lets other packages add field types to GoCMS. A type can have
// its own form control, check what is saved, and prepare values for templates.
//
//	func (Rating) Register(app *laravel.Registrar) error {
//		field.For(app).Add(field.Type{
//			Handle:  "rating",
//			Label:   "Star rating",
//			Element: "rating-field",
//			Script:  field.Asset{Namespace: "rating", File: "rating.js"},
//		})
//		return nil
//	}
//
// Packages can register before or after GoCMS.
package field

import (
	"context"
	"fmt"
	"regexp"
	"runtime"
	"slices"
	"strconv"

	laravel "go.laravel.com"
)

// Core lists the field types that GoCMS has itself.
var Core = []string{
	"text", "textarea", "markdown", "bard", "slug", "toggle",
	"integer", "float", "select", "checkboxes", "radio", "button_group",
	"date", "time", "assets", "entries", "terms", "users", "link",
	"grid", "replicator", "group", "code", "color", "range",
	"hidden", "section", "html", "yaml", "array", "list", "table", "video", "seo",
}

// Type is a field type. Only Handle is required.
type Type struct {
	// Handle names the type in blueprints, such as "rating".
	Handle string
	// Label is shown in the blueprint editor. It defaults to the handle.
	Label string
	// Description says what the type is for, in a few words.
	Description string
	// Icon is one of the names in docs/extending.md.
	Icon string
	// Element is the custom element that edits the value, such as "rating-field".
	// Without one, the field is a text input and its values are text.
	Element string
	// Script defines the element. It is loaded as a module on entry forms.
	Script Asset
	// Settings can be changed for each field in the blueprint editor.
	Settings []Setting
	// Check runs when an entry is saved, in the Control Panel and the API. It
	// returns the value to store, or the error from Invalid to refuse it. It is
	// not called for an empty value, and can be given a value it returned before.
	Check func(ctx context.Context, f Field, value any) (any, error)
	// Value prepares a stored value for .Fields in templates. It is not called
	// for an empty value. If it fails, the error is reported and the field is empty.
	Value func(ctx context.Context, f Field, value any) (any, error)

	// Serialize returns the public representation of an explicitly visible field.
	Serialize func(context.Context, Field, any) (any, error)
	// References lists additional qualified asset references for this field.
	References func(Field, any) []string
	// Index supplies searchable text for this field.
	Index func(Field, any) string
	// Preview supplies a short label for listing columns.
	Preview func(Field, any) string
	// Migrate converts an older stored representation during an explicit migration.
	Migrate func(context.Context, Field, any) (any, error)
	source  string
}

// Asset is a file that a package has registered with app.Assets.
type Asset struct {
	Namespace string
	File      string
}

// Setting is an option of a field, stored in its blueprint.
type Setting struct {
	Handle string `json:"handle"`
	Label  string `json:"label"`
	// Type is "text", "textarea", "integer", "toggle" or "select".
	Type    string   `json:"type"`
	Help    string   `json:"help,omitempty"`
	Options []Option `json:"options,omitempty"`
	// Default is used when the blueprint has no value.
	Default any `json:"default,omitempty"`
}

// Option is a choice in a "select" setting.
type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// Field is one field of a blueprint.
type Field struct {
	Handle  string
	Display string
	// Config holds the field's settings, with defaults filled in.
	Config map[string]any
}

// String returns a setting as text, or "" if it isn't text.
func (f Field) String(setting string) string {
	s, _ := f.Config[setting].(string)
	return s
}

// Int returns a setting as a whole number, or 0 if it isn't a number.
func (f Field) Int(setting string) int {
	switch n := f.Config[setting].(type) {
	case float64:
		return int(n)
	case int:
		return n
	case int64:
		return int(n)
	case string:
		i, _ := strconv.Atoi(n)
		return i
	}
	return 0
}

// Bool reports whether a setting is switched on.
func (f Field) Bool(setting string) bool {
	on, _ := f.Config[setting].(bool)
	return on
}

// InvalidError is a message to the person who entered a value.
type InvalidError string

func (e InvalidError) Error() string { return string(e) }

// Invalid refuses a value in Check. The message is shown at the field, and is
// returned by the API.
func Invalid(message string) error { return InvalidError(message) }

// Types collects field types while the application starts.
type Types struct {
	types []Type
}

// For returns the application's field types. Call it in Register.
func For(app *laravel.Registrar) *Types { return laravel.Builder[Types](app) }

// From returns the field types during a request, command or job.
func From(ctx context.Context) *Types { return laravel.ServicesOf[*Types](ctx) }

var (
	handles      = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	elements     = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)+$`)
	settingTypes = []string{"text", "textarea", "integer", "toggle", "select"}
	// Every field has these, so a type can't use them for something else.
	common = []string{"type", "display", "instructions", "placeholder", "width", "validate", "default"}
)

// Add registers types. It panics when a type is wrong or its handle is taken,
// so that the mistake is found when the application starts.
func (t *Types) Add(types ...Type) *Types {
	_, file, line, _ := runtime.Caller(1)
	source := fmt.Sprintf("%s:%d", file, line)
	for _, add := range types {
		fail := func(format string, args ...any) {
			panic(fmt.Sprintf("field: type %q at %s ", add.Handle, source) + fmt.Sprintf(format, args...))
		}
		if !handles.MatchString(add.Handle) {
			fail("needs a handle of lowercase letters, digits and underscores")
		}
		if slices.Contains(Core, add.Handle) {
			fail("has the same handle as one of GoCMS's own types")
		}
		if other, ok := t.Get(add.Handle); ok {
			fail("is already registered at %s", other.source)
		}
		if add.Element != "" && !elements.MatchString(add.Element) {
			fail("needs an element name with a hyphen, not %q", add.Element)
		}
		if add.Script != (Asset{}) && (add.Script.Namespace == "" || add.Script.File == "") {
			fail("needs both a namespace and a file for its script")
		}
		add.Settings = slices.Clone(add.Settings)
		for i, s := range add.Settings {
			if !handles.MatchString(s.Handle) || slices.Contains(common, s.Handle) {
				fail("can't have a setting called %q", s.Handle)
			}
			if !slices.Contains(settingTypes, s.Type) {
				fail("has the setting %q with the unknown type %q", s.Handle, s.Type)
			}
			if s.Label == "" {
				add.Settings[i].Label = s.Handle
			}
		}
		if add.Label == "" {
			add.Label = add.Handle
		}
		add.source = source
		t.types = append(t.types, add)
	}
	return t
}

// Get returns the type with a handle.
func (t *Types) Get(handle string) (Type, bool) {
	i := slices.IndexFunc(t.types, func(x Type) bool { return x.Handle == handle })
	if i < 0 {
		return Type{}, false
	}
	return t.types[i], true
}

// All returns the registered types, in the order they were added.
func (t *Types) All() []Type { return slices.Clone(t.types) }

// Defaults returns the settings of a type that have a default.
func (t Type) Defaults() map[string]any {
	out := map[string]any{}
	for _, s := range t.Settings {
		if s.Default != nil {
			out[s.Handle] = s.Default
		}
	}
	return out
}

// Field describes a field of this type from its configuration in a blueprint.
func (t Type) Field(handle, display string, config map[string]any) Field {
	merged := t.Defaults()
	for k, v := range config {
		if v != nil {
			merged[k] = v
		}
	}
	return Field{Handle: handle, Display: display, Config: merged}
}

// Prepare calls Value. A panic becomes an error, so that one broken field
// doesn't take down the page.
func (t Type) Prepare(ctx context.Context, f Field, value any) (out any, err error) {
	if t.Value == nil {
		return value, nil
	}
	defer func() {
		if p := recover(); p != nil {
			out, err = nil, fmt.Errorf("field: preparing %q of type %q: %v", f.Handle, t.Handle, p)
		}
	}()
	out, err = t.Value(ctx, f, value)
	if err != nil {
		return nil, fmt.Errorf("field: preparing %q of type %q: %w", f.Handle, t.Handle, err)
	}
	return out, nil
}

// Scripts returns the files that define the types' elements, each once.
func (t *Types) Scripts() []Asset {
	seen := map[Asset]bool{}
	var out []Asset
	for _, x := range t.types {
		if x.Script != (Asset{}) && !seen[x.Script] {
			seen[x.Script] = true
			out = append(out, x.Script)
		}
	}
	return out
}
