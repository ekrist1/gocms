package gocms_test

import (
	"fmt"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms"
	"github.com/ekrist1/gocms/models"
)

// templateApp serves each template in pages at /t/<name>.
func templateApp(t *testing.T, pages map[string]string) *laraveltest.Client {
	t.Helper()
	views := fstest.MapFS{}
	for name, body := range pages {
		views[name+".html"] = &fstest.MapFile{Data: []byte(body)}
	}
	return laraveltest.New(t, laravel.Options{
		Drivers:  []db.Driver{sqlite.Driver},
		Views:    views,
		Packages: []laravel.Package{gocms.New(func(cfg *gocms.Config) { cfg.AssetDisk = "public" })},
		Routes: laravel.Routes{Web: func(route *routing.Router, _ *config.Config) {
			route.Get("/t/{name}", func(r *web.Request) *web.Response { return web.View(r.PathValue("name"), nil) })
		}},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:"}), laraveltest.RefreshDatabase, laraveltest.FakeDisk("public"))
}

func create[T any](t *testing.T, client *laraveltest.Client, row T) {
	t.Helper()
	if err := model.Create(client.Context(), &row); err != nil {
		t.Fatal(err)
	}
}

func text(body string) string { return strings.Join(strings.Fields(body), " ") }

func TestEntryQueries(t *testing.T) {
	list := func(args string) string { return `{{range cmsEntries ` + args + `}}{{.Slug}} {{end}}` }
	queries := map[string][2]string{
		"default":    {`"news"`, "c b a"},
		"limit":      {`"news" "limit" 2`, "c b"},
		"offset":     {`"news" "offset" 1`, "b a"},
		"sortfield":  {`"news" "sort" "rank"`, "b c a"},
		"sorttitle":  {`"news" "sort" "-title"`, "c b a"},
		"intag":      {`"news" "tags" "go"`, "b a"},
		"anyof":      {`"news" "tags" (list "web" "db")`, "c b"},
		"nottag":     {`"news" "tags:not" "go"`, "c"},
		"single":     {`"news" "kind" "x"`, "a"},
		"notmissing": {`"news" "kind:not" "x"`, "c b"},
		"bool":       {`"news" "hot" true`, "b"},
		"number":     {`"news" "rank:gt" 1`, "c a"},
		"contains":   {`"news" "title:contains" "LPH"`, "a"},
		"before":     {`"news" "date:lt" "2020-01-03"`, "b a"},
		"past":       {`"news" "date:lt" now`, "c b a"},
		"notself":    {`"news" "id:not" "a"`, "c b"},
		"several":    {`"news,pages" "sort" "slug"`, "a b c home"},
		"all":        {`"*" "sort" "slug"`, "a b c home"},
		"nothing":    {`"news" "tags" (list)`, ""},
		"quotes":     {`"news" "title" "x' OR 1=1 --"`, ""},
	}
	pages := map[string]string{
		"old":      `{{range cmsCollection "news"}}{{.Slug}} {{end}}|{{with cmsEntry "news" "later"}}leak{{end}}|{{with cmsEntry "news" "b"}}{{.Title}}{{end}}`,
		"paged":    `{{with cmsPaginate "news" "per_page" 2}}{{range .Items}}{{.Slug}} {{end}}total {{.Total}}{{template "pagination::links" .}}{{end}}`,
		"badname":  list(`"news" "a b" 1`),
		"badop":    list(`"news" "rank:near" 1`),
		"odd":      list(`"news" "limit"`),
		"baddate":  list(`"news" "date:lt" "soon"`),
		"badlimit": list(`"news" "limit" "many"`),
	}
	for name, q := range queries {
		pages[name] = list(q[0])
	}
	client := templateApp(t, pages)
	create(t, client, models.Collection{Handle: "news", Title: "News", Settings: db.NewJSON(models.CollectionSettings{
		Dated: true, FutureDateBehavior: "private", Routes: map[string]string{"default": "/news/{slug}"}})})
	create(t, client, models.Collection{Handle: "pages", Title: "Pages"})
	create(t, client, models.Taxonomy{Handle: "tags", Title: "Tags"})
	uri := "/tags/go"
	create(t, client, models.Term{ID: "go", Site: "default", Taxonomy: "tags", Slug: "go", URI: &uri})
	add := func(collection, slug string, date time.Time, published bool, data map[string]any) {
		uri := "/" + collection + "/" + slug
		create(t, client, models.Entry{ID: slug, Site: "default", Collection: collection, Blueprint: collection, Slug: slug, URI: &uri, Date: &date, Published: published, Data: db.NewJSON(data)})
	}
	day := func(d int) time.Time { return time.Date(2020, 1, d, 0, 0, 0, 0, time.UTC) }
	add("news", "a", day(1), true, map[string]any{"title": "Alpha", "rank": 3, "tags": []any{"go"}, "kind": "x"})
	add("news", "b", day(2), true, map[string]any{"title": "Beta", "rank": 1, "tags": []any{"go", "web"}, "hot": true})
	add("news", "c", day(3), true, map[string]any{"title": "Gamma", "rank": 2, "tags": "db"})
	add("news", "draft", day(4), false, map[string]any{"title": "Draft", "tags": []any{"go"}})
	add("news", "later", time.Now().AddDate(1, 0, 0), true, map[string]any{"title": "Later", "tags": []any{"go"}})
	add("pages", "home", day(1), true, map[string]any{"title": "Home"})

	for name, q := range queries {
		if got := text(client.Get("/t/" + name).AssertOK().Body); got != q[1] {
			t.Errorf("%s: cmsEntries %s gave %q, want %q", name, q[0], got, q[1])
		}
	}
	if got := text(client.Get("/t/old").Body); got != "c b a ||Beta" {
		t.Errorf("older functions gave %q", got)
	}
	for _, name := range []string{"badname", "badop", "odd", "baddate", "badlimit"} {
		client.Get("/t/" + name).AssertStatus(500)
	}
	first := client.Get("/t/paged?q=x").AssertOK().AssertSee("total 3").AssertSee("page=2").AssertSee("q=x").Body
	if !strings.HasPrefix(text(first), "c b total") {
		t.Errorf("page 1: %s", text(first))
	}
	if got := text(client.Get("/t/paged?page=2").AssertOK().Body); !strings.HasPrefix(got, "a total 3") {
		t.Errorf("page 2: %s", got)
	}
	for _, page := range []string{"/tags/go", "/sitemap.xml"} {
		client.Get(page).AssertOK().AssertSee("/news/b").AssertDontSee("/news/later").AssertDontSee("/news/draft")
	}
}

func TestPreparedFields(t *testing.T) {
	client := templateApp(t, map[string]string{
		"event/show": `{{with .Fields.photo}}[{{.URL}} {{.Alt}} {{.}}]{{end}}{{with .Fields.missing}}no{{end}}` +
			`{{range .Fields.gallery}}({{.URL}}){{end}} {{date "2 Jan 2006" .Fields.day}} {{.Fields.text}} {{.Fields.body}}` +
			`{{with .Fields.host}}host={{.Title}} {{.URI}} {{.Fields.day | date "2006"}}{{end}} n={{len .Fields.related}}` +
			`{{range .Fields.tags}} tag={{.Title}}{{end}} <a href="{{.Fields.more}}">x</a>` +
			`{{range .Fields.rows}} row={{.when | date "2006"}}{{.pic.URL}}{{end}}{{range .Fields.blocks}} {{.type}}={{.pic.URL}}{{end}}` +
			` {{cmsExcerpt 2 .Data.body}} {{cmsExcerpt 3 .Fields.text}} {{cmsReadingTime .Data.body}} raw={{.Data.photo}}`,
		"funcs": `{{cmsMarkdown "**b** <script>x</script> [l](javascript:alert(1))"}}{{cmsReadingTime ""}}`,
	})
	field := func(handle, kind string, config map[string]any) any {
		if config == nil {
			config = map[string]any{}
		}
		config["type"] = kind
		return map[string]any{"handle": handle, "field": config}
	}
	one := func() map[string]any { return map[string]any{"max_items": 1, "container": "assets"} }
	create(t, client, models.Collection{Handle: "event", Title: "Event", Settings: db.NewJSON(models.CollectionSettings{Dated: true, FutureDateBehavior: "private"})})
	create(t, client, models.Blueprint{Namespace: "collections.event", Handle: "event", Data: db.NewJSON(map[string]any{"fields": []any{
		field("photo", "assets", one()), field("missing", "assets", one()),
		field("gallery", "assets", map[string]any{"container": "assets"}),
		field("day", "date", nil), field("text", "markdown", nil), field("body", "bard", nil),
		field("host", "entries", map[string]any{"max_items": 1}), field("related", "entries", nil),
		field("tags", "terms", map[string]any{"taxonomies": []any{"tags"}}), field("more", "link", nil),
		field("rows", "grid", map[string]any{"fields": []any{field("when", "date", nil), field("pic", "assets", one())}}),
		field("blocks", "replicator", map[string]any{"sets": map[string]any{"media": map[string]any{"sets": map[string]any{"image": map[string]any{"fields": []any{field("pic", "assets", one())}}}}}}),
	}})})
	create(t, client, models.AssetContainer{Handle: "assets", Title: "Assets", Disk: "public"})
	create(t, client, models.AssetMeta{Container: "assets", Path: "a.jpg", Basename: "a.jpg", Data: db.NewJSON(map[string]any{"alt": "An A"})})
	create(t, client, models.Term{ID: "t1", Site: "default", Taxonomy: "tags", Slug: "go", Data: db.NewJSON(map[string]any{"title": "Go"})})
	create(t, client, models.Term{ID: "t2", Site: "default", Taxonomy: "other", Slug: "go", Data: db.NewJSON(map[string]any{"title": "Wrong"})})
	add := func(id string, date time.Time, data map[string]any) {
		uri := "/event/" + id
		create(t, client, models.Entry{ID: id, Site: "default", Collection: "event", Blueprint: "event", Slug: id, URI: &uri, Date: &date, Published: true, Data: db.NewJSON(data)})
	}
	past := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	add("host", past, map[string]any{"title": "Host", "day": "2019-05-06"})
	add("hidden", time.Now().AddDate(1, 0, 0), map[string]any{"title": "Hidden"})
	add("main", past, map[string]any{
		"title": "Main", "photo": "a.jpg", "gallery": []any{"assets::a.jpg", "a.jpg"}, "day": "2020-02-03", "text": "Some *fine* words here",
		"body": []any{map[string]any{"type": "paragraph", "content": []any{map[string]any{"type": "text", "text": "Hello big world"}}}},
		"host": "host", "related": []any{"hidden", "main", "gone"}, "tags": []any{"go"}, "more": "entry::host",
		"rows":   []any{map[string]any{"when": "2018-01-01", "pic": "a.jpg"}},
		"blocks": []any{map[string]any{"type": "image", "pic": "a.jpg"}, map[string]any{"type": "image", "enabled": false, "pic": "a.jpg"}},
	})
	body := text(client.Get("/event/main").AssertOK().Body)
	for _, want := range []string{
		"a.jpg An A ", "3 Feb 2020", "<em>fine</em>", "<p>Hello big world</p>", "host=Host /event/host 2019", " n=1", "tag=Go", `href="/event/host"`,
		"row=2018", "image=", "Hello big...", "Some fine words...", " 1 raw=a.jpg",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q in %s", want, body)
		}
	}
	if strings.Contains(body, "Wrong") || strings.Count(body, "image=") != 1 || strings.Count(body, "(") != 2 {
		t.Error(fmt.Sprint("unexpected content: ", body))
	}
	funcs := client.Get("/t/funcs").AssertOK().Body
	if !strings.Contains(funcs, "<strong>b</strong>") || strings.Contains(funcs, "<script>") || strings.Contains(funcs, "javascript:") || !strings.HasSuffix(strings.TrimSpace(funcs), "0") {
		t.Errorf("unsafe or wrong Markdown: %s", funcs)
	}
}

func TestAPIHidesScheduledEntriesFromVisitors(t *testing.T) {
	client := newTestApp(t, nil)
	_, token := seedAdminAndToken(t, client)
	create(t, client, models.Collection{Handle: "news", Title: "News", Settings: db.NewJSON(models.CollectionSettings{Dated: true, FutureDateBehavior: "private"})})
	create(t, client, models.Collection{Handle: "events", Title: "Events", Settings: db.NewJSON(models.CollectionSettings{Dated: true, PastDateBehavior: "private"})})
	add := func(collection, id string, years int, published bool) {
		date := time.Now().AddDate(years, 0, 0)
		create(t, client, models.Entry{ID: id, Site: "default", Collection: collection, Blueprint: collection, Slug: "slug-" + id, Date: &date, Published: published, Data: db.NewJSON(map[string]any{"title": "title-" + id})})
	}
	add("news", "now", -1, true)
	add("news", "later", 1, true)
	add("news", "draft", -1, false)
	add("events", "coming", 1, true)
	add("events", "over", -1, true)
	create(t, client, models.Tree{Handle: "news", Type: "collection", Site: "default", Settings: db.NewJSON(map[string]any{}), Tree: db.NewJSON([]models.TreeNode{
		{Entry: "now", Children: []models.TreeNode{{Entry: "draft", Title: "title-draft"}}},
		{Entry: "later", Children: []models.TreeNode{{Title: "below-later", URL: "/x"}}},
		{Title: "a link", URL: "/y"},
	})})

	user := client.WithHeader("Authorization", "Bearer "+token)
	for path, hidden := range map[string][]string{
		"/api/cms/collections/news/entries":                         {"title-later", "title-draft"},
		"/api/cms/collections/news/entries?filter[slug]=slug-later": {"title-later"},
		"/api/cms/collections/events/entries":                       {"title-over"},
		"/api/cms/collections/news/tree":                            {"later", "title-draft", "below-later"},
	} {
		visitor, signedIn := client.Get(path).AssertOK(), user.Get(path).AssertOK()
		for _, text := range hidden {
			visitor.AssertDontSee(text)
			signedIn.AssertSee(text)
		}
	}
	client.Get("/api/cms/collections/news/entries").AssertSee("title-now")
	client.Get("/api/cms/collections/events/entries").AssertSee("title-coming")
	client.Get("/api/cms/collections/news/tree").AssertSee(`"now"`).AssertSee("a link")
	for _, name := range []string{"news/entries/later", "news/entries/slug-later", "news/entries/draft", "events/entries/over"} {
		client.Get("/api/cms/collections/" + name).AssertStatus(404)
		user.Get("/api/cms/collections/" + name).AssertOK()
	}
	client.Get("/api/cms/collections/news/entries/slug-now").AssertOK()
}
