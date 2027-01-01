package models

import (
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// TaxonomySettings mirrors Statamic's taxonomy YAML/JSON settings.
type TaxonomySettings struct {
	Collections  []string          `json:"collections,omitempty" yaml:"collections,omitempty"`
	Sites        []string          `json:"sites,omitempty" yaml:"sites,omitempty"`
	Routes       map[string]string `json:"routes,omitempty" yaml:"routes,omitempty"`
	Template     string            `json:"template,omitempty" yaml:"template,omitempty"`
	TermTemplate string            `json:"term_template,omitempty" yaml:"term_template,omitempty"`
	Layout       string            `json:"layout,omitempty" yaml:"layout,omitempty"`
}

// Taxonomy represents a Statamic taxonomy stored in the taxonomies table.
type Taxonomy struct {
	model.Model

	ID        int64                     `json:"id"`
	Handle    string                    `json:"handle"`
	Title     string                    `json:"title"`
	Settings  db.JSON[TaxonomySettings] `json:"settings"`
	CreatedAt time.Time                 `json:"created_at"`
	UpdatedAt time.Time                 `json:"updated_at"`
}

func (Taxonomy) TableName() string { return "taxonomies" }

// Term represents a Statamic taxonomy term stored in taxonomy_terms.
type Term struct {
	model.Model

	ID        string                  `json:"id" db:",uuid"`
	Site      string                  `json:"site"`
	Slug      string                  `json:"slug"`
	URI       *string                 `json:"uri"`
	Taxonomy  string                  `json:"taxonomy"`
	Blueprint string                  `json:"blueprint"`
	Data      db.JSON[map[string]any] `json:"data"`
	CreatedAt time.Time               `json:"created_at"`
	UpdatedAt time.Time               `json:"updated_at"`
}

func (Term) TableName() string { return "taxonomy_terms" }

// Title returns the term's title from Data["title"], falling back to Slug.
func (t Term) Title() string {
	if t.Data.V != nil {
		if title, ok := t.Data.V["title"].(string); ok && title != "" {
			return title
		}
	}
	return t.Slug
}

// ComputeURI computes the term's URI (e.g. "/tags/golang").
func (t Term) ComputeURI(tax *Taxonomy) *string {
	pattern := "/" + t.Taxonomy + "/{slug}"
	if tax != nil && tax.Settings.V.Routes != nil {
		if r, ok := tax.Settings.V.Routes[t.Site]; ok && r != "" {
			pattern = r
		} else if r, ok := tax.Settings.V.Routes["default"]; ok && r != "" {
			pattern = r
		}
	}
	uri := strings.ReplaceAll(pattern, "{slug}", t.Slug)
	uri = strings.ReplaceAll(uri, "{{ slug }}", t.Slug)
	uri = strings.ReplaceAll(uri, "{taxonomy}", t.Taxonomy)
	if !strings.HasPrefix(uri, "/") {
		uri = "/" + uri
	}
	if len(uri) > 1 {
		uri = strings.TrimRight(uri, "/")
	}
	return &uri
}
