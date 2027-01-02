package gocms_test

import (
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/ekrist1/gocms/assets"
	"github.com/ekrist1/gocms/commands"
	"github.com/ekrist1/gocms/models"
)

var everything = models.AssetContainerSettings{AllowUploads: true, AllowDownloading: true, AllowRenaming: true, AllowMoving: true, CreateFolders: true}

func TestAssetFoldersMovesAndReferences(t *testing.T) {
	client := newTestApp(t, nil)
	ctx := client.Context()
	c := models.AssetContainer{Handle: "media", Title: "Media", Disk: "public", Settings: db.NewJSON(everything)}
	if err := model.Create(ctx, &c); err != nil {
		t.Fatal(err)
	}
	upload := func(folder, name string) models.AssetMeta {
		t.Helper()
		v, err := assets.Upload(ctx, &c, folder, name, strings.NewReader("x"), "text/plain", nil)
		if err != nil {
			t.Fatal(err)
		}
		return v.AssetMeta
	}
	a := upload("blog/2027", "hero.txt")
	upload("", "hero.txt")

	// A blueprint field limited to one container stores bare paths.
	bp := models.Blueprint{Namespace: "collections.news", Handle: "news", Data: db.NewJSON(map[string]any{"fields": []any{
		map[string]any{"handle": "cover", "field": map[string]any{"type": "assets", "container": "media"}},
		map[string]any{"handle": "note", "field": map[string]any{"type": "text"}},
	}})}
	if err := model.Create(ctx, &bp); err != nil {
		t.Fatal(err)
	}
	col := models.Collection{Handle: "news", Title: "News", Settings: db.NewJSON(models.CollectionSettings{Revisions: true})}
	if err := model.Create(ctx, &col); err != nil {
		t.Fatal(err)
	}
	e := models.Entry{ID: "11111111-1111-4111-8111-111111111111", Site: "default", Slug: "one", Collection: "news", Blueprint: "news", Data: db.NewJSON(map[string]any{
		"cover": []any{"blog/2027/hero.txt"}, "note": "blog/2027/hero.txt",
		"content": []any{map[string]any{"type": "image", "attrs": map[string]any{"src": "media::blog/2027/hero.txt"}}, map[string]any{"type": "image", "attrs": map[string]any{"src": "asset::media::blog/2027/hero.txt"}}},
	})}
	if _, err := models.SaveEntry(ctx, &col, &e, true, false, "Test"); err != nil {
		t.Fatal(err)
	}

	folders, err := assets.Folders(ctx, &c)
	if err != nil || !slices.Equal(folders, []string{"blog", "blog/2027"}) {
		t.Fatalf("folders = %v, %v", folders, err)
	}
	if _, err := assets.CreateFolder(ctx, &c, "", "blog"); !errors.Is(err, assets.ErrExists) {
		t.Fatalf("duplicate folder: %v", err)
	}
	for _, bad := range []string{"", "..", "a/b", ".hidden", "a::b"} {
		if _, err := assets.CreateFolder(ctx, &c, "", bad); !errors.Is(err, assets.ErrInvalidName) {
			t.Errorf("CreateFolder(%q) = %v", bad, err)
		}
	}
	if _, err := assets.MoveFolder(ctx, &c, "blog", "blog/2027", "blog"); !errors.Is(err, assets.ErrFolderCycle) {
		t.Fatalf("cycle: %v", err)
	}
	if err := assets.Move(ctx, &c, []models.AssetMeta{a}, ""); !errors.Is(err, assets.ErrExists) {
		t.Fatalf("collision: %v", err)
	}
	if used, err := assets.Usages(ctx, "media", a.Path); err != nil || len(used) != 1 || used[0].ID != e.ID {
		t.Fatalf("usages = %v, %v", used, err)
	}

	if _, err := assets.MoveFolder(ctx, &c, "blog", "", "stories"); err != nil {
		t.Fatal(err)
	}
	a, err = model.Find[models.AssetMeta](ctx, a.ID)
	if err != nil || a.Path != "stories/2027/hero.txt" {
		t.Fatalf("moved asset = %+v, %v", a, err)
	}
	if err := assets.Rename(ctx, &c, &a, "lead"); err != nil {
		t.Fatal(err)
	}
	const want = "stories/2027/lead.txt"
	if ok, _ := assets.DiskFor(ctx, &c).Exists(ctx, want); !ok {
		t.Fatal("file did not move with its record")
	}
	check := func(data map[string]any) {
		t.Helper()
		b, _ := json.Marshal(data)
		s := string(b)
		for _, part := range []string{`["` + want + `"]`, `"media::` + want, `"asset::media::` + want, `"note":"blog/2027/hero.txt"`} {
			if !strings.Contains(s, part) {
				t.Errorf("content is missing %s: %s", part, s)
			}
		}
	}
	got, err := model.Find[models.Entry](ctx, e.ID)
	if err != nil {
		t.Fatal(err)
	}
	check(got.Data.V)
	if got.Version <= e.Version {
		t.Error("a stale editor can restore an old asset path")
	}
	if refs, err := assets.Usages(ctx, "media", want); err != nil || len(refs) != 1 || refs[0].ID != e.ID {
		t.Fatalf("moved references: %v %v", refs, err)
	}
	if refs, err := assets.Usages(ctx, "media", "blog/2027/hero.txt"); err != nil || len(refs) != 0 {
		t.Fatalf("stale references: %v %v", refs, err)
	}
	if !got.UpdatedAt.Equal(e.UpdatedAt) {
		t.Error("moving an asset must not count as editing the entry")
	}
	rev, err := model.Query[models.EntryRevision]().WhereEq("entry_id", e.ID).First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	check(rev.Snapshot.V.Data)

	// The old name is free again, and deleting a folder removes everything in it.
	if _, err := assets.CreateFolder(ctx, &c, "", "blog"); err != nil {
		t.Fatalf("recreate the old folder: %v", err)
	}
	if err := assets.DeleteFolder(ctx, &c, "stories"); err != nil {
		t.Fatal(err)
	}
	if ok, _ := assets.DiskFor(ctx, &c).Exists(ctx, want); ok {
		t.Fatal("deleting a folder left its files")
	}
	if folders, _ = assets.Folders(ctx, &c); !slices.Equal(folders, []string{"blog"}) {
		t.Fatalf("folders after delete = %v", folders)
	}
}

