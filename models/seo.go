package models

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// SEODefaultData holds SEO configuration matching Statamic SEO Pro / standard SEO conventions.
type SEODefaultData struct {
	Title              string         `json:"title,omitempty" yaml:"title,omitempty"`
	TitleField         string         `json:"title_field,omitempty" yaml:"title_field,omitempty"`
	DescriptionField   string         `json:"description_field,omitempty" yaml:"description_field,omitempty"`
	ImageField         string         `json:"image_field,omitempty" yaml:"image_field,omitempty"`
	OGTitle            string         `json:"og_title,omitempty" yaml:"og_title,omitempty"`
	OGDescription      string         `json:"og_description,omitempty" yaml:"og_description,omitempty"`
	OGImageAlt         string         `json:"og_image_alt,omitempty" yaml:"og_image_alt,omitempty"`
	TwitterTitle       string         `json:"twitter_title,omitempty" yaml:"twitter_title,omitempty"`
	TwitterDescription string         `json:"twitter_description,omitempty" yaml:"twitter_description,omitempty"`
	TwitterImage       string         `json:"twitter_image,omitempty" yaml:"twitter_image,omitempty"`
	GoogleVerification string         `json:"google_verification,omitempty" yaml:"google_verification,omitempty"`
	BingVerification   string         `json:"bing_verification,omitempty" yaml:"bing_verification,omitempty"`
	YandexVerification string         `json:"yandex_verification,omitempty" yaml:"yandex_verification,omitempty"`
	HumansTxt          string         `json:"humans_txt,omitempty" yaml:"humans_txt,omitempty"`
	TrailingSlash      string         `json:"trailing_slash,omitempty" yaml:"trailing_slash,omitempty"`
	IdentityType       string         `json:"identity_type,omitempty" yaml:"identity_type,omitempty"`
	IdentityName       string         `json:"identity_name,omitempty" yaml:"identity_name,omitempty"`
	IdentityLogo       string         `json:"identity_logo,omitempty" yaml:"identity_logo,omitempty"`
	Breadcrumbs        bool           `json:"breadcrumbs,omitempty" yaml:"breadcrumbs,omitempty"`
	AutoRedirects      bool           `json:"auto_redirects,omitempty" yaml:"auto_redirects,omitempty"`
	Track404           bool           `json:"track404,omitempty" yaml:"track404,omitempty"`
	SiteName           string         `json:"site_name,omitempty" yaml:"site_name,omitempty"`
	TitleSeparator     string         `json:"title_separator,omitempty" yaml:"title_separator,omitempty"`
	TitleTemplate      string         `json:"title_template,omitempty" yaml:"title_template,omitempty"`
	Description        string         `json:"description,omitempty" yaml:"description,omitempty"`
	Robots             string         `json:"robots,omitempty" yaml:"robots,omitempty"`
	OGType             string         `json:"og_type,omitempty" yaml:"og_type,omitempty"`
	OGImage            string         `json:"og_image,omitempty" yaml:"og_image,omitempty"`
	TwitterCard        string         `json:"twitter_card,omitempty" yaml:"twitter_card,omitempty"`
	TwitterHandle      string         `json:"twitter_handle,omitempty" yaml:"twitter_handle,omitempty"`
	CanonicalMode      string         `json:"canonical_mode,omitempty" yaml:"canonical_mode,omitempty"` // "current" or custom URL
	SitemapEnabled     *bool          `json:"sitemap_enabled,omitempty" yaml:"sitemap_enabled,omitempty"`
	SitemapPriority    string         `json:"sitemap_priority,omitempty" yaml:"sitemap_priority,omitempty"`
	SitemapChangeFreq  string         `json:"sitemap_changefreq,omitempty" yaml:"sitemap_changefreq,omitempty"`
	RobotsTxt          string         `json:"robots_txt,omitempty" yaml:"robots_txt,omitempty"`
	JSONLD             map[string]any `json:"json_ld,omitempty" yaml:"json_ld,omitempty"`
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
	EntryID     *string    `json:"entry_id,omitempty"`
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
