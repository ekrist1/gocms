package gocms_test

import (
	"context"
	"errors"
	"fmt"
	"html"
	"html/template"
	"net/url"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/ekrist1/gocms"
	"github.com/ekrist1/gocms/field"
	"github.com/ekrist1/gocms/models"
)

type fieldTypes []field.Type

func (f fieldTypes) Register(app *laravel.Registrar) error {
	app.Assets("extra", fstest.MapFS{"extra.js": &fstest.MapFile{Data: []byte("export {}")}})
	field.For(app).Add(f...)
	return nil
}

func fieldApp(t *testing.T, view string, types ...field.Type) *laraveltest.Client {
	t.Helper()
	return laraveltest.New(t, laravel.Options{
		Drivers: []db.Driver{sqlite.Driver},
		Views:   fstest.MapFS{"shop/show.html": &fstest.MapFile{Data: []byte(view)}},
		// Before GoCMS, since the order must not matter.
		Packages: []laravel.Package{fieldTypes(types), gocms.New(func(cfg *gocms.Config) { cfg.AssetDisk = "public" })},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:"}), laraveltest.RefreshDatabase, laraveltest.FakeDisk("public"))
}

func blueprintField(handle, kind string, config map[string]any) any {
	c := map[string]any{"type": kind}
	for k, v := range config {
		c[k] = v
	}
	return map[string]any{"handle": handle, "field": c}
}

// submitted reads what a browser would send for the fields of an entry form.
func submitted(body string) url.Values {
	form := url.Values{}
	for _, pattern := range []string{
		`name="((?:json_|list_|bool_)?field\[\w+\])" value="([^"]*)"`,
		`(?s)<textarea[^>]* name="((?:json_)?field\[\w+\])"[^>]*>(.*?)</textarea>`,
	} {
		for _, m := range regexp.MustCompile(pattern).FindAllStringSubmatch(body, -1) {
			form.Set(m[1], html.UnescapeString(m[2]))
		}
	}
	return form
}

func TestUnchangedValuesSurviveSaving(t *testing.T) {
	client := newTestApp(t, nil)
	admin, _ := seedAdminAndToken(t, client)
	values := map[string]any{
		"title": "T", "place": map[string]any{"lat": 1.5}, "note": "kept", "authors": []any{"u1"}, "level": 5.0, "count": 2.0,
		"text": 7.0, "flag": true, "code": map[string]any{"code": "x < 1", "mode": "js"}, "words": []any{"a", "b"},
		"commas": []any{"a, b", "c"}, "rows": []any{map[string]any{"n": 1.0}}, "day": nil,
	}
	kinds := map[string]string{
		"title": "text", "place": "map", "note": "gone", "authors": "users", "level": "range", "count": "integer", "text": "text",
		"flag": "text", "code": "code", "words": "list", "commas": "list", "rows": "grid", "day": "date",
	}
	var fields []any
	for handle, kind := range kinds {
		fields = append(fields, blueprintField(handle, kind, nil))
	}
	create(t, client, models.Collection{Handle: "shop", Title: "Shop"})
	create(t, client, models.Blueprint{Namespace: "collections.shop", Handle: "shop", Data: db.NewJSON(map[string]any{"fields": fields})})
	create(t, client, models.Entry{ID: "e", Site: "default", Collection: "shop", Blueprint: "shop", Slug: "e", Data: db.NewJSON(values)})

	cp, path := client.ActingAs(&admin), "/cp/collections/shop/entries/e"
	body := cp.Get(path).AssertOK().AssertSee("The field type “map” isn’t installed").AssertSee("“gone” isn’t installed").Body
	form := submitted(body)
	form.Set("blueprint", "shop")
	form.Set("slug", "e")
	stored := func() map[string]any {
		e, err := model.Find[models.Entry](client.Context(), "e")
		if err != nil {
			t.Fatal(err)
		}
		return e.Data.V
	}
	cp.WithoutRedirects().Post(path, form).AssertStatus(302)
	for handle, want := range values {
		if got := stored()[handle]; !reflect.DeepEqual(got, want) {
			t.Errorf("%s (%s): stored %#v, want %#v", handle, kinds[handle], got, want)
		}
	}
	form.Set("json_field[authors]", `["u2"`)
	cp.WithoutRedirects().Post(path, form).AssertStatus(422).AssertSee("Invalid JSON").AssertSee(`name="json_field[authors]"`)
	form.Set("field[level]", "2.5")
	form.Set("field[text]", "eight")
	form.Set("field[note]", "changed")
	form.Set("json_field[authors]", `["u2"]`)
	cp.WithoutRedirects().Post(path, form).AssertStatus(302)
	got := stored()
	if got["level"] != 2.5 || got["text"] != "eight" || got["note"] != "changed" || !reflect.DeepEqual(got["authors"], []any{"u2"}) {
		t.Errorf("edits were not stored: %v", got)
	}
}

func TestCustomFieldTypes(t *testing.T) {
	rating := field.Type{
		Handle: "rating", Label: "Star rating", Icon: "Star", Element: "rating-field",
		Script:   field.Asset{Namespace: "extra", File: "extra.js"},
		Settings: []field.Setting{{Handle: "stars", Label: "Number of stars", Type: "integer", Default: 5}},
		Check: func(_ context.Context, f field.Field, v any) (any, error) {
			if v == "broken" {
				return nil, errors.New("the service is down")
			}
			n, ok := v.(float64)
			if !ok || int(n) > f.Int("stars") {
				return nil, field.Invalid(fmt.Sprintf("Choose up to %d for %s.", f.Int("stars"), f.Display))
			}
			return float64(int(n)), nil
		},
		Value: func(_ context.Context, f field.Field, v any) (any, error) {
			return template.HTML(fmt.Sprintf("<b>%v/%d</b>", v.(float64), f.Int("stars"))), nil
		},
	}
	plain := field.Type{Handle: "sku", Check: func(_ context.Context, _ field.Field, v any) (any, error) {
		return strings.ToUpper(v.(string)), nil
	}}
	failing := field.Type{Handle: "failing", Value: func(context.Context, field.Field, any) (any, error) { return nil, errors.New("no") }}
	client := fieldApp(t, `{{.Title}}:{{with .Fields.score}}{{.}}{{else}}none{{end}}:{{.Fields.sku}}:{{.Fields.bad}}:{{range .Fields.rows}}{{.score}}{{end}}:{{.Data.score}}`, rating, plain, failing)
	admin, token := seedAdminAndToken(t, client)
	create(t, client, models.Collection{Handle: "shop", Title: "Shop", Settings: db.NewJSON(models.CollectionSettings{Routes: map[string]string{"default": "/shop/{slug}"}})})
	create(t, client, models.Blueprint{Namespace: "collections.shop", Handle: "shop", Data: db.NewJSON(map[string]any{"fields": []any{
		blueprintField("title", "text", nil), blueprintField("score", "rating", map[string]any{"stars": 3, "display": "Score", "validate": "min:1"}),
		blueprintField("sku", "sku", nil), blueprintField("bad", "failing", nil),
		blueprintField("rows", "grid", map[string]any{"fields": []any{blueprintField("score", "rating", nil)}}),
	}})})

	// The form and the blueprint editor.
	cp := client.ActingAs(&admin)
	body := html.UnescapeString(cp.Get("/cp/collections/shop/create").AssertOK().Body)
	for _, want := range []string{`element="rating-field"`, `"stars":3`, "extra.js", `data-field-types="{"rating":{"config":{"stars":5},"element":"rating-field"}}"`, `name="field[sku]"`} {
		if !strings.Contains(body, want) {
			t.Errorf("the form doesn't have %s", want)
		}
	}
	if body := html.UnescapeString(cp.Get("/cp/blueprints").Body); !strings.Contains(body, `"label":"Star rating"`) || !strings.Contains(body, `"default":5`) || strings.Contains(body, "extra.js") {
		t.Error("the blueprint editor doesn't have the type, or loads its script")
	}

	// Saving in the control panel.
	form := func(score string) url.Values {
		return url.Values{"blueprint": {"shop"}, "slug": {"a"}, "published": {"true"}, "field[title]": {"A"}, "json_field[score]": {score},
			"field[sku]": {"ab-1"}, "field[bad]": {"x"}, "json_field[rows]": {`[{"score":4}]`}}
	}
	entries := "/cp/collections/shop/entries"
	for _, score := range []string{"9", `"many"`} {
		page := html.UnescapeString(cp.WithoutRedirects().Post(entries, form(score)).AssertStatus(422).Body)
		if !strings.Contains(page, "Choose up to 3 for Score.") || !strings.Contains(page, `value="`+score+`"`) {
			t.Errorf("refusing %s lost the message or the value", score)
		}
	}
	cp.WithoutRedirects().Post(entries, form(`"broken"`)).AssertStatus(500)
	if n, _ := model.Query[models.Entry]().Count(client.Context()); n != 0 {
		t.Fatalf("refused entries were stored: %d", n)
	}
	cp.WithoutRedirects().Post(entries, form("2.7")).AssertStatus(302)
	client.Get("/shop/a").AssertOK().AssertSee("A:<b>2/3</b>:AB-1::<b>4/5</b>:2")
	cp.Post("/cp/collections/shop/preview", form("9")).AssertOK().AssertSee("A:none:AB-1")

	// An empty value is allowed, and isn't checked or prepared.
	e, err := model.Query[models.Entry]().First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	cp.WithoutRedirects().Post(entries+"/"+e.ID, form("null")).AssertStatus(302)
	client.Get("/shop/a").AssertSee("A:none:")

	// The API.
	api := client.WithHeader("Authorization", "Bearer "+token)
	path := "/api/cms/collections/shop/entries"
	api.PostJSON(path, map[string]any{"data": map[string]any{"title": "B", "score": 9}}).AssertStatus(422).AssertSee("Choose up to 3")
	api.PostJSON(path, map[string]any{"data": map[string]any{"title": "B", "score": 0.5}}).AssertStatus(422)
	api.PostJSON(path, map[string]any{"data": map[string]any{"title": "B", "score": 2.9}}).AssertStatus(201).AssertSee(`"score":2`).AssertDontSee("2.9")
	api.PatchJSON(path+"/b", map[string]any{"data": map[string]any{"score": 7}}).AssertStatus(422)
}

func TestFieldTypeMistakesAreFoundAtStart(t *testing.T) {
	for name, c := range map[string]struct {
		types []field.Type
		want  string
	}{
		"taken":    {[]field.Type{{Handle: "a"}, {Handle: "a"}}, "already registered at"},
		"core":     {[]field.Type{{Handle: "text"}}, "GoCMS's own"},
		"handle":   {[]field.Type{{Handle: "Star Rating"}}, "needs a handle"},
		"element":  {[]field.Type{{Handle: "a", Element: "rating"}}, "hyphen"},
		"script":   {[]field.Type{{Handle: "a", Script: field.Asset{File: "x.js"}}}, "namespace"},
		"reserved": {[]field.Type{{Handle: "a", Settings: []field.Setting{{Handle: "width", Type: "text"}}}}, "width"},
		"setting":  {[]field.Type{{Handle: "a", Settings: []field.Setting{{Handle: "x", Type: "colour"}}}}, "colour"},
	} {
		func() {
			defer func() {
				if got := fmt.Sprint(recover()); !strings.Contains(got, c.want) || !strings.Contains(got, "fields_test.go") {
					t.Errorf("%s: got %s", name, got)
				}
			}()
			new(field.Types).Add(c.types...)
		}()
	}
}
