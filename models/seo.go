package models

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// SEODefaultData holds SEO configuration matching Statamic SEO Pro / standard SEO conventions.
type SEODefaultData struct {
	SiteName          string         `json:"site_name,omitempty" yaml:"site_name,omitempty"`
	TitleSeparator    string         `json:"title_separator,omitempty" yaml:"title_separator,omitempty"`
	TitleTemplate     string         `json:"title_template,omitempty" yaml:"title_template,omitempty"`
	Description       string         `json:"description,omitempty" yaml:"description,omitempty"`
	Robots            string         `json:"robots,omitempty" yaml:"robots,omitempty"`
	OGType            string         `json:"og_type,omitempty" yaml:"og_type,omitempty"`
	OGImage           string         `json:"og_image,omitempty" yaml:"og_image,omitempty"`
	TwitterCard       string         `json:"twitter_card,omitempty" yaml:"twitter_card,omitempty"`
	TwitterHandle     string         `json:"twitter_handle,omitempty" yaml:"twitter_handle,omitempty"`
	CanonicalMode     string         `json:"canonical_mode,omitempty" yaml:"canonical_mode,omitempty"` // "current" or custom URL
	SitemapEnabled    *bool          `json:"sitemap_enabled,omitempty" yaml:"sitemap_enabled,omitempty"`
	SitemapPriority   string         `json:"sitemap_priority,omitempty" yaml:"sitemap_priority,omitempty"`
	SitemapChangeFreq string         `json:"sitemap_changefreq,omitempty" yaml:"sitemap_changefreq,omitempty"`
	RobotsTxt         string         `json:"robots_txt,omitempty" yaml:"robots_txt,omitempty"`
	JSONLD            map[string]any `json:"json_ld,omitempty" yaml:"json_ld,omitempty"`
}

// SEODefault stores site-level or section-level SEO defaults (e.g., handle "site", "collections::blog").
type SEODefault struct {
	model.Model

	ID        int64                   `json:"id"`
	Handle    string                  `json:"handle"`
	Site      string                  `json:"site"`
	Data      db.JSON[SEODefaultData] `json:"data"`
	CreatedAt time.Time               `json:"created_at"`
	UpdatedAt time.Time               `json:"updated_at"`
}

func (SEODefault) TableName() string { return "cms_seo_defaults" }

// Redirect represents an HTTP redirect rule stored in cms_redirects.
type Redirect struct {
	model.Model

	ID          string     `json:"id" db:",uuid"`
	Source      string     `json:"source"`
	Destination string     `json:"destination"`
	Type        int64      `json:"type"`       // 301, 302, 307, 308, 410
	MatchType   string     `json:"match_type"` // "exact", "wildcard", "regex"
	Site        *string    `json:"site"`
	Enabled     bool       `json:"enabled"`
	Hits        int64      `json:"hits"`
	LastHitAt   *time.Time `json:"last_hit_at"`
	Description *string    `json:"description"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

func (Redirect) TableName() string { return "cms_redirects" }
