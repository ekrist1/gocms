package cp

import (
	"slices"

	"go.laravel.com/view"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/blueprint"
	"github.com/ekrist1/gocms/handlers/frontend"
	"github.com/ekrist1/gocms/models"
)

// viewPicker is a list of templates or layouts to choose from.
type viewPicker struct {
	Name    string // "template" or "layout"
	Label   string
	Hint    string
	Current string
	Missing bool
	Choices []frontend.View
}

// allows reports whether name is one of the choices. An empty name is the default.
func (p viewPicker) allows(name string) bool {
	return name == "" || slices.ContainsFunc(p.Choices, func(v frontend.View) bool { return v.Name == name })
}

func findPicker(pickers []viewPicker, name string) (viewPicker, bool) {
	i := slices.IndexFunc(pickers, func(p viewPicker) bool { return p.Name == name })
	if i < 0 {
		return viewPicker{}, false
	}
	return pickers[i], true
}

// picker lists views. A current value from an import or the API that isn't
// among them is kept as a choice, so that saving the form doesn't lose it.
func picker(r *web.Request, name, label, hint, current string, views []frontend.View) viewPicker {
	p := viewPicker{Name: name, Label: label, Hint: hint, Current: current}
	listed := current == ""
	for _, v := range views {
		if v.Label == "" {
			v.Label = v.Name
		}
		listed = listed || v.Name == current
		p.Choices = append(p.Choices, v)
	}
	if !listed {
		p.Choices = append(p.Choices, frontend.View{Name: current, Label: current})
	}
	p.Missing = current != "" && current != frontend.BlueprintTemplate && !view.Exists(r, frontend.ViewName(current))
	return p
}

func (c *Controller) collectionViews(r *web.Request, col models.Collection) []viewPicker {
	templates := append([]frontend.View{{Name: frontend.BlueprintTemplate, Label: "Match the blueprint"}}, c.Templates...)
	hint := "How entries look."
	if len(c.Templates) > 0 {
		hint += " Entries can choose another."
	}
	pickers := []viewPicker{picker(r, "template", "Template", hint, col.Settings.V.Template, templates)}
	if len(c.Layouts) > 0 || col.Settings.V.Layout != "" {
		pickers = append(pickers, picker(r, "layout", "Layout", "The frame around the template, such as the header and footer.", col.Settings.V.Layout, c.Layouts))
	}
	return pickers
}

// entryViews leaves out a choice that has nothing to choose from, or that the
// blueprint has a field of its own for.
func (c *Controller) entryViews(r *web.Request, entry models.Entry, schema *blueprint.ResolvedSchema) []viewPicker {
	var pickers []viewPicker
	add := func(name, label string, views []frontend.View) {
		current := entry.StringField(name)
		own := slices.ContainsFunc(schema.Fields, func(f blueprint.ResolvedField) bool { return f.Handle == name })
		if !own && (len(views) > 0 || current != "") {
			pickers = append(pickers, picker(r, name, label, "", current, views))
		}
	}
	add("template", "Template", c.Templates)
	add("layout", "Layout", c.Layouts)
	return pickers
}
