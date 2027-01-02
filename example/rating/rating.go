// Package rating is an example of a field type for GoCMS: a number of stars.
package rating

import (
	"context"
	"embed"
	"fmt"
	"io/fs"

	laravel "go.laravel.com"

	"github.com/ekrist1/gocms/field"
)

//go:embed public
var public embed.FS

// Stars is what templates get from a rating field.
type Stars struct {
	Given int
	Of    int
}

// Rating is the package. Install it in laravel.Options.Packages.
type Rating struct{}

func New() Rating { return Rating{} }

func (Rating) Register(app *laravel.Registrar) error {
	files, err := fs.Sub(public, "public")
	if err != nil {
		return err
	}
	app.Assets("rating", files)

	field.For(app).Add(field.Type{
		Handle:      "rating",
		Label:       "Star rating",
		Icon:        "Star",
		Description: "A number of stars",
		Element:     "rating-field",
		Script:      field.Asset{Namespace: "rating", File: "rating.js"},
		Settings: []field.Setting{
			{Handle: "stars", Label: "Number of stars", Type: "integer", Default: 5},
		},
		Check:     check,
		Value:     value,
		Serialize: value,
		Preview:   func(f field.Field, v any) string { return fmt.Sprintf("%v/%d stars", v, f.Int("stars")) },
		Index:     func(_ field.Field, v any) string { return fmt.Sprintf("%v stars", v) },
	})
	return nil
}

func check(_ context.Context, f field.Field, v any) (any, error) {
	n, ok := v.(float64)
	if !ok || n != float64(int(n)) || n < 1 || int(n) > f.Int("stars") {
		return nil, field.Invalid("Choose a number of stars.")
	}
	return n, nil
}

func value(_ context.Context, f field.Field, v any) (any, error) {
	n, _ := v.(float64)
	return Stars{Given: int(n), Of: f.Int("stars")}, nil
}
