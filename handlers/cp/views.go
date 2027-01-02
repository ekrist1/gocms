package cp

import (
	"encoding/json"
	"slices"
	"strings"

	"go.laravel.com/view"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/blueprint"
	"github.com/ekrist1/gocms/handlers/frontend"
	"github.com/ekrist1/gocms/models"
)

// viewPicker is a list of templates or layouts to choose from.
type viewPicker struct {
	Name    string // "template", "layout" or "access"
	Default string // what an empty choice means
	Label   string
	Hint    string
	Current string
	Warning string // about a current value that doesn't work
	Choices []frontend.View
	// Access has the choices of an access picker, where several can be chosen.
	// Inherits is set if an entry can follow its collection.
	Access   []frontend.AccessChoice
	Inherits bool
}

// AccessJSON is for the element that shows the picker.
func (p viewPicker) AccessJSON() (string, error) {
	b, err := json.Marshal(p.Access)
	return string(b), err
}

// allows reports whether name is one of the choices. An empty name is the default.
func (p viewPicker) allows(name string) bool {
	if p.Name == "access" {
		handles := models.ParseAccess(name)
		if len(handles) == 1 && handles[0] == models.Public {
			return p.Inherits
		}
		for _, handle := range handles {
			if !slices.ContainsFunc(p.Access, func(c frontend.AccessChoice) bool { return c.Handle == handle }) {
				return false
			}
		}
		return name == "" || len(handles) > 0 // an empty list mustn't open anything
	}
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
	p := viewPicker{Name: name, Default: "Default", Label: label, Hint: hint, Current: current}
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
	if current != "" && current != frontend.BlueprintTemplate && !view.Exists(r, frontend.ViewName(current)) {
		p.Warning = "The view “" + current + "” doesn’t exist, so the default is used."
	}
	return p
}

// accessPicker lists who can see something. None is needed in an application
// without rules or groups.
func (c *Controller) accessPicker(r *web.Request, hint, current, inherited string, entry bool) ([]viewPicker, error) {
	if !c.Access.Used() && current == "" && inherited == "" {
		return nil, nil
	}
	p := viewPicker{Name: "access", Default: "Everyone", Label: "Who can see it", Hint: hint, Current: current}
	var err error
	if p.Access, err = c.Access.Choices(r, false, current); err != nil {
		return nil, err
	}
	if entry {
		p.Default, p.Inherits = "Everyone", true
		if inherited != "" && inherited != models.Public {
			all, err := c.Access.Choices(r, false, inherited)
			if err != nil {
				return nil, err
			}
			p.Default = strings.Join(frontend.Titles(inherited, all), ", ")
		}
	}
	return []viewPicker{p}, nil
}

func (c *Controller) collectionViews(r *web.Request, col models.Collection) ([]viewPicker, error) {
	templates := append([]frontend.View{{Name: frontend.BlueprintTemplate, Label: "Match the blueprint"}}, c.Templates...)
	hint := "How entries look."
	if len(c.Templates) > 0 {
		hint += " Entries can choose another."
	}
	pickers := []viewPicker{picker(r, "template", "Template", hint, col.Settings.V.Template, templates)}
	if len(c.Layouts) > 0 || col.Settings.V.Layout != "" {
		pickers = append(pickers, picker(r, "layout", "Layout", "The frame around the template, such as the header and footer.", col.Settings.V.Layout, c.Layouts))
	}
	access, err := c.accessPicker(r, "The pages of its entries. Entries can choose something else.", col.Settings.V.Access, "", false)
	return append(pickers, access...), err
}

// entryViews leaves out a choice that has nothing to choose from, or that the
// blueprint has a field of its own for.
func (c *Controller) entryViews(r *web.Request, col models.Collection, entry models.Entry, schema *blueprint.ResolvedSchema) ([]viewPicker, error) {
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
	if entry.OriginID == nil { // translations follow their original
		hint := ""
		if col.Settings.V.Revisions {
			hint = "Applies when you save the entry, not a working copy."
		}
		access, err := c.accessPicker(r, hint, entry.Access, col.Settings.V.Access, true)
		return append(pickers, access...), err
	}
	return pickers, nil
}
