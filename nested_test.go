package gocms_test

import (
	"context"
	"encoding/json"
	"html"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/ekrist1/gocms/field"
	"github.com/ekrist1/gocms/models"
)

func decode(t *testing.T, text string) any {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(text), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestNestedFieldsAreCheckedAndPrepared(t *testing.T) {
	sku := field.Type{
		Handle: "sku", Element: "sku-field", Script: field.Asset{Namespace: "extra", File: "extra.js"},
		Check: func(_ context.Context, _ field.Field, v any) (any, error) {
			if v == "bad" {
				return nil, field.Invalid("That is not a SKU.")
			}
			return strings.ToUpper(v.(string)), nil
		},
	}
	client := fieldApp(t, `{{range .Fields.blocks}}[{{.type}}:{{.sku}}]{{end}}`, sku)
	admin, token := seedAdminAndToken(t, client)
	create(t, client, models.Fieldset{Handle: "product", Data: db.NewJSON(map[string]any{"fields": []any{
		blueprintField("sku", "sku", map[string]any{"display": "Code"}),
		blueprintField("label", "text", map[string]any{"display": "Label", "validate": []any{"required"}}),
		blueprintField("parts", "grid", map[string]any{"fields": []any{blueprintField("part", "sku", nil)}}),
		// It contains itself, which must not hang.
		blueprintField("more", "grid", map[string]any{"fields": []any{map[string]any{"import": "product"}}}),
	}})})
	create(t, client, models.Collection{Handle: "shop", Title: "Shop", Settings: db.NewJSON(models.CollectionSettings{Template: "shop/show"})})
	create(t, client, models.Blueprint{Namespace: "collections.shop", Handle: "shop", Data: db.NewJSON(map[string]any{"fields": []any{
		blueprintField("title", "text", nil),
		blueprintField("blocks", "replicator", map[string]any{"sets": map[string]any{"main": map[string]any{"sets": map[string]any{
			"product": map[string]any{"fields": []any{map[string]any{"import": "product"}}},
		}}}}),
		blueprintField("seller", "group", map[string]any{"fields": []any{blueprintField("mail", "text", map[string]any{"display": "Mail", "validate": "email"})}}),
	}})})
	create(t, client, models.Entry{ID: "e", Site: "default", Collection: "shop", Blueprint: "shop", Slug: "e", Data: db.NewJSON(map[string]any{"title": "T"})})

	cp, path := client.ActingAs(&admin).WithoutRedirects(), "/cp/collections/shop/entries/e"
	page := html.UnescapeString(cp.Get(path).AssertOK().Body)
	if !strings.Contains(page, `<cms-form-control handle="blocks"`) || strings.Contains(page, `"import"`) || strings.Count(page, `"handle":"sku"`) != 1 {
		t.Error("the form should get the fields of the fieldset in place of the import, once")
	}
	save := func(blocks, seller string) url.Values {
		return url.Values{"blueprint": {"shop"}, "slug": {"e"}, "field[title]": {"T"}, "json_field[blocks]": {blocks}, "json_field[seller]": {seller}}
	}
	stored := func() map[string]any {
		e, err := model.Find[models.Entry](client.Context(), "e")
		if err != nil {
			t.Fatal(err)
		}
		return e.Data.V
	}
	refused := html.UnescapeString(cp.Post(path, save(`[{"type":"product","sku":"ok","label":"x"},{"type":"product","sku":"bad"}]`, `{"mail":"nobody"}`)).AssertStatus(422).Body)
	for _, want := range []string{`"blocks.1.sku":["That is not a SKU."]`, `"blocks.1.label":["The Label field is required."]`, `"seller.mail":[`, `"sku":"bad"`} {
		if !strings.Contains(refused, want) {
			t.Errorf("the form should show %s", want)
		}
	}
	if stored()["blocks"] != nil {
		t.Error("a refused entry was stored")
	}

	blocks := `[{"id":"1","type":"product","enabled":true,"sku":"ab","label":"x","extra":{"kept":1},"parts":[{"part":"cd"}],"more":[{"sku":"left"}]},{"type":"gone","sku":"ef"}]`
	cp.Post(path, save(blocks, "null")).AssertStatus(302)
	want := decode(t, strings.NewReplacer(`"ab"`, `"AB"`, `"cd"`, `"CD"`).Replace(blocks))
	if got := stored()["blocks"]; !reflect.DeepEqual(got, want) {
		t.Errorf("stored %v, want %v", got, want)
	}

	api := client.WithToken(token)
	api.PatchJSON("/api/cms/collections/shop/entries/e", map[string]any{"data": map[string]any{"blocks": decode(t, `[{"type":"product","sku":"bad","label":"x"}]`)}}).
		AssertStatus(422).AssertSee("blocks.0.sku")
}

func TestSearchesDescribeChosenItems(t *testing.T) {
	client := newTestApp(t, nil)
	admin, _ := seedAdminAndToken(t, client)
	for _, taxonomy := range []string{"tags", "moods"} {
		create(t, client, models.Term{Taxonomy: taxonomy, Slug: "calm", Site: "default", Data: db.NewJSON(map[string]any{"title": "Calm " + taxonomy})})
	}
	create(t, client, models.Entry{ID: "far", Site: "other", Collection: "blog", Slug: "far", Data: db.NewJSON(map[string]any{"title": "Far away"})})
	cp := client.ActingAs(&admin)
	cp.Get("/cp/term-search?id=moods::calm&id=lost").AssertOK().AssertSee(`"id":"moods::calm"`).AssertSee("Calm moods").AssertDontSee("Calm tags")
	cp.Get("/cp/entry-search?id=far").AssertOK().AssertSee("Far away")
	cp.Get("/cp/entry-search?id=lost").AssertOK().AssertSee("[]")
}

func TestSetsInRichTextAreChecked(t *testing.T) {
	sku := field.Type{Handle: "sku", Check: func(_ context.Context, _ field.Field, v any) (any, error) {
		if v == "bad" {
			return nil, field.Invalid("That is not a SKU.")
		}
		return strings.ToUpper(v.(string)), nil
	}}
	client := fieldApp(t, `{{.Entry.Slug}}`, sku)
	admin, token := seedAdminAndToken(t, client)
	create(t, client, models.Collection{Handle: "shop", Title: "Shop"})
	create(t, client, models.Blueprint{Namespace: "collections.shop", Handle: "shop", Data: db.NewJSON(map[string]any{"fields": []any{
		blueprintField("title", "text", nil),
		blueprintField("content", "bard", map[string]any{"sets": map[string]any{"main": map[string]any{"sets": map[string]any{
			"product": map[string]any{"fields": []any{
				blueprintField("sku", "sku", nil),
				blueprintField("label", "text", map[string]any{"display": "Label", "validate": "required"}),
				blueprintField("lines", "grid", map[string]any{"fields": []any{blueprintField("mail", "text", map[string]any{"display": "Mail", "validate": "email"})}}),
			}},
		}}}}),
	}})})
	create(t, client, models.Entry{ID: "e", Site: "default", Collection: "shop", Blueprint: "shop", Slug: "e", Data: db.NewJSON(map[string]any{"title": "T"})})
	set := func(values string) string {
		return `{"type":"set","attrs":{"id":"x","values":` + values + `}}`
	}
	cp, path := client.ActingAs(&admin).WithoutRedirects(), "/cp/collections/shop/entries/e"
	save := func(content string) url.Values {
		return url.Values{"blueprint": {"shop"}, "slug": {"e"}, "field[title]": {"T"}, "json_field[content]": {content}}
	}
	// Two sets have the same ID, and one is inside a quote.
	refused := html.UnescapeString(cp.Post(path, save(`[{"type":"paragraph"},`+set(`{"type":"product","sku":"bad","label":"x","lines":[{"mail":"no"}]}`)+
		`,{"type":"blockquote","content":[`+set(`{"type":"product","sku":"ok"}`)+`]}]`)).AssertStatus(422).Body)
	for _, want := range []string{
		`"content.1.attrs.values.sku":["That is not a SKU."]`, `"content.1.attrs.values.lines.0.mail":[`,
		`"content.2.content.0.attrs.values.label":["The Label field is required."]`,
	} {
		if !strings.Contains(refused, want) {
			t.Errorf("the form should show %s", want)
		}
	}

	// A document, a set the blueprint doesn't have and one of the bundled sets.
	content := `{"type":"doc","content":[` + set(`{"type":"product","sku":"ab","label":"x","extra":1}`) + `,` + set(`{"type":"gone","sku":"ab"}`) + `,` + set(`{"type":"quote"}`) + `]}`
	cp.Post(path, save(content)).AssertStatus(302)
	e, err := model.Find[models.Entry](client.Context(), "e")
	if err != nil {
		t.Fatal(err)
	}
	if want := decode(t, strings.Replace(content, `"ab"`, `"AB"`, 1)); !reflect.DeepEqual(e.Data.V["content"], want) {
		t.Errorf("stored %v, want %v", e.Data.V["content"], want)
	}
	client.WithToken(token).PatchJSON("/api/cms/collections/shop/entries/e", map[string]any{"data": map[string]any{
		"content": decode(t, `{"type":"doc","content":[`+set(`{"type":"product","sku":"bad","label":"x"}`)+`]}`),
	}}).AssertStatus(422).AssertSee("content.content.0.attrs.values.sku")
	// A preview leaves the refused value out instead of failing.
	form := save(`[` + set(`{"type":"product","sku":"bad","label":"x"}`) + `]`)
	cp.Post(path+"/preview", form).AssertOK()
}
