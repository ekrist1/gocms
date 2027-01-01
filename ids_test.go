package gocms_test

import (
	"net/url"
	"testing"

	"github.com/ekrist1/gocms/commands"
)

// Databases disagree on comparing an ID with something that can't be one.
func TestUnknownIDsAreNotFound(t *testing.T) {
	client := newTestApp(t, nil)
	admin, token := seedAdminAndToken(t, client)
	if err := commands.SeedDemoData(client.Context(), "default", "public"); err != nil {
		t.Fatal(err)
	}
	cp := client.ActingAs(&admin).WithoutRedirects()
	api := client.WithToken(token)
	for _, id := range []string{"nope", "0", "999999", "6ba3b88c-83c9-4051-baab-7d642c4e4e3f"} {
		for _, path := range []string{
			"/cp/collections/blog/entries/" + id,
			"/cp/taxonomies/tags/terms/" + id,
			"/cp/globals/" + id,
			"/cp/roles/" + id,
			"/cp/navigation/" + id,
		} {
			cp.Get(path).AssertStatus(404)
		}
		for _, path := range []string{
			"/cp/collections/blog/entries/" + id,
			"/cp/collections/blog/entries/" + id + "/delete",
			"/cp/taxonomies/tags/terms/" + id,
			"/cp/taxonomies/tags/terms/" + id + "/delete",
			"/cp/redirects/" + id,
			"/cp/redirects/" + id + "/delete",
			"/cp/users/" + id,
			"/cp/roles/" + id,
		} {
			cp.Post(path, url.Values{"title": {"x"}, "source": {"/x"}, "destination": {"/y"}}).AssertStatus(404)
		}
		for _, path := range []string{
			"/api/cms/collections/blog/entries/" + id,
			"/api/cms/taxonomies/tags/terms/" + id,
			"/api/cms/blueprints/" + id,
			"/api/cms/redirects/" + id,
			"/api/cms/users/" + id,
		} {
			api.Get(path).AssertStatus(404)
		}
		cp.Get("/cp/entry-search?id=" + id).AssertOK()
		cp.Get("/cp/term-search?id=" + id).AssertOK()
	}
}
