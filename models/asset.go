package models

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// AssetContainerSettings mirrors Statamic's asset container YAML/JSON settings.
type AssetContainerSettings struct {
	AllowUploads     bool `json:"allow_uploads" yaml:"allow_uploads"`
	AllowDownloading bool `json:"allow_downloading" yaml:"allow_downloading"`
	AllowRenaming    bool `json:"allow_renaming" yaml:"allow_renaming"`
	AllowMoving      bool `json:"allow_moving" yaml:"allow_moving"`
	CreateFolders    bool `json:"create_folders" yaml:"create_folders"`
	// Root is the folder on the disk that holds this container's files. Give each
	// container its own root when several share a disk. Asset paths are relative to it.
	Root string `json:"root,omitempty" yaml:"root,omitempty"`
	// Access names the access rules and groups that may open the files, separated
	// by commas, or is "" for everyone who has the address.
	Access      string `json:"access,omitempty" yaml:"access,omitempty"`
	SearchIndex string `json:"search_index,omitempty" yaml:"search_index,omitempty"`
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

// Protected reports whether an access rule decides who may open the files.
func (c AssetContainer) Protected() bool {
	return c.Settings.V.Access != "" && c.Settings.V.Access != Public
}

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

// AssetFolder records a folder created in the control panel. Object storage has
// no directories, so an empty folder exists only as this row. Folders that hold
// assets are also derived from AssetMeta.Folder.
type AssetFolder struct {
	model.Model

	ID        int64
	Container string
	Path      string
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (AssetFolder) TableName() string { return "asset_folders" }

// Title returns the title from Data["title"].
func (a AssetMeta) Title() string {
	title, _ := a.Data.V["title"].(string)
	return title
}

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

// FocusPoint returns how far across and down the focal point is, from 0 to 1.
func (a AssetMeta) FocusPoint() (x, y float64) {
	parts := strings.Split(a.Focus(), "-")
	if len(parts) < 2 {
		return 0.5, 0.5
	}
	x, errX := strconv.ParseFloat(parts[0], 64)
	y, errY := strconv.ParseFloat(parts[1], 64)
	if errX != nil || errY != nil {
		return 0.5, 0.5
	}
	return min(100, max(0, x)) / 100, min(100, max(0, y)) / 100
}

// FocusCSS returns the focal point as a CSS object-position value, such as "50% 25%".
func (a AssetMeta) FocusCSS() string {
	x, y := a.FocusPoint()
	return fmt.Sprintf("%.4g%% %.4g%%", x*100, y*100)
}
