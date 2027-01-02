package gocms_test

import (
	"context"
	"net/url"
	"testing"

	"go.laravel.com/model"

	"github.com/ekrist1/gocms"
	"github.com/ekrist1/gocms/commands"
	"github.com/ekrist1/gocms/models"
	"github.com/ekrist1/gocms/seo"
)

func TestSEOFromPanelToPublicPages(t *testing.T) {
	client := newTestApp(t, nil)
	admin, _ := seedAdminAndToken(t, client)
	ctx := client.Context()
	if err := commands.SeedDemoData(ctx, "default", "public"); err != nil {
		t.Fatal(err)
	}
	cp := client.ActingAs(&admin).WithoutRedirects()
	cp.Post("/cp/seo", url.Values{
		"extra[google_verification]": {"google-key"}, "extra[identity_type]": {"Organization"}, "extra[breadcrumbs]": {"true"},
		"extra[humans_txt]": {"Design team"}, "extra[track404]": {"true"}, "extra[auto_redirects]": {"true"},
		"extra[json_ld]": {`{"@type":"WebSite","name":"Example"}`},
	}).AssertStatus(302)
	scope := "/cp/seo?site=default&scope=collections%3A%3Ablog"
	cp.Post(scope, url.Values{
		"extra[og_title]": {"Post for sharing"}, "extra[twitter_title]": {"Title on X"}, "extra[description_field]": {"title"},
		"extra[sitemap_priority]": {"0.8"}, "extra[sitemap_changefreq]": {"daily"},
	}).AssertStatus(302)
	cp.Get(scope).AssertOK().AssertSee("Post for sharing").AssertSee("scope=collections%3A%3Ablog")
	cp.Post("/cp/seo?site=fr", url.Values{"site_name": {"French site"}}).AssertStatus(302)
	cp.Get("/cp/seo?site=fr").AssertOK().AssertSee("French site")
	cp.Get("/cp/seo").AssertOK().AssertDontSee("French site")
	cp.Post(scope, url.Values{"extra[json_ld]": {`{"@type":null}`}}).AssertStatus(422)
	e, err := model.Query[models.Entry]().WhereEq("collection", "blog").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	uri := *e.URI
	client.Get("/api/cms/collections/blog/entries/" + e.ID + "/seo").AssertOK().AssertSee("Post for sharing")
	cp.Get(uri).AssertOK().AssertSee("google-key").AssertSee("Organization").AssertSee("BreadcrumbList").AssertSee("WebSite").AssertSee("Post for sharing").AssertSee("Title on X")
	cp.Get("/humans.txt").AssertOK().AssertSee("Design team")
	cp.Get("/sitemap.xml").AssertOK().AssertSee("0.8").AssertSee("daily")
	cp.Get("/lost?secret=x").AssertStatus(404)
	cp.Get("/lost").AssertStatus(404)
	miss, err := model.Query[seo.Miss]().First(ctx)
	if err != nil || miss.Hits != 2 || miss.Path != "/lost" {
		t.Fatalf("miss %+v %v", miss, err)
	}
	cp.Post("/cp/seo/reports", url.Values{}).AssertStatus(302)
	cp.Get("/cp/seo/reports").AssertOK().AssertSee(uri).AssertSee("/lost").AssertSee("Create redirect")
	cp.Get("/cp/redirects?source=/lost").AssertOK().AssertSee("/lost").AssertSee("data-open")
	path := "/cp/collections/blog/entries/" + e.ID
	form := url.Values{"field[title]": {"New heading"}, "slug": {e.Slug}, "blueprint": {"blog"}, "published": {"true"}, "extension[seo][og_title]": {"Unsaved share"}, "extension[seo][sitemap]": {"false"}}
	cp.Post(path+"/preview?component=seo", form).AssertOK().AssertSee("Unsaved share").AssertSee("New heading")
	cp.Get(uri).AssertDontSee("Unsaved share")
	form.Set("slug", "moved")
	cp.Post(path, form).AssertStatus(302)
	cp.Get(uri).AssertStatus(301).AssertHeader("Location", "/blog/moved")
	cp.Get("/sitemap.xml").AssertDontSee("/blog/moved")
	form.Set("slug", e.Slug)
	cp.Post(path, form).AssertStatus(302)
	cp.Get(uri).AssertOK()
	cp.Get("/blog/moved").AssertStatus(301).AssertHeader("Location", uri)
}

