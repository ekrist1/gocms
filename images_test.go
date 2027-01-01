package gocms_test

import (
	"bytes"
	"errors"
	"html"
	"image"
	"image/color"
	"image/jpeg"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/storage"
	"go.laravel.com/web"

	gocms "github.com/ekrist1/gocms"
	"github.com/ekrist1/gocms/assets"
	"github.com/ekrist1/gocms/images"
	"github.com/ekrist1/gocms/models"
)

// counting notes how often images are made.
type counting struct {
	images.WebP
	made *int
	fail *error
}

func (d counting) Resize(source []byte, job images.Job) (images.Result, error) {
	*d.made++
	if *d.fail != nil {
		return images.Result{}, *d.fail
	}
	return d.WebP.Resize(source, job)
}

func photo(w, h int) []byte {
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			m.Set(x, y, color.RGBA{uint8(x * 255 / w), uint8(y * 255 / h), 90, 255})
		}
	}
	var b bytes.Buffer
	_ = jpeg.Encode(&b, m, nil)
	return b.Bytes()
}

func TestImages(t *testing.T) {
	made, fail := 0, error(nil)
	pages := map[string]string{
		"url":     `{{(cmsAssetMeta "assets::a b.jpg").ImageURL "card"}}`,
		"picture": `{{(cmsAssetMeta "assets::a b.jpg").Picture "card" "class" "big \"one\"" "loading" "eager"}}`,
		"lazy":    `{{(cmsAssetMeta "assets::a b.jpg").Picture "card"}}`,
		"svg":     `{{with cmsAssetMeta "assets::logo.svg"}}{{.Picture "card"}} {{.ImageURL "card"}}{{end}}`,
		"text":    `[{{(cmsAssetMeta "assets::notes.txt").Picture "card"}}]`,
		"private": `{{(cmsAssetMeta "secret::a.jpg").ImageURL "card"}}`,
		"typo":    `{{(cmsAssetMeta "assets::a b.jpg").Picture "crad"}}`,
		"odd":     `{{(cmsAssetMeta "assets::a b.jpg").Picture "card" "class"}}`,
	}
	views := fstest.MapFS{}
	for name, body := range pages {
		views[name+".html"] = &fstest.MapFile{Data: []byte(body)}
	}
	client := laraveltest.New(t, laravel.Options{
		Drivers: testDrivers,
		Views:   views,
		Packages: []laravel.Package{gocms.New(func(cfg *gocms.Config) {
			cfg.AssetDisk = "public"
			cfg.Images = images.Presets{"card": {Width: 400, Height: 200, Fit: images.Crop}}
			cfg.ImageDriver = counting{made: &made, fail: &fail}
		})},
		Routes: laravel.Routes{Web: func(route *routing.Router, _ *config.Config) {
			route.Get("/t/{name}", func(r *web.Request) *web.Response { return web.View(r.PathValue("name"), nil) })
		}},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabase()}), laraveltest.RefreshDatabase, laraveltest.FakeDisk("public", "local")).WithoutRedirects()
	ctx := client.Context()
	public := models.AssetContainer{Handle: "assets", Title: "Assets", Disk: "public"}
	secret := models.AssetContainer{Handle: "secret", Title: "Secret", Disk: "local"}
	create(t, client, public)
	create(t, client, secret)
	upload := func(c *models.AssetContainer, name string, data []byte) {
		t.Helper()
		if _, err := assets.Upload(ctx, c, "", name, bytes.NewReader(data), "", map[string]any{"alt": `A "dog"`}); err != nil {
			t.Fatal(err)
		}
	}
	upload(&public, "a b.jpg", photo(1000, 1000))
	upload(&public, "logo.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`))
	upload(&public, "notes.txt", []byte("hello"))
	upload(&secret, "a.jpg", photo(600, 600))
	address := func(page string) string {
		t.Helper()
		return html.UnescapeString(client.Get("/t/" + page).AssertOK().Body)
	}
	size := func(body string) image.Point {
		t.Helper()
		m, kind, err := image.DecodeConfig(strings.NewReader(body))
		if err != nil || kind != "webp" {
			t.Fatalf("got %q, %v", kind, err)
		}
		return image.Pt(m.Width, m.Height)
	}

	// Made once, and kept.
	link := address("url")
	res := client.Get(link).AssertOK().AssertHeader("Content-Type", "image/webp").AssertHeader("Cache-Control", "public, max-age=31536000, immutable")
	if got := size(res.Body); got != image.Pt(400, 200) {
		t.Errorf("made %v", got)
	}
	if res.Header.Get("Set-Cookie") != "" {
		t.Error("an image sets a cookie")
	}
	client.Get(link).AssertOK()
	if made != 1 {
		t.Errorf("made %d times", made)
	}

	// Every address in the element works, in the width that it says.
	tag := client.Get("/t/picture").AssertOK().Body
	for _, want := range []string{`width="400"`, `height="200"`, `alt="A &#34;dog&#34;"`, `class="big &#34;one&#34;"`, `loading="eager"`, `sizes="(max-width: 400px)`} {
		if !strings.Contains(tag, want) {
			t.Errorf("%s is missing from %s", want, tag)
		}
	}
	if !strings.Contains(client.Get("/t/lazy").Body, `loading="lazy" sizes="auto, (max`) {
		t.Error("a lazy image doesn't choose its width from the page")
	}
	candidates := regexp.MustCompile(`(/cms-images/\S+) (\d+)w`).FindAllStringSubmatch(tag, -1)
	if len(candidates) != 4 {
		t.Fatalf("candidates %v", candidates)
	}
	for i, want := range []image.Point{{400, 200}, {320, 160}, {640, 320}, {800, 400}} {
		if got := size(client.Get(candidates[i][1]).AssertOK().Body); got != want || candidates[i][2] != strings.Split(want.String(), ",")[0][1:] {
			t.Errorf("%v gives %v", candidates[i], got)
		}
	}

	// Other files are used as they are, and mistakes in templates are errors.
	if body := address("svg"); !strings.Contains(body, `src="`) || strings.Contains(body, "cms-images") || !strings.Contains(body, "logo.svg") {
		t.Errorf("svg: %s", body)
	}
	client.Get("/t/text").AssertOK().AssertSee("[]")
	client.Get("/t/typo").AssertStatus(500)
	client.Get("/t/odd").AssertStatus(500)

	// Only what the presets offer can be made.
	for _, bad := range []string{strings.Replace(link, "/card/0/", "/card/401/", 1), strings.Replace(link, "/card/", "/other/", 1), "/cms-images/x/999/card/0/a.webp", "/cms-images/x/y/card/0/a.webp"} {
		client.Get(bad).AssertStatus(404)
	}

	// A new focal point gives a new address. The old one leads there.
	row, err := model.Query[models.AssetMeta]().WhereEq("path", "a b.jpg").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := model.Update(ctx, &row, db.Values{"data": db.NewJSON(map[string]any{"focus": "50-0"}), "width": nil, "height": nil}); err != nil {
		t.Fatal(err)
	}
	moved := address("url")
	if moved == link {
		t.Error("the address is the same with another focal point")
	}
	client.Get(link).AssertStatus(302).AssertHeader("Location", moved)
	if strings.Contains(address("picture"), "width=") {
		t.Error("the size is given without being known")
	}
	client.Get(moved).AssertOK()
	if !strings.Contains(address("picture"), `width="400"`) {
		t.Error("the size wasn't stored")
	}

	// Private images need an address that was handed out, and it expires.
	private := address("private")
	res = client.Get(private).AssertOK()
	if caching := res.Header.Get("Cache-Control"); !strings.HasPrefix(caching, "private, max-age=") {
		t.Errorf("caching %s", caching)
	}
	path, _, _ := strings.Cut(private, "?")
	for _, bad := range []string{path, path + "?expires=99999999999", path + "?expires=1"} {
		client.Get(bad).AssertStatus(404)
	}

	// Without a smaller version, the page still has an image.
	fail = errors.New("broken")
	upload(&public, "broken.jpg", photo(10, 10))
	row, _ = model.Query[models.AssetMeta]().WhereEq("path", "broken.jpg").First(ctx)
	res = client.Get(strings.Replace(link, regexp.MustCompile(`/\d+/card`).FindString(link), "/"+strconv.FormatInt(row.ID, 10)+"/card", 1)).AssertStatus(302)
	res = client.Get(res.Header.Get("Location")).AssertStatus(302)
	if to := res.Header.Get("Location"); !strings.Contains(to, "broken.jpg") || strings.Contains(to, "cms-images") {
		t.Errorf("leads to %s", to)
	}
	fail = nil

	// What GoCMS makes isn't in the library, and can't be written over.
	kept := 0
	for file, err := range storage.From(ctx).Disk("public").AllFiles(ctx, assets.InternalFolder) {
		if err != nil || file == "" {
			t.Fatal(err)
		}
		kept++
	}
	if n, err := assets.SyncContainer(ctx, &public); err != nil || n != 4 || kept == 0 {
		t.Errorf("synced %d files beside %d made ones, %v", n, kept, err)
	}
	if _, err := assets.Upload(ctx, &public, ".gocms/images", "x.jpg", bytes.NewReader(nil), "", nil); err == nil {
		t.Error("uploaded to the internal folder")
	}
	if err := model.Delete(ctx, &row); err != nil {
		t.Fatal(err)
	}
}
