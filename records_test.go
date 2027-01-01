package gocms_test

import (
	"html"
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/ekrist1/gocms/blueprint"
	"github.com/ekrist1/gocms/models"
)

func simpleBlueprint(namespace, handle string, fields ...any) models.Blueprint {
	return models.Blueprint{Namespace: namespace, Handle: handle, Data: db.NewJSON(map[string]any{"fields": fields})}
}

func TestTermForm(t *testing.T) {
	client := newTestApp(t, nil)
	admin, token := seedAdminAndToken(t, client)
	ctx := client.Context()
	cp := client.ActingAs(&admin).WithoutRedirects()
	create(t, client, models.Taxonomy{Handle: "topics", Title: "Topics", Settings: db.NewJSON(models.TaxonomySettings{})})
	// Without a blueprint, terms are edited in a dialog.
	cp.Get("/cp/taxonomies/topics").AssertOK().AssertSee(`x-ref="dialog"`)
	cp.Get("/cp/taxonomies/topics/create").AssertStatus(302)
	// It has no title field, which every term needs.
	create(t, client, simpleBlueprint("taxonomies.topics", "topic",
		blueprintField("rank", "integer", map[string]any{"validate": "required|max:10"}),
		blueprintField("color", "text", nil)))

	cp.Get("/cp/taxonomies/topics").AssertOK().AssertSee("/cp/taxonomies/topics/create").AssertDontSee(`x-ref="dialog"`)
	cp.Get("/cp/taxonomies/topics/create").AssertOK().AssertSee("field[title]").AssertSee("field[rank]")
	cp.Post("/cp/taxonomies/topics/terms", url.Values{"field[title]": {"Ærlig øl"}, "field[rank]": {"11"}}).
		AssertStatus(422).AssertSee("Ærlig øl")
	cp.Post("/cp/taxonomies/topics/terms", url.Values{"field[title]": {"Ærlig øl"}, "field[rank]": {"3"}}).AssertStatus(302)
	term, err := model.Query[models.Term]().First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if term.Slug != "aerlig-ol" || term.Blueprint != "topic" || term.Data.V["rank"] != float64(3) || term.URI == nil || *term.URI != "/topics/aerlig-ol" {
		t.Fatalf("stored %+v %v", term, term.Data.V)
	}

	// Values that aren't on the form are kept and listed.
	if err := model.Update(ctx, &term, db.Values{"data": db.NewJSON(map[string]any{"title": "Øl", "rank": 3, "old_value": "x"})}); err != nil {
		t.Fatal(err)
	}
	page := "/cp/taxonomies/topics/terms/" + term.ID
	cp.Get(page).AssertOK().AssertSee("old_value")
	cp.Post(page, url.Values{"field[title]": {"Beer"}, "field[rank]": {"4"}, "slug": {"beer"}}).AssertStatus(302)
	term, _ = model.Find[models.Term](ctx, term.ID)
	if term.Slug != "beer" || *term.URI != "/topics/beer" || term.Data.V["old_value"] != "x" || term.Data.V["rank"] != float64(4) {
		t.Fatalf("updated to %+v %v", term, term.Data.V)
	}
	cp.Post("/cp/taxonomies/topics/terms", url.Values{"field[title]": {"Again"}, "field[rank]": {"1"}, "slug": {"beer"}}).
		AssertStatus(422).AssertSee("already exists").AssertSee("Again")

	api := client.WithToken(token)
	api.PostJSON("/api/cms/taxonomies/topics/terms", map[string]any{"slug": "x", "data": map[string]any{"title": "X", "rank": 99}}).AssertStatus(422).AssertSee("rank")
	api.PostJSON("/api/cms/taxonomies/topics/terms", map[string]any{"slug": "x", "data": map[string]any{"title": "X", "rank": 9}}).AssertStatus(201)

	viewer := userWith(t, client, "viewer", "access cp")
	client.ActingAs(&viewer).Get(page).AssertStatus(403)
}

