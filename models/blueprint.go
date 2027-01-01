package models

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// Blueprint stores a Statamic blueprint definition in the database.
// Namespace follows Statamic's convention (e.g., "collections.blog", "taxonomies.tags",
// "globals", "assets.images", "user").
type Blueprint struct {
	model.Model

	ID        int64                   `json:"id"`
	Namespace string                  `json:"namespace"`
	Handle    string                  `json:"handle"`
	Data      db.JSON[map[string]any] `json:"data"`
	CreatedAt time.Time               `json:"created_at"`
	UpdatedAt time.Time               `json:"updated_at"`
}

func (Blueprint) TableName() string { return "blueprints" }

// Title returns the blueprint display title from Data["title"], falling back to Handle.
func (b Blueprint) Title() string {
	if b.Data.V != nil {
		if t, ok := b.Data.V["title"].(string); ok && t != "" {
			return t
		}
	}
	return b.Handle
}

// Fieldset stores a reusable Statamic fieldset definition in the database.
type Fieldset struct {
	model.Model

	ID        int64                   `json:"id"`
	Handle    string                  `json:"handle"`
	Data      db.JSON[map[string]any] `json:"data"`
	CreatedAt time.Time               `json:"created_at"`
	UpdatedAt time.Time               `json:"updated_at"`
}

func (Fieldset) TableName() string { return "fieldsets" }

// Title returns the fieldset title from Data["title"], falling back to Handle.
func (f Fieldset) Title() string {
	if f.Data.V != nil {
		if t, ok := f.Data.V["title"].(string); ok && t != "" {
			return t
		}
	}
	return f.Handle
}

// SharedSet is a set for rich text and blocks that any blueprint can use. Its
// data has the set's display, icon, instructions and fields.
type SharedSet struct {
	model.Model

	ID        int64                   `json:"id"`
	Handle    string                  `json:"handle"`
	Data      db.JSON[map[string]any] `json:"data"`
	CreatedAt time.Time               `json:"created_at"`
	UpdatedAt time.Time               `json:"updated_at"`
}

func (SharedSet) TableName() string { return "shared_sets" }

// Title returns the name of the set, or its handle.
func (s SharedSet) Title() string {
	if name, ok := s.Data.V["display"].(string); ok && name != "" {
		return name
	}
	return s.Handle
}