func TestSEOTermAndSitemap(t *testing.T) {
	client := newTestApp(t, func(cfg *gocms.Config) {
		cfg.SitemapHook = func(_ context.Context, site string, urls []seo.SitemapURL) ([]seo.SitemapURL, error) {
			return append(urls, seo.SitemapURL{Loc: "https://example.test/extra"}), nil
		}
	})
	admin, _ := seedAdminAndToken(t, client)
	cp := client.ActingAs(&admin).WithoutRedirects()
	cp.Post("/cp/taxonomies", url.Values{"title": {"Topics"}}).AssertStatus(302)
	cp.Post("/cp/seo", url.Values{"extra[trailing_slash]": {"add"}}).AssertStatus(302)
	cp.Post("/cp/seo?scope=taxonomies::topics", url.Values{"extra[sitemap_enabled]": {"false"}, "extra[og_title]": {"Topic share"}}).AssertStatus(302)
	for _, name := range []string{"one", "two", "three"} {
		form := url.Values{"title": {name}, "seo[title]": {"Topic title"}}
		if name != "three" {
			form.Set("seo[sitemap]", "true")
		}
		if name == "two" {
			form.Set("seo[robots]", "noindex, follow")
		}
		cp.Post("/cp/taxonomies/topics/terms", form).AssertStatus(302)
	}
	cp.Get("/topics/one?x=1").AssertStatus(301).AssertHeader("Location", "/topics/one/?x=1")
	cp.Get("/topics/one/").AssertOK().AssertSee("Topic title").AssertSee("Topic share").AssertSee(`/topics/one/"`)
	cp.Get("/sitemap.xml").AssertOK().AssertSee("/topics/one/").AssertDontSee("/topics/two").AssertDontSee("/topics/three").AssertSee("/extra")
	client.Get("/api/cms/taxonomies/topics/terms/one/seo").AssertOK().AssertSee("Topic title")
	cp.Post("/cp/seo", url.Values{"extra[trailing_slash]": {"remove"}}).AssertStatus(302)
	cp.Get("/topics/one/?q=x").AssertStatus(301).AssertHeader("Location", "/topics/one?q=x")
	cp.Get("/topics/one").AssertOK()
	cp.Post("/cp/seo/reports?queue=1", url.Values{}).AssertStatus(302)
	cp.Get("/cp/seo/reports").AssertOK().AssertSee("Make the title unique").AssertDontSee("/topics/two")
}

func TestSEORedirectCSV(t *testing.T) {
	client := newTestApp(t, nil)
	admin, _ := seedAdminAndToken(t, client)
	cp := client.ActingAs(&admin).WithoutRedirects()
	upload := func(csv string) { cp.Post("/cp/redirects/import", url.Values{"csv": {csv}}).AssertStatus(302) }
	upload("source,destination,response_code,enabled,description\n/was,/now,302,true,\"One, two\"")
	cp.Get("/was").AssertStatus(302).AssertHeader("Location", "/now")
	upload("source,destination\n/was,/better")

	cp.Get("/cp/redirects/export").AssertOK().AssertSee("/was,/better,302,true").AssertSee("One, two")
	upload("source,destination\n/was,/oops\n/self,/self")
	cp.Get("/was").AssertStatus(302).AssertHeader("Location", "/better")
}

func TestSEODefaultsCanonicalChoices(t *testing.T) {
	client := newTestApp(t, nil)
	admin, _ := seedAdminAndToken(t, client)
	cp := client.ActingAs(&admin).WithoutRedirects()
	path := "/cp/seo"
	cp.Get(path).AssertOK().AssertSee(`placeholder="hero_image"`).AssertSee("Use one fixed URL")
	cp.Post(path, url.Values{"canonical_choice": {"custom"}, "extra[canonical_mode]": {"wrong"}}).AssertStatus(422).AssertSee("Enter a complete canonical URL")
	cp.Post(path, url.Values{"canonical_choice": {"custom"}, "extra[canonical_mode]": {"https://example.com/original"}}).AssertStatus(302)
	cp.Get(path).AssertOK().AssertSee(`value="https://example.com/original"`)
	for _, choice := range []string{"current", "inherit"} {
		cp.Post(path, url.Values{"canonical_choice": {choice}, "extra[canonical_mode]": {"https://example.com/stale"}}).AssertStatus(302)
		cp.Get(path).AssertOK().AssertSee(`value="` + choice + `" selected`).AssertDontSee("https://example.com/stale")
	}
}
