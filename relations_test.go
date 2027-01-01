package gocms_test

import (
	"encoding/json"
	"fmt"
	"html"
	"net/url"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/ekrist1/gocms/models"
)

// A form only holds the chosen items. The others are searched for.
func TestRelationFieldsSearchInsteadOfListing(t *testing.T) {
	client := fieldApp(t, `{{.Entry.Title}}`)
	admin, _ := seedAdminAndToken(t, client)
	for i := range 40 {
		data := map[string]any{"title": fmt.Sprintf("Topic %02d", i)}
		create(t, client, models.Term{ID: fmt.Sprint("t", i), Site: "default", Taxonomy: "topics", Slug: fmt.Sprintf("topic-%02d", i), Data: db.NewJSON(data)})
	}
	create(t, client, models.Term{ID: "calm", Site: "default", Taxonomy: "moods", Slug: "calm", Data: db.NewJSON(map[string]any{"title": "Calm"})})
	cp := client.ActingAs(&admin)

	type item struct{ ID, Title, Collection string }
	search := func(query string) (found []item) {
		t.Helper()
		if err := json.Unmarshal([]byte(cp.Get("/cp/term-search?"+query).AssertOK().Body), &found); err != nil {
			t.Fatal(err)
		}
		return found
	}
	for query, want := range map[string]int{"": 30, "q=TOPIC+3": 10, "q=topic-07": 1, "in=moods": 1, "in=moods&q=topic": 0, "site=other": 0, "q=%25": 0} {
		if got := len(search(query)); got != want {
			t.Errorf("%q found %d terms, want %d", query, got, want)
		}
	}
	if got := search("q=calm"); len(got) != 1 || got[0] != (item{"calm", "Calm", "moods"}) {
		t.Errorf("found %v", got)
	}
	client.WithoutRedirects().Get("/cp/term-search").AssertStatus(302)

	values := map[string]any{
		"title": "Mine", "topics": []any{"topic-31", "gone", "topics::topic-02"}, "mood": "calm", "related": []any{"b", "a"}, "one": "a",
	}
	create(t, client, models.Collection{Handle: "shop", Title: "Shop"})
	create(t, client, models.Blueprint{Namespace: "collections.shop", Handle: "shop", Data: db.NewJSON(map[string]any{"fields": []any{
		blueprintField("title", "text", nil),
		blueprintField("topics", "terms", map[string]any{"taxonomies": []any{"topics"}, "max_items": 3}),
		blueprintField("mood", "terms", nil),
		blueprintField("related", "entries", map[string]any{"collections": []any{"shop", "blog"}}),
		blueprintField("one", "entries", map[string]any{"max_items": 1}),
	}})})
	for _, id := range []string{"a", "b", "unrelated"} {
		create(t, client, models.Entry{ID: id, Site: "default", Collection: "shop", Blueprint: "shop", Slug: id, Data: db.NewJSON(map[string]any{"title": "Entry " + id})})
	}
	create(t, client, models.Entry{ID: "e", Site: "default", Collection: "shop", Blueprint: "shop", Slug: "e", Data: db.NewJSON(values)})

	path := "/cp/collections/shop/entries/e"
	body := html.UnescapeString(cp.Get(path).AssertOK().Body)
	for _, want := range []string{
		`from="topics"`, `max="3" multiple`, `from="shop,blog"`, `"id":"topic-31","title":"Topic 31"`,
		`"id":"topics::topic-02","title":"Topic 02"`, `"id":"calm"`, `"title":"Entry a"`, `"title":"Entry b"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("the form lacks %s", want)
		}
	}
	for _, not := range []string{"Topic 05", "Entry unrelated"} {
		if strings.Contains(body, not) {
			t.Errorf("the form holds %q, which isn't chosen", not)
		}
	}
	form := url.Values{"blueprint": {"shop"}, "slug": {"e"}, "field[title]": {"Mine"}}
	for _, m := range regexp.MustCompile(`<cms-relation-field name="([^"]+)" value="([^"]*)"`).FindAllStringSubmatch(cp.Get(path).Body, -1) {
		form.Set(m[1], html.UnescapeString(m[2]))
	}
	cp.WithoutRedirects().Post(path, form).AssertStatus(302)
	e, err := model.Find[models.Entry](client.Context(), "e")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(e.Data.V, values) {
		t.Errorf("stored %v, want %v", e.Data.V, values)
	}
}