func TestGlobalForm(t *testing.T) {
	client := templateApp(t, map[string]string{"shop/show": `[{{(cmsGlobalFields "site").intro}}|{{(cmsGlobal "site").intro}}|{{(cmsGlobalFields "none").intro}}]`})
	admin, token := seedAdminAndToken(t, client)
	ctx := client.Context()
	cp := client.ActingAs(&admin).WithoutRedirects()
	create(t, client, models.GlobalSet{Handle: "site", Title: "Site", Settings: db.NewJSON(map[string]any{})})
	create(t, client, models.GlobalVariables{Handle: "site", Site: "default", Data: db.NewJSON(map[string]any{"intro": "**Hi**", "limit": 5, "open": true, "links": []any{"a"}})})
	// The blueprint of another set isn't used.
	create(t, client, simpleBlueprint("globals", "other", blueprintField("wrong", "text", nil)))
	cp.Get("/cp/globals/site").AssertOK().AssertSee("data_json").AssertSee("/cp/blueprints?edit=globals/site")
	catalog := html.UnescapeString(cp.Get("/cp/blueprints?edit=globals/site").AssertOK().Body)
	for _, want := range []string{`"Namespace":"globals","Handle":"site"`, `"type":"toggle"`, `"type":"float"`, `"type":"list"`} {
		if !strings.Contains(catalog, want) {
			t.Errorf("the suggested form lacks %s", want)
		}
	}

	create(t, client, simpleBlueprint("globals", "site",
		blueprintField("intro", "markdown", map[string]any{"validate": "required"}), blueprintField("limit", "integer", nil)))
	page := cp.Get("/cp/globals/site").AssertOK().AssertSee("field[intro]").AssertDontSee("data_json").Body
	// Saving the form as it is changes nothing.
	cp.Post("/cp/globals/site", submitted(page)).AssertStatus(302)
	row, err := model.Query[models.GlobalVariables]().First(ctx)
	if err != nil || row.Data.V["intro"] != "**Hi**" || row.Data.V["limit"] != float64(5) || row.Data.V["open"] != true {
		t.Fatalf("stored %v, %v", row.Data.V, err)
	}
	cp.Post("/cp/globals/site", url.Values{"field[intro]": {""}, "field[limit]": {"many"}}).AssertStatus(422).AssertSee("valid number")

	api := client.WithToken(token)
	api.PatchJSON("/api/cms/globals/site", map[string]any{"title": "Changed", "data": map[string]any{"intro": ""}}).AssertStatus(422)
	set, _ := model.Query[models.GlobalSet]().WhereEq("handle", "site").First(ctx)
	if set.Title != "Site" {
		t.Error("a refused update changed the title")
	}
	api.PatchJSON("/api/cms/globals/site", map[string]any{"data": map[string]any{"limit": 6}}).AssertOK()

	create(t, client, models.Collection{Handle: "shop", Title: "Shop", Settings: db.NewJSON(models.CollectionSettings{Routes: map[string]string{"default": "/shop/{slug}"}})})
	uri := "/shop/a"
	create(t, client, models.Entry{ID: "a", Site: "default", Slug: "a", URI: &uri, Collection: "shop", Blueprint: "shop", Published: true, Status: "published", Data: db.NewJSON(map[string]any{"title": "A"})})
	if body := client.Get("/shop/a").AssertOK().Body; !strings.Contains(body, "<strong>Hi</strong>") || !strings.Contains(body, "|**Hi**|]") {
		t.Errorf("rendered %s", body)
	}

	viewer := userWith(t, client, "viewer", "access cp")
	client.ActingAs(&viewer).Get("/cp/globals/site").AssertOK().AssertDontSee("Save changes").AssertDontSee("Edit fields")
	client.ActingAs(&viewer).Post("/cp/globals/site", url.Values{"field[intro]": {"x"}}).AssertStatus(403)
}

func TestSuggestedFormsCanBeSaved(t *testing.T) {
	client := newTestApp(t, nil)
	for _, data := range []map[string]any{blueprint.DefaultTermData("Tags"), blueprint.DefaultGlobalData("Site", nil), blueprint.DefaultGlobalData("Site", map[string]any{"a": nil, "not a handle": "x"})} {
		schema, err := blueprint.Resolve(client.Context(), &models.Blueprint{Data: db.NewJSON(data)})
		if err != nil || len(schema.Tabs) != 1 {
			t.Fatalf("%v gives %+v, %v", data, schema, err)
		}
		for _, f := range schema.Fields {
			if f.Handle == "not a handle" {
				t.Error("suggested a field that can't be saved")
			}
		}
	}
}

func TestRolePage(t *testing.T) {
	client := newTestApp(t, nil)
	admin, _ := seedAdminAndToken(t, client)
	ctx := client.Context()
	cp := client.ActingAs(&admin).WithoutRedirects()
	cp.Post("/cp/roles", url.Values{"title": {"Writer"}}).AssertStatus(302).AssertHeader("Location", "/cp/roles/writer")
	cp.Post("/cp/roles", url.Values{"title": {"Writer"}}).AssertStatus(422).AssertSee("already exists")
	cp.Post("/cp/roles/writer", url.Values{"title": {"Writers"}, "permissions[]": {"edit entries", "access cp"}}).AssertStatus(302)
	cp.Post("/cp/roles/writer", url.Values{"title": {""}}).AssertStatus(422).AssertSee("Enter a title")
	role, err := model.Query[models.Role]().WhereEq("handle", "writer").First(ctx)
	if err != nil || role.Title != "Writers" || strings.Join(role.Permissions.V, ",") != "access cp,edit entries" {
		t.Fatalf("stored %+v, %v", role, err)
	}
	// Someone with less access can look, but not change or delete it.
	limited := userWith(t, client, "limited", "access cp", "edit roles")
	as := client.ActingAs(&limited).WithoutRedirects()
	as.Get("/cp/roles/writer").AssertOK().AssertSee("not change it").AssertDontSee("Save changes").AssertDontSee("Delete role")
	as.Post("/cp/roles/writer", url.Values{"title": {"Mine"}}).AssertStatus(422)
	cp.Get("/cp/roles/missing").AssertStatus(404)
}
