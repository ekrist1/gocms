package components

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"math"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/ekrist1/gocms"
	"github.com/ekrist1/gocms/assets"
	cms "github.com/ekrist1/gocms/models"
)

// seed adds the three sets, a collection that uses them, and a page with
// images. What is there already is left alone.
func seed(ctx context.Context) error {
	if n, err := model.Query[cms.Collection]().WhereEq("handle", "examples").Count(ctx); err != nil || n > 0 {
		return err
	}
	label := field("label", "text", "Label", map[string]any{"instructions": "Read aloud by screen readers."})
	for _, set := range []cms.SharedSet{
		newSet("faq", "Questions", "ListChecks", "Questions and answers that fold out",
			field("questions", "grid", "Questions", map[string]any{"validate": "required", "fields": []any{
				field("question", "text", "Question", map[string]any{"validate": "required"}),
				field("answer", "textarea", "Answer", map[string]any{"validate": "required"}),
			}})),
		newSet("tabs", "Tabs", "PanelsTopLeft", "Text in tabs, one at a time", label,
			field("tabs", "grid", "Tabs", map[string]any{"validate": "required", "fields": []any{
				field("title", "text", "Title", map[string]any{"validate": "required"}),
				field("text", "textarea", "Text", map[string]any{"validate": "required"}),
			}})),
		newSet("gallery", "Image gallery", "Images", "Images to page through", label,
			field("images", "assets", "Images", map[string]any{"container": "example_images", "validate": "required"})),
	} {
		if n, err := model.Query[cms.SharedSet]().WhereEq("handle", set.Handle).Count(ctx); err != nil {
			return err
		} else if n > 0 {
			continue
		}
		if err := model.Create(ctx, &set); err != nil {
			return err
		}
	}

	files := cms.AssetContainer{Handle: "example_images", Title: "Example images", Disk: gocms.From(ctx).Config().AssetDisk, Settings: db.NewJSON(cms.AssetContainerSettings{
		Root: "example-images", AllowUploads: true, AllowDownloading: true, AllowRenaming: true, AllowMoving: true, CreateFolders: true,
	})}
	collection := cms.Collection{Handle: "examples", Title: "Examples", Settings: db.NewJSON(cms.CollectionSettings{
		Template: Template.Name, DefaultPublishState: true, Routes: map[string]string{"default": "/examples/{slug}"},
	})}
	fields := cms.Blueprint{Namespace: "collections.examples", Handle: "examples", Data: db.NewJSON(map[string]any{"title": "Examples", "fields": []any{
		field("title", "text", "Title", map[string]any{"validate": "required"}),
		field("content", "bard", "Content", map[string]any{"sets": map[string]any{
			"faq":     map[string]any{"shared": true, "order": 1},
			"tabs":    map[string]any{"shared": true, "order": 2},
			"gallery": map[string]any{"shared": true, "order": 3},
		}}),
	}})}
	for _, create := range []func() error{
		func() error { return model.Create(ctx, &files) },
		func() error { return model.Create(ctx, &collection) },
		func() error { return model.Create(ctx, &fields) },
	} {
		if err := create(); err != nil {
			return err
		}
	}
	for i, title := range []string{"Morning", "Afternoon", "Evening"} {
		if _, err := assets.Upload(ctx, &files, "", []string{"morning.jpg", "afternoon.jpg", "evening.jpg"}[i], bytes.NewReader(hills(i)), "image/jpeg",
			map[string]any{"title": title, "alt": title + " over the hills"}); err != nil {
			return err
		}
	}

	uri := "/examples/ui-components"
	return model.Create(ctx, &cms.Entry{
		Site: "default", Collection: "examples", Blueprint: "examples", Slug: "ui-components", URI: &uri, Published: true, Status: "published",
		Data: db.NewJSON(map[string]any{"title": "UI-SDK components", "content": []any{
			text("paragraph", "The questions, tabs and images on this page are blocks in the text. Open the entry in the control panel to change them, or type / in the text to add another."),
			text("heading", "Questions"),
			block("faq", map[string]any{"questions": []any{
				map[string]any{"question": "Where does the text come from?", "answer": "From the entry. Each question is a row in the set’s grid field."},
				map[string]any{"question": "Where is the HTML?", "answer": "In resources/views/sets/faq.html. It prints the rows inside UI-SDK’s accordion."},
				map[string]any{"question": "Does it work with the keyboard?", "answer": "Yes. UI-SDK adds the keyboard support and what screen readers need."},
			}}),
			text("heading", "Tabs"),
			block("tabs", map[string]any{"label": "Who does what", "tabs": []any{
				map[string]any{"title": "Editors", "text": "Add tabs to any text that offers the set, and fill them in."},
				map[string]any{"title": "Developers", "text": "Decide the HTML once, in a view with the name of the set."},
			}}),
			text("heading", "Images"),
			block("gallery", map[string]any{"label": "The hills during a day", "images": []any{"morning.jpg", "afternoon.jpg", "evening.jpg"}}),
		}}),
	})
}

func field(handle, kind, label string, more map[string]any) map[string]any {
	settings := map[string]any{"type": kind, "display": label}
	for k, v := range more {
		settings[k] = v
	}
	return map[string]any{"handle": handle, "field": settings}
}

func newSet(handle, title, icon, description string, fields ...any) cms.SharedSet {
	return cms.SharedSet{Handle: handle, Data: db.NewJSON(map[string]any{"display": title, "icon": icon, "instructions": description, "fields": fields})}
}

func text(kind, words string) map[string]any {
	node := map[string]any{"type": kind, "content": []any{map[string]any{"type": "text", "text": words}}}
	if kind == "heading" {
		node["attrs"] = map[string]any{"level": 2}
	}
	return node
}

func block(set string, values map[string]any) map[string]any {
	values["type"] = set
	return map[string]any{"type": "set", "attrs": map[string]any{"id": "example_" + set, "enabled": true, "values": values}}
}

// hills draws a landscape, so that the example needs no photos.
func hills(n int) []byte {
	const w, h = 1600, 900
	skies := [][2]color.RGBA{
		{{255, 214, 170, 255}, {150, 190, 230, 255}},
		{{190, 225, 250, 255}, {60, 130, 210, 255}},
		{{250, 130, 90, 255}, {60, 40, 110, 255}},
	}
	low, high := skies[n][0], skies[n][1]
	mix := func(a, b uint8, t float64) uint8 { return uint8(float64(a) + (float64(b)-float64(a))*t) }
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	for x := range w {
		for y := range h {
			t := 1 - float64(y)/h
			c := color.RGBA{mix(low.R, high.R, t), mix(low.G, high.G, t), mix(low.B, high.B, t), 255}
			for layer := range 3 {
				l := float64(layer)
				top := 480 + 120*l + (70-15*l)*math.Sin(float64(x)/(190+60*l)+l*2+float64(n))
				if float64(y) > top {
					shade := 0.55 - 0.15*l
					c = color.RGBA{uint8(float64(high.R) * shade * 0.7), uint8(float64(high.G)*shade*0.7 + 40), uint8(float64(high.B) * shade * 0.7), 255}
				}
			}
			m.SetRGBA(x, y, c)
		}
	}
	var b bytes.Buffer
	_ = jpeg.Encode(&b, m, &jpeg.Options{Quality: 85}) // a buffer takes every write
	return b.Bytes()
}
