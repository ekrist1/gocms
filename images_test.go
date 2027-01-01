package gocms_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"image"
	"image/color"
	"image/jpeg"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
	"time"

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
		"broken":  `{{(cmsAssetMeta "assets::broken.jpg").ImageURL "card"}}`,
		"other":   `{{(cmsAssetMeta "assets::a b.jpg").Picture "card" "src" "/placeholder.svg"}}`,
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

	// Only what the presets offer can be made, and only at addresses that were shown.
	guess := regexp.MustCompile(`[0-9a-f]{64}`).ReplaceAllString(link, strings.Repeat("0", 64))
	if guess == link {
		t.Fatal("no signature in " + link)
	}
	for _, bad := range []string{strings.Replace(link, "/card/0/", "/card/401/", 1), strings.Replace(link, "/card/", "/other/", 1), "/cms-images/x/999/card/0/a.webp", guess, "/cms-images/x/y/card/0/a.webp"} {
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

	// So does a file that is replaced, also by one of the same size a moment later.
	first := time.Now().UTC().Truncate(time.Second)
	seen := map[string]bool{}
	for _, change := range []db.Values{
		{"size": int64(2_000_000), "last_modified": &first},
		{"size": int64(3_000_000), "last_modified": &first},
		{"size": int64(3_000_000), "last_modified": new(first.Add(time.Hour))},
		{"size": int64(3_000_000), "last_modified": new(first.Add(time.Hour + time.Millisecond))},
	} {
		if err := model.Update(ctx, &row, change); err != nil {
			t.Fatal(err)
		}
		seen[address("url")] = true
	}
	if len(seen) != 4 {
		t.Errorf("4 versions of a file have %d addresses", len(seen))
	}
	if body := address("other"); !strings.Contains(body, `src="/placeholder.svg"`) || strings.Contains(body, "srcset") {
		t.Errorf("another src is overruled: %s", body)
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
	res = client.Get(address("broken")).AssertStatus(302)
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
}

// richTextApp has a page with images in rich text, at /doc.
func richTextApp(t *testing.T, change func(*gocms.Config)) *laraveltest.Client {
	t.Helper()
	client := laraveltest.New(t, laravel.Options{
		Drivers: testDrivers,
		Views:   fstest.MapFS{"doc.html": {Data: []byte(`{{cmsBard (cmsGlobal "page").doc}}`)}},
		Packages: []laravel.Package{gocms.New(func(cfg *gocms.Config) {
			cfg.AssetDisk = "public"
			change(cfg)
		})},
		Routes: laravel.Routes{Web: func(route *routing.Router, _ *config.Config) {
			route.Get("/doc", func(r *web.Request) *web.Response { return web.View("doc", nil) })
		}},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabase()}), laraveltest.RefreshDatabase, laraveltest.FakeDisk("public"))
	picture := func(src string) map[string]any {
		return map[string]any{"type": "image", "attrs": map[string]any{"src": src, "alt": `"A"`, "title": "Caption"}}
	}
	doc := []any{
		picture("asset::assets::a.jpg"),
		picture("https://example.com/b.jpg"),
		picture("javascript:alert(1)"),
		picture("assets::gone.jpg"),
		setIn("image", map[string]any{"type": "image", "image": "assets::a.jpg", "caption": "In a set"}),
	}
	c := models.AssetContainer{Handle: "assets", Title: "Assets", Disk: "public", Settings: db.NewJSON(models.AssetContainerSettings{AllowUploads: true})}
	create(t, client, c)
	for name, data := range map[string][]byte{"a.jpg": photo(1000, 500), "logo.svg": []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`)} {
		if _, err := assets.Upload(client.Context(), &c, "", name, bytes.NewReader(data), "", nil); err != nil {
			t.Fatal(err)
		}
	}
	create(t, client, models.GlobalVariables{Handle: "page", Site: "default", Data: db.NewJSON(map[string]any{"doc": doc})})
	return client
}

func TestRichTextShowsFilesWithoutAPreset(t *testing.T) {
	client := richTextApp(t, func(*gocms.Config) {})
	body := client.Get("/doc").AssertOK().Body
	if strings.Contains(body, "cms-images") || strings.Count(body, "a.jpg\"") != 2 || strings.Contains(body, "javascript") {
		t.Errorf("rendered %s", body)
	}
	if !strings.Contains(body, `<img src="https://example.com/b.jpg" alt="&#34;A&#34;" title="Caption" class="rounded-lg max-w-full h-auto"><figcaption`) {
		t.Errorf("another site's image changed: %s", body)
	}
}

func TestRichTextAndPanelShowSmallerImages(t *testing.T) {
	client := richTextApp(t, func(cfg *gocms.Config) {
		cfg.Images = images.Presets{"content": {Width: 400}}
		cfg.RichTextImage = "content"
	})
	body := client.Get("/doc").AssertOK().Body
	if strings.Count(body, "srcset=") != 2 || strings.Count(body, `width="400" height="200"`) != 2 || !strings.Contains(body, `src="https://example.com/b.jpg"`) || strings.Contains(body, "javascript") {
		t.Errorf("rendered %s", body)
	}
	if !strings.Contains(body, `alt="&#34;A&#34;"`) || !strings.Contains(body, `alt="In a set"`) {
		t.Errorf("the alternative text is lost: %s", body)
	}

	// The panel's own sizes need no preset.
	admin, _ := seedAdminAndToken(t, client)
	var listing struct {
		Assets []struct{ Name, URL, Thumb, Preview string }
	}
	if err := json.Unmarshal([]byte(client.ActingAs(&admin).Get("/cp/assets/browse?container=assets").AssertOK().Body), &listing); err != nil || len(listing.Assets) != 2 {
		t.Fatalf("listed %v, %v", listing, err)
	}
	for _, a := range listing.Assets {
		if a.Name == "logo.svg" {
			if a.Thumb != a.URL || a.Preview != a.URL {
				t.Errorf("SVG: %+v", a)
			}
			continue
		}
		for address, want := range map[string]image.Point{a.Thumb: {480, 360}, a.Preview: {1000, 500}} {
			m, _, err := image.DecodeConfig(strings.NewReader(client.Get(address).AssertOK().Body))
			if err != nil || image.Pt(m.Width, m.Height) != want {
				t.Errorf("%s is %dx%d, %v", address, m.Width, m.Height, err)
			}
		}
	}
}

func TestMadeImagesAreCleanedUp(t *testing.T) {
	client := richTextApp(t, func(cfg *gocms.Config) {
		cfg.Images = images.Presets{"card": {Width: 100, Height: 100, Fit: images.Crop}, "wide": {Width: 400}}
	})
	ctx := client.Context()
	public, err := model.Query[models.AssetContainer]().First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	disk := storage.From(ctx).Disk("public")
	made := func(id int64) map[string]bool {
		t.Helper()
		files := map[string]bool{}
		for file, err := range disk.AllFiles(ctx, assets.MadeFrom(id)) {
			if err != nil {
				t.Fatal(err)
			}
			files[file] = true
		}
		return files
	}
	find := func(path string) models.AssetMeta {
		t.Helper()
		row, err := model.Query[models.AssetMeta]().WhereEq("path", path).First(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return row
	}
	upload := func(c *models.AssetContainer, name string, data []byte) models.AssetMeta {
		t.Helper()
		if _, err := assets.Upload(ctx, c, "", name, bytes.NewReader(data), "", nil); err != nil {
			t.Fatal(err)
		}
		return find(name)
	}
	run := func(want string) {
		t.Helper()
		client.Command("cms:make-images").AssertSuccessful().AssertErrorOutputContains(want)
	}

	// Two for the panel, and each preset in its own size and other widths.
	photoRow := find("a.jpg")
	presets := images.Presets{"card": {Width: 100, Height: 100, Fit: images.Crop}, "wide": {Width: 400}}
	each := 2
	for _, p := range presets {
		each += 1 + len(p.Widths(1000, 500))
	}
	// A size that an import didn't store is found on the way.
	if err := model.Update(ctx, &photoRow, db.Values{"width": nil, "height": nil}); err != nil {
		t.Fatal(err)
	}
	run(fmt.Sprintf("Made %d images and deleted 0", each))
	if n := len(made(photoRow.ID)); n != each {
		t.Errorf("%d files, want %d", n, each)
	}
	run(fmt.Sprintf("Made 0 images and deleted 0 that were no longer used. %d were there", each))

	// Moving keeps them, and a new focal point replaces only those that are cropped.
	before := made(photoRow.ID)
	photoRow = find("a.jpg")
	if err := assets.Rename(ctx, &public, &photoRow, "renamed"); err != nil {
		t.Fatal(err)
	}
	run("Made 0 images and deleted 0")
	photoRow = find("renamed.jpg")
	if err := model.Update(ctx, &photoRow, db.Values{"data": db.NewJSON(map[string]any{"focus": "10-10"})}); err != nil {
		t.Fatal(err)
	}
	cropped := 2 + len(presets["card"].Widths(1000, 500))
	run(fmt.Sprintf("Made %d images and deleted %d", cropped, cropped))

	// Images of another container, and of assets that are gone.
	other := models.AssetContainer{Handle: "other", Title: "Other", Disk: "public", Settings: db.NewJSON(models.AssetContainerSettings{Root: "other"})}
	if err := model.Create(ctx, &other); err != nil {
		t.Fatal(err)
	}
	otherRow := upload(&other, "b.jpg", photo(50, 50))
	client.Command("cms:make-images --container=other").AssertSuccessful().AssertErrorOutputContains("Made 4 images and deleted 0")
	if err := disk.Put(ctx, assets.MadeFrom(99999)+"/x", []byte("x")); err != nil {
		t.Fatal(err)
	}
	client.Command("cms:make-images --container=other").AssertSuccessful().AssertErrorOutputContains("deleted 1")
	if len(made(photoRow.ID)) != len(before) {
		t.Error("another container's images were deleted")
	}
	client.Command("cms:make-images --container=nope").AssertFailed()

	// A broken file is a warning, and the rest are made.
	broken := photo(300, 300)
	brokenRow := upload(&public, "0-broken.jpg", broken[:len(broken)/3])
	run("couldn't be resized")
	if len(made(brokenRow.ID)) != 0 {
		t.Error("something was made from a broken file")
	}

	// Replacing and deleting take them away.
	upload(&public, "renamed.jpg", photo(600, 600))
	if n := len(made(photoRow.ID)); n != 0 {
		t.Errorf("%d images of a replaced file are left", n)
	}
	run("Made")
	if len(made(photoRow.ID)) == 0 {
		t.Error("none were made of the new file")
	}
	if err := assets.Delete(ctx, &public, "renamed.jpg"); err != nil {
		t.Fatal(err)
	}
	if len(made(photoRow.ID)) != 0 {
		t.Error("images of a deleted file are left")
	}
	second := upload(&other, "c.jpg", photo(50, 50))
	run("Made 4 images")
	if err := assets.DeleteContainer(ctx, &other); err != nil {
		t.Fatal(err)
	}
	if len(made(otherRow.ID))+len(made(second.ID)) != 0 {
		t.Error("images of a removed container are left")
	}
	if ok, err := disk.Exists(ctx, "other/b.jpg"); err != nil || !ok {
		t.Errorf("the container's own files are gone, %v", err)
	}
}
