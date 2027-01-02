package members

import (
	"bytes"
	"context"
	"fmt"

	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"

	"github.com/ekrist1/gocms/assets"
	cms "github.com/ekrist1/gocms/models"
)

// seed adds a collection for members, a protected container with a file, a
// member to sign in as, and a group that the member isn't in. What is there already is left alone.
func seed(ctx context.Context) error {
	if n, err := model.Query[cms.Collection]().WhereEq("handle", "members").Count(ctx); err != nil || n > 0 {
		return err
	}
	password, err := hash.Make(ctx, "password")
	if err != nil {
		return err
	}
	board := newGroup("Board")
	member := Member{Name: "Demo member", Email: "member@example.com", Password: password}
	// The files must be on a private disk. Anyone can open those on a public one.
	files := cms.AssetContainer{Handle: "member_files", Title: "Member files", Disk: "local", Settings: db.NewJSON(cms.AssetContainerSettings{
		Root: "member-files", Access: "members",
		AllowUploads: true, AllowDownloading: true, AllowRenaming: true, AllowMoving: true, CreateFolders: true,
	})}
	collection := cms.Collection{Handle: "members", Title: "Members", Settings: db.NewJSON(cms.CollectionSettings{
		Access: "members", Template: Template.Name, DefaultPublishState: true,
		Routes: map[string]string{"default": "/members/{slug}"},
	})}
	fields := cms.Blueprint{Namespace: "collections.members", Handle: "members", Data: db.NewJSON(map[string]any{"title": "Members", "fields": []any{
		field("title", "text", "Title", nil),
		field("intro", "textarea", "Introduction", map[string]any{"instructions": "Everyone can see this, also those who aren't members."}),
		field("content", "bard", "Content", nil),
		field("downloads", "assets", "Downloads", map[string]any{"container": "member_files"}),
	}})}
	for _, create := range []func() error{
		func() error { return model.Create(ctx, &member) },
		func() error { return model.Create(ctx, &board) },
		func() error { return model.Create(ctx, &files) },
		func() error { return model.Create(ctx, &collection) },
		func() error { return model.Create(ctx, &fields) },
	} {
		if err := create(); err != nil {
			return err
		}
	}
	if _, err := assets.Upload(ctx, &files, "", "handbook.pdf", bytes.NewReader(pdf("The member handbook")), "application/pdf", map[string]any{"title": "The member handbook"}); err != nil {
		return err
	}

	entry := func(slug, title, intro, text, access string, downloads ...any) error {
		uri := "/members/" + slug
		return model.Create(ctx, &cms.Entry{
			Site: "default", Collection: "members", Blueprint: "members", Slug: slug, URI: &uri, Published: true, Status: "published", Access: access,
			Data: db.NewJSON(map[string]any{"title": title, "intro": intro, "downloads": downloads, "content": []any{
				map[string]any{"type": "paragraph", "content": []any{map[string]any{"type": "text", "text": text}}},
			}}),
		})
	}
	if err := entry("handbook", "The member handbook", "All you need to know, in one file.", "Only members can read this, and open the file below.", "", "handbook.pdf"); err != nil {
		return err
	}
	if err := entry("board-minutes", "Minutes of the board", "What the board decided.", "Only the group Board can read this.", "group:"+board.Handle); err != nil {
		return err
	}
	return entry("about-membership", "About the membership", "What you get as a member.", "This page is in the same collection, but is open to everyone.", cms.Public)
}

func field(handle, kind, label string, more map[string]any) map[string]any {
	settings := map[string]any{"type": kind, "display": label}
	for k, v := range more {
		settings[k] = v
	}
	return map[string]any{"handle": handle, "field": settings}
}

// pdf makes a file with one line of text.
func pdf(text string) []byte {
	var b bytes.Buffer
	content := fmt.Sprintf("BT /F1 24 Tf 72 720 Td (%s) Tj ET", text)
	b.WriteString("%PDF-1.4\n")
	objects := []string{
		"<</Type/Catalog/Pages 2 0 R>>",
		"<</Type/Pages/Kids[3 0 R]/Count 1>>",
		"<</Type/Page/Parent 2 0 R/MediaBox[0 0 595 842]/Contents 4 0 R/Resources<</Font<</F1 5 0 R>>>>>>",
		fmt.Sprintf("<</Length %d>>stream\n%s\nendstream", len(content), content),
		"<</Type/Font/Subtype/Type1/BaseFont/Helvetica>>",
	}
	offsets := make([]int, len(objects))
	for i, object := range objects {
		offsets[i] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj%s endobj\n", i+1, object)
	}
	start := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, offset := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&b, "trailer<</Size %d/Root 1 0 R>>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, start)
	return b.Bytes()
}
