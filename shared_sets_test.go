package gocms_test

import (
	"fmt"
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/ekrist1/gocms/blueprint"
	"github.com/ekrist1/gocms/models"
)

func sharedSet(handle string, fields ...any) models.SharedSet {
	return models.SharedSet{Handle: handle, Data: db.NewJSON(map[string]any{"display": "The " + handle, "icon": "Video", "order": 9, "fields": fields})}
}

func use(handles ...string) map[string]any {
	sets := map[string]any{}
	for i, handle := range handles {
		sets[handle] = map[string]any{"shared": true, "order": i + 1}
	}
	return map[string]any{"sets": sets}
}

func TestSharedSets(t *testing.T) {
	client := templateApp(t, map[string]string{
		"sets/video": `<b>{{.Fields.file.URL}}</b>`,
		"shop/show":  `{{.Fields.content}}{{range .Fields.blocks}}[{{.type}} {{.file.URL}}]{{end}}`,
	})
	ctx := client.Context()
	admin, token := seedAdminAndToken(t, client)
	cp := client.ActingAs(&admin).WithoutRedirects()
	f := blueprintField
	create(t, client, models.AssetContainer{Handle: "assets", Title: "Assets", Disk: "public"})
	create(t, client, models.Collection{Handle: "shop", Title: "Shop", Settings: db.NewJSON(models.CollectionSettings{Routes: map[string]string{"default": "/shop/{slug}"}})})
	create(t, client, sharedSet("video", f("file", "assets", map[string]any{"max_items": 1, "container": "assets", "validate": "required"})))
	// One inside a group, one in blocks, and one that doesn't exist.
	create(t, client, simpleBlueprint("collections.shop", "shop",
		f("title", "text", nil),
		f("content", "bard", map[string]any{"sets": map[string]any{"media": use("video"), "gone": map[string]any{"shared": true}}}),
		f("blocks", "replicator", use("video"))))

	schema, err := blueprint.FindAndResolve(ctx, "collections.shop", "shop")
	if err != nil {
		t.Fatal(err)
	}
	video := blueprint.FindSet(schema.Fields[1].Sets, "video")
	if video["display"] != "The video" || video["order"] != float64(1) || video["shared"] != nil || blueprint.FindSet(schema.Fields[1].Sets, "gone") != nil {
		t.Fatalf("resolved to %v", schema.Fields[1].Sets)
	}
	cp.Get("/cp/collections/shop/create").AssertOK().AssertSee("The video")

	// Its rules apply, and its values are prepared, in every field that uses it.
	api := client.WithToken(token)
	entry := func(file string) map[string]any {
		values := func() map[string]any { return map[string]any{"type": "video", "file": file} }
		return map[string]any{"slug": "a", "published": true, "data": map[string]any{"title": "A", "content": []any{setIn("video", values())}, "blocks": []any{values()}}}
	}
	api.PostJSON("/api/cms/collections/shop/entries", entry("")).AssertStatus(422).AssertSee("content.0.attrs.values.file").AssertSee("blocks.0.file")
	api.PostJSON("/api/cms/collections/shop/entries", entry("a.jpg")).AssertStatus(201)
	if body := client.Get("/shop/a").AssertOK().Body; !strings.Contains(body, "a.jpg</b>") || !strings.Contains(body, "a.jpg]") {
		t.Errorf("rendered %s", body)
	}

	// A change applies where it's used, and it can't be deleted until it isn't.
	set, err := model.Query[models.SharedSet]().First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	save := func(id int64, handle, data string) url.Values {
		return url.Values{"kind": {"Set"}, "id": {fmt.Sprint(id)}, "handle": {handle}, "data_json": {data}}
	}
	cp.Post("/cp/blueprints", save(set.ID, "video", `{"display":"Film","fields":[{"handle":"file","field":{"type":"text"}}]}`)).AssertStatus(302)
	cp.Get("/cp/collections/shop/create").AssertOK().AssertSee("Film").AssertDontSee("The video")
	cp.Post("/cp/blueprints/sets/video/delete", nil).AssertStatus(302).AssertHeader("Location", "/cp/blueprints?kind=set")
	cp.Get("/cp/blueprints?kind=set").AssertOK().AssertSee("is used in")
	api.Delete("/api/cms/sets/video").AssertStatus(422)
	if _, err := model.Query[models.Blueprint]().Delete(ctx); err != nil {
		t.Fatal(err)
	}
	cp.Post("/cp/blueprints/sets/video/delete", nil).AssertStatus(302)
	if n, _ := model.Query[models.SharedSet]().Count(ctx); n != 0 {
		t.Error("the unused set is still there")
	}
	cp.Post("/cp/blueprints/sets/video/delete", nil).AssertStatus(404)

	// What can't be stored.
	cp.Post("/cp/blueprints", save(0, "a", `{"fields":[]}`)).AssertStatus(302)
	for _, bad := range []url.Values{save(0, "a", `{"fields":[]}`), save(0, "b/c", `{"fields":[]}`), save(0, "b", `{}`), save(0, "b", `{"fields":[{"handle":"type","field":{"type":"text"}}]}`)} {
		cp.Post("/cp/blueprints", bad).AssertStatus(422)
	}
	viewer := userWith(t, client, "viewer", "access cp")
	client.ActingAs(&viewer).Post("/cp/blueprints/sets/a/delete", nil).AssertStatus(403)

	api.PostJSON("/api/cms/sets", map[string]any{"handle": "a", "data": map[string]any{"fields": []any{}}}).AssertStatus(422).AssertSee("already exists")
	api.PostJSON("/api/cms/sets", map[string]any{"handle": "b", "data": map[string]any{"fields": []any{}}}).AssertStatus(201)
	api.PutJSON("/api/cms/sets/b", map[string]any{"data": map[string]any{"display": "Bee", "fields": []any{}}}).AssertOK().AssertSee("Bee")
	api.PutJSON("/api/cms/sets/b", map[string]any{"data": map[string]any{}}).AssertStatus(422)
	api.Get("/api/cms/sets/b").AssertOK().AssertSee("Bee")
	api.Delete("/api/cms/sets/b").AssertStatus(204)
}

func TestSharedSetsInsideEachOther(t *testing.T) {
	client := newTestApp(t, nil)
	var names []string
	for i := range 12 {
		names = append(names, fmt.Sprint("s", i))
	}
	for _, name := range names {
		create(t, client, sharedSet(name, blueprintField("text", "bard", use(names...))))
	}
	schema, err := blueprint.Resolve(client.Context(), &models.Blueprint{Data: db.NewJSON(map[string]any{"fields": []any{blueprintField("content", "bard", use(names...))}})})
	if err != nil {
		t.Fatal(err)
	}
	// Every set is there, and none holds itself.
	sets, depth := schema.Fields[0].Sets, 0
	for handle := "s0"; len(sets) > 0; depth++ {
		set := blueprint.FindSet(sets, handle)
		sets = blueprint.ResolveFields(client.Context(), set["fields"].([]any))[0].Sets
		if sets[handle] != nil {
			t.Fatal("a set holds itself")
		}
		handle = fmt.Sprint("s", depth+1)
	}
	if depth != 3 {
		t.Errorf("resolved %d levels", depth)
	}
	uses, err := blueprint.SharedSetUses(client.Context(), "s0")
	if err != nil || len(uses) != 11 {
		t.Errorf("used in %v, %v", uses, err)
	}
}