func TestContainersShareADiskSafely(t *testing.T) {
	client := newTestApp(t, nil)
	ctx := client.Context()
	create := func(handle, root string) (*models.AssetContainer, error) {
		s := everything
		s.Root = root
		c := &models.AssetContainer{Handle: handle, Title: handle, Disk: "public", Settings: db.NewJSON(s)}
		if err := assets.CheckContainer(ctx, c); err != nil {
			return nil, err
		}
		return c, model.Create(ctx, c)
	}
	main, err := create("main", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := create("twin", ""); err == nil {
		t.Fatal("two containers may not use the same location")
	}
	docs, err := create("docs", "docs")
	if err != nil {
		t.Fatal(err)
	}
	for c, body := range map[*models.AssetContainer]string{main: "main", docs: "docs"} {
		if _, err := assets.Upload(ctx, c, "", "same.txt", strings.NewReader(body), "text/plain", nil); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := assets.Upload(ctx, main, "docs", "same.txt", strings.NewReader("!"), "text/plain", nil); !errors.Is(err, assets.ErrReserved) {
		t.Fatalf("writing into another container: %v", err)
	}
	if _, err := create("late", "docs"); err == nil {
		t.Fatal("duplicate root accepted")
	}
	for c, want := range map[*models.AssetContainer]int{main: 1, docs: 1} {
		if n, err := assets.SyncContainer(ctx, c); err != nil || n != want {
			t.Errorf("sync %s = %d, %v", c.Handle, n, err)
		}
	}
	if err := assets.Delete(ctx, main, "same.txt"); err != nil {
		t.Fatal(err)
	}
	if b, err := assets.DiskFor(ctx, docs).Get(ctx, "docs/same.txt"); err != nil || string(b) != "docs" {
		t.Fatalf("other container's file = %q, %v", b, err)
	}
	for name, body := range map[string]string{"x.html": "<p>", "x.svg": `<svg onload="alert(1)"/>`} {
		if _, err := assets.Upload(ctx, main, "", name, strings.NewReader(body), "text/plain", nil); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if _, err := assets.Upload(ctx, main, "", "ok.svg", strings.NewReader(`<svg xmlns="http://www.w3.org/2000/svg"><path d="M0 0"/></svg>`), "text/xml", nil); err != nil {
		t.Errorf("plain SVG: %v", err)
	}
}

func TestAssetBrowserEndpoints(t *testing.T) {
	client := newTestApp(t, nil)
	admin, _ := seedAdminAndToken(t, client)
	ctx := client.Context()
	if err := commands.SeedDemoData(ctx, "default", "public"); err != nil {
		t.Fatal(err)
	}
	cp := client.ActingAs(&admin)
	cp.PostJSON("/cp/asset-folders", map[string]any{"container": "assets", "name": "Photos"}).AssertStatus(201)
	cp.PostJSON("/cp/asset-folders", map[string]any{"container": "assets", "name": "Photos"}).AssertStatus(422).AssertSee("already exists")
	c, err := model.Query[models.AssetContainer]().WhereEq("handle", "assets").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	v, err := assets.Upload(ctx, &c, "", "100%_done.txt", strings.NewReader("x"), "text/plain", nil)
	if err != nil {
		t.Fatal(err)
	}
	id := strconv.FormatInt(v.ID, 10)
	cp.PostJSON("/cp/assets/"+id, map[string]any{"name": "finished", "alt": "A Checklist", "focus": "20-80"}).AssertOK().AssertSee("finished.txt")
	cp.PostJSON("/cp/assets/"+id, map[string]any{"focus": "left"}).AssertStatus(422)
	cp.PostJSON("/cp/assets/move", map[string]any{"container": "assets", "ids": []int64{v.ID}, "folder": "Photos"}).AssertOK()
	cp.Get("/cp/assets/browse?folder=Photos").AssertOK().AssertSee("assets::Photos/finished.txt").AssertSee("20-80")
	cp.Get("/cp/assets/browse?q=checklist").AssertOK().AssertSee("finished.txt")
	cp.Get("/cp/assets/browse?q=%25").AssertOK().AssertDontSee("finished.txt")
	cp.Get("/cp/assets/browse?type=image&folder=Photos").AssertOK().AssertDontSee("finished.txt")
	cp.PostJSON("/cp/asset-containers", map[string]any{"title": "Press Kit", "disk": "nope"}).AssertStatus(422)
	cp.PostJSON("/cp/asset-containers", map[string]any{"title": "Press Kit", "disk": "public", "settings": map[string]any{"root": "press"}}).AssertStatus(201).AssertSee("press_kit")
	cp.PostJSON("/cp/asset-folders", map[string]any{"container": "press_kit", "name": "x"}).AssertStatus(422).AssertSee("switched off")
	cp.PostJSON("/cp/asset-containers/assets", map[string]any{"title": "Assets", "disk": "public", "settings": map[string]any{"root": "elsewhere"}}).AssertStatus(422)

	if err := model.Update(ctx, &admin, db.Values{"roles": db.NewJSON([]string{"editor"}), "super": false}); err != nil {
		t.Fatal(err)
	}
	editor := client.ActingAs(&admin)
	editor.PostJSON("/cp/assets/delete", map[string]any{"container": "assets", "ids": []int64{v.ID}}).AssertStatus(403)
	editor.PostJSON("/cp/asset-containers", map[string]any{"title": "No"}).AssertStatus(403)
	editor.Get("/cp/assets/browse").AssertOK().AssertSee(`"delete":false`)
}
