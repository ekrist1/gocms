package gocms_test

import (
	"encoding/json"
	"html"
	"html/template"
	"strings"
	"testing"

	"go.laravel.com/db"

	"github.com/ekrist1/gocms/models"
)

// As the blueprint editor suggests it for this set.
const productTemplate = `<section class="product">
  {{with .Fields.title}}
    <p>{{.}}</p>
  {{end}}
  {{with .Fields.photo}}
    <img src="{{.URL}}" alt="{{.Alt}}">
  {{end}}
  {{range .Fields.gallery}}
    <img src="{{.URL}}" alt="{{.Alt}}">
  {{end}}
  {{with (index .Fields "my-text")}}
    <p>{{.}}</p>
  {{end}}
  {{if .Fields.wide}}
    <!-- wide is on -->
  {{end}}
  {{.Fields.about}}
  {{with .Fields.day}}
    <time>{{date "2 January 2006" .}}</time>
  {{end}}
  {{with .Fields.related}}
    <a href="{{.URI}}">{{.Title}}</a>
  {{end}}
  {{range .Fields.rows}}
    {{with .name}}
      <p>{{.}}</p>
    {{end}}
  {{end}}
  {{with .Fields.box}}
    {{with (index . "in-side")}}
      <p>{{.}}</p>
    {{end}}
  {{end}}
  {{range .Fields.kinds}}
    <span>{{.}}</span>
  {{end}}
</section>`

func setIn(kind string, values map[string]any) any {
	values["type"] = kind
	return map[string]any{"type": "set", "attrs": map[string]any{"id": "1", "enabled": true, "values": values}}
}

func TestSetsUseTemplates(t *testing.T) {
	client := templateApp(t, map[string]string{
		"sets/product": productTemplate,
		"sets/image":   `<b>{{.Fields.image.URL}}|{{.Values.image}}|{{.Type}}</b>`,
		"sets/broken":  `{{.Nothing}}`,
		"shop/show":    `{{.ContentHTML}}#{{.Fields.content}}#{{cmsBard .Data.content}}`,
		"secret":       `SECRET`,
	})
	f := blueprintField
	product := map[string]any{"display": "Product", "fields": []any{
		f("title", "text", nil), f("photo", "assets", map[string]any{"max_items": 1, "container": "assets"}), f("gallery", "assets", nil),
		f("my-text", "textarea", nil), f("wide", "toggle", nil), f("about", "bard", nil), f("day", "date", nil),
		f("related", "entries", map[string]any{"max_items": 1}), f("rows", "grid", map[string]any{"fields": []any{f("name", "text", nil)}}),
		f("box", "group", map[string]any{"fields": []any{f("in-side", "text", nil)}}), f("kinds", "checkboxes", nil),
	}}
	create(t, client, models.AssetContainer{Handle: "assets", Title: "Assets", Disk: "public"})
	create(t, client, models.AssetMeta{Container: "assets", Path: "a.jpg", Basename: "a.jpg", Data: db.NewJSON(map[string]any{"alt": "An A"})})
	create(t, client, models.Collection{Handle: "shop", Title: "Shop", Settings: db.NewJSON(models.CollectionSettings{Routes: map[string]string{"default": "/shop/{slug}"}})})
	create(t, client, simpleBlueprint("collections.shop", "shop", f("content", "bard", map[string]any{"sets": map[string]any{
		// Statamic may put sets in groups.
		"main": map[string]any{"sets": map[string]any{"product": product, "broken": map[string]any{"fields": []any{}}}},
	}})))
	show := func(id string, sets ...any) []string {
		t.Helper()
		uri := "/shop/" + id
		create(t, client, models.Entry{ID: id, Site: "default", Slug: id, URI: &uri, Collection: "shop", Blueprint: "shop", Published: true, Status: "published",
			Data: db.NewJSON(map[string]any{"title": id, "content": sets})})
		return strings.Split(text(client.Get(uri).AssertOK().Body), "#")
	}
	full := show("full", setIn("product", map[string]any{
		"title": "<i>Mug</i>", "photo": "a.jpg", "gallery": []any{"assets::a.jpg"}, "my-text": "Hyphen", "wide": true, "day": "2026-02-03",
		"about":   []any{map[string]any{"type": "paragraph", "content": []any{map[string]any{"type": "text", "text": "Inner"}}}},
		"related": []any{"full"}, "rows": []any{map[string]any{"name": "Row"}}, "box": map[string]any{"in-side": "Boxed"}, "kinds": []any{"k1"},
	}))
	for _, page := range full[:2] {
		for _, want := range []string{"&lt;i&gt;Mug&lt;/i&gt;", `a.jpg" alt="An A"`, "Hyphen", "<p>Inner</p>", "3 February 2026", `href="/shop/full"`, "Row", "Boxed", "<span>k1</span>"} {
			if !strings.Contains(page, want) {
				t.Errorf("missing %q in %s", want, page)
			}
		}
	}
	// An empty one shows nothing odd.
	if page := show("empty", setIn("product", map[string]any{}))[0]; strings.Contains(page, "no value") || strings.Contains(page, "<p>") {
		t.Errorf("an empty set gave %s", page)
	}
	// The bundled figure gets its file, also where the field isn't known.
	for _, page := range show("figure", setIn("image", map[string]any{"image": []any{"assets::a.jpg"}})) {
		if !strings.Contains(page, "a.jpg|[assets::a.jpg]|image</b>") {
			t.Errorf("figure gave %s", page)
		}
	}
	// A broken template is left out, and a set's name can't reach other views.
	page := show("odd", setIn("broken", map[string]any{}), setIn("../secret", map[string]any{"b": "2", "a": "1"}), setIn("quote", map[string]any{"quote": "Still here"}))[0]
	if strings.Contains(page, "SECRET") || !strings.Contains(page, "Still here") || strings.Index(page, "a:") > strings.Index(page, "b:") {
		t.Errorf("odd sets gave %s", page)
	}

	// The blueprint editor knows which sets have a template, and the entry form which are offered.
	admin, _ := seedAdminAndToken(t, client)
	cp := client.ActingAs(&admin)
	body := html.UnescapeString(cp.Get("/cp/blueprints").AssertOK().Body)
	if _, after, _ := strings.Cut(body, `shown-sets="`); !strings.HasPrefix(after, `["broken","product"]`) {
		t.Errorf("shown sets: %.80s", after)
	}
	create(t, client, models.Collection{Handle: "plain", Title: "Plain", Settings: db.NewJSON(models.CollectionSettings{})})
	create(t, client, simpleBlueprint("collections.plain", "plain", f("content", "bard", map[string]any{"builtin_sets": []any{"cta"}})))
	cp.Get("/cp/collections/plain/create").AssertOK().AssertSee(template.HTMLEscapeString(mustJSON(t, map[string]any{"builtin_sets": []string{"cta"}})))
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
