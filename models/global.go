package models

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// GlobalSet represents a Statamic global set definition.
type GlobalSet struct {
	model.Model

	ID        int64                   `json:"id"`
	Handle    string                  `json:"handle"`
	Title     string                  `json:"title"`
	Settings  db.JSON[map[string]any] `json:"settings"`
	CreatedAt time.Time               `json:"created_at"`
	UpdatedAt time.Time               `json:"updated_at"`
}

func (GlobalSet) TableName() string { return "global_sets" }

// GlobalVariables stores localized key-value fields for a GlobalSet.
type GlobalVariables struct {
	model.Model

	ID        int64                   `json:"id"`
	Handle    string                  `json:"handle"`
	Site      string                  `json:"site"`
	Origin    *string                 `json:"origin"`
	Data      db.JSON[map[string]any] `json:"data"`
	CreatedAt time.Time               `json:"created_at"`
	UpdatedAt time.Time               `json:"updated_at"`
}

func (GlobalVariables) TableName() string { return "global_set_variables" }
