package models

import (
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// AssetContainerSettings mirrors Statamic's asset container YAML/JSON settings.
type AssetContainerSettings struct {
	AllowUploads     bool   `json:"allow_uploads" yaml:"allow_uploads"`
	AllowDownloading bool   `json:"allow_downloading" yaml:"allow_downloading"`
	AllowRenaming    bool   `json:"allow_renaming" yaml:"allow_renaming"`
	AllowMoving      bool   `json:"allow_moving" yaml:"allow_moving"`
	CreateFolders    bool   `json:"create_folders" yaml:"create_folders"`
	SearchIndex      string `json:"search_index,omitempty" yaml:"search_index,omitempty"`
}

// AssetContainer represents a Statamic asset container backed by a Laravel Go storage disk
// (such as "s3" or a Laravel Cloud Object Storage bucket).
type AssetContainer struct {
	model.Model

	ID        int64                           `json:"id"`
	Handle    string                          `json:"handle"`
	Title     string                          `json:"title"`
	Disk      string                          `json:"disk"`
	Settings  db.JSON[AssetContainerSettings] `json:"settings"`
	CreatedAt time.Time                       `json:"created_at"`
	UpdatedAt time.Time                       `json:"updated_at"`
}

func (AssetContainer) TableName() string { return "asset_containers" }

// AssetMeta stores Statamic-compatible metadata for an asset object stored on S3 / storage disk.
type AssetMeta struct {
	model.Model

	ID           int64                   `json:"id"`
	Container    string                  `json:"container"`
	Folder       string                  `json:"folder"`
	Basename     string                  `json:"basename"`
	Filename     string                  `json:"filename"`
	Extension    string                  `json:"extension"`
	Path         string                  `json:"path"`
	MimeType     string                  `json:"mime_type"`
	Size         int64                   `json:"size"`
	Width        *int64                  `json:"width"`
	Height       *int64                  `json:"height"`
	Duration     *float64                `json:"duration"`
	LastModified *time.Time              `json:"last_modified"`
	Data         db.JSON[map[string]any] `json:"data"`
	CreatedAt    time.Time               `json:"created_at"`
	UpdatedAt    time.Time               `json:"updated_at"`
}

func (AssetMeta) TableName() string { return "assets_meta" }

// IsImage reports whether the asset's MIME type is an image.
func (a AssetMeta) IsImage() bool {
	return strings.HasPrefix(a.MimeType, "image/")
}

// Alt returns the alt text from Data["alt"].
func (a AssetMeta) Alt() string {
	if a.Data.V != nil {
		if alt, ok := a.Data.V["alt"].(string); ok {
			return alt
		}
	}
	return ""
}

// Focus returns the focal point string from Data["focus"] (e.g. "50-50-1").
func (a AssetMeta) Focus() string {
	if a.Data.V != nil {
		if f, ok := a.Data.V["focus"].(string); ok {
			return f
		}
	}
	return ""
}
