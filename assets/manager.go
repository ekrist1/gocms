package assets

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"mime"
	"path"
	"path/filepath"
	"strings"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/storage"

	"github.com/ekrist1/gocms/models"
)

// AssetView wraps AssetMeta with its resolved public or temporary URL.
type AssetView struct {
	models.AssetMeta
	URL string `json:"url"`
}

// DiskFor returns the Laravel Go storage.Disk configured for an asset container,
// falling back to the application's default disk if the container's disk is unset.
func DiskFor(ctx context.Context, container *models.AssetContainer) *storage.Disk {
	base := storage.From(ctx)
	if container == nil || container.Disk == "" {
		return base
	}
	cfg := config.From(ctx)
	if _, ok := cfg.Filesystems.Disks[container.Disk]; ok {
		return base.Disk(container.Disk)
	}
	return base
}

// URLFor returns a public URL for asset when supported by the disk, or a 1-hour
// signed temporary URL for private S3 / Laravel Cloud Object Storage buckets.
func URLFor(ctx context.Context, container *models.AssetContainer, assetPath string) string {
	disk := DiskFor(ctx, container)
	cleanPath := strings.TrimPrefix(path.Clean("/"+assetPath), "/")
	if cleanPath == "" {
		return ""
	}
	if link, err := disk.URL(ctx, cleanPath); err == nil && link != "" {
		return link
	}
	if link, err := disk.TemporaryURL(ctx, cleanPath, time.Hour); err == nil && link != "" {
		return link
	}
	return ""
}

// PresignUpload generates a signed PUT URL for direct browser-to-S3 / Laravel Cloud uploads.
func PresignUpload(ctx context.Context, container *models.AssetContainer, assetPath, contentType string, lifetime time.Duration) (storage.SignedRequest, error) {
	if lifetime <= 0 {
		lifetime = 15 * time.Minute
	}
	disk := DiskFor(ctx, container)
	cleanPath := sanitizePath(assetPath)
	if cleanPath == "" {
		return storage.SignedRequest{}, errors.New("assets: path is required")
	}
	if contentType != "" {
		return disk.TemporaryUploadURLWithType(ctx, cleanPath, lifetime, contentType)
	}
	return disk.TemporaryUploadURL(ctx, cleanPath, lifetime)
}

// Upload stores a file stream into the container's storage disk (S3, Laravel Cloud,
// or local/public disk) and records its Statamic-compatible metadata in assets_meta.
func Upload(ctx context.Context, container *models.AssetContainer, folder, filename string, r io.Reader, contentType string, meta map[string]any) (*AssetView, error) {
	if container == nil {
		return nil, errors.New("assets: container is nil")
	}
	safeName := sanitizeFilename(filename)
	if safeName == "" {
		return nil, errors.New("assets: invalid filename")
	}
	cleanFolder := strings.Trim(sanitizePath(folder), "/")
	assetPath := safeName
	if cleanFolder != "" {
		assetPath = cleanFolder + "/" + safeName
	}

	raw, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("assets: read upload: %w", err)
	}

	disk := DiskFor(ctx, container)
	if err := disk.Put(ctx, assetPath, raw); err != nil {
		return nil, fmt.Errorf("assets: store on disk %q: %w", container.Disk, err)
	}

	ext := strings.TrimPrefix(strings.ToLower(path.Ext(safeName)), ".")
	base := path.Base(assetPath)
	stem := strings.TrimSuffix(base, path.Ext(base))
	if contentType == "" {
		contentType = mime.TypeByExtension("." + ext)
		if contentType == "" {
			contentType = "application/octet-stream"
		}
	}

	var width, height *int64
	if strings.HasPrefix(contentType, "image/") {
		if cfg, _, err := image.DecodeConfig(bytes.NewReader(raw)); err == nil {
			w, h := int64(cfg.Width), int64(cfg.Height)
			width, height = &w, &h
		}
	}

	now := time.Now().UTC()
	if meta == nil {
		meta = map[string]any{}
	}

	existing, err := model.Query[models.AssetMeta]().
		WhereEq("container", container.Handle).
		WhereEq("path", assetPath).
		First(ctx)

	var record models.AssetMeta
	if err == nil {
		if existing.Data.V != nil {
			for k, v := range existing.Data.V {
				if _, exists := meta[k]; !exists {
					meta[k] = v
				}
			}
		}
		err = model.Update(ctx, &existing, db.Values{
			"folder":        cleanFolder,
			"basename":      base,
			"filename":      stem,
			"extension":     ext,
			"mime_type":     contentType,
			"size":          int64(len(raw)),
			"width":         width,
			"height":        height,
			"last_modified": &now,
			"data":          db.NewJSON(meta),
		})
		if err != nil {
			return nil, err
		}
		record = existing
	} else {
		record = models.AssetMeta{
			Container:    container.Handle,
			Folder:       cleanFolder,
			Basename:     base,
			Filename:     stem,
			Extension:    ext,
			Path:         assetPath,
			MimeType:     contentType,
			Size:         int64(len(raw)),
			Width:        width,
			Height:       height,
			LastModified: &now,
			Data:         db.NewJSON(meta),
		}
		if err := model.Create(ctx, &record); err != nil {
			return nil, err
		}
	}

	return &AssetView{
		AssetMeta: record,
		URL:       URLFor(ctx, container, record.Path),
	}, nil
}

// Delete removes the asset from the storage disk and deletes its metadata row.
func Delete(ctx context.Context, container *models.AssetContainer, assetPath string) error {
	cleanPath := sanitizePath(assetPath)
	disk := DiskFor(ctx, container)
	if err := disk.Delete(ctx, cleanPath); err != nil {
		return err
	}
	_, err := model.Query[models.AssetMeta]().
		WhereEq("container", container.Handle).
		WhereEq("path", cleanPath).
		Delete(ctx)
	return err
}

// SyncContainer scans every file on the container's storage disk (S3 / Laravel Cloud / local)
// and ensures assets_meta has up-to-date metadata records.
func SyncContainer(ctx context.Context, container *models.AssetContainer) (int, error) {
	disk := DiskFor(ctx, container)
	synced := 0
	for filePath, err := range disk.AllFiles(ctx, "") {
		if err != nil {
			return synced, err
		}
		stat, err := disk.Stat(ctx, filePath)
		if err != nil {
			continue
		}
		cleanPath := sanitizePath(filePath)
		dir := path.Dir(cleanPath)
		if dir == "." {
			dir = ""
		}
		base := path.Base(cleanPath)
		ext := strings.TrimPrefix(strings.ToLower(path.Ext(base)), ".")
		stem := strings.TrimSuffix(base, path.Ext(base))
		mimeType := stat.ContentType
		if mimeType == "" {
			mimeType = mime.TypeByExtension("." + ext)
			if mimeType == "" {
				mimeType = "application/octet-stream"
			}
		}
		lastMod := stat.LastModified

		existing, findErr := model.Query[models.AssetMeta]().
			WhereEq("container", container.Handle).
			WhereEq("path", cleanPath).
			First(ctx)
		if findErr == nil {
			_ = model.Update(ctx, &existing, db.Values{
				"folder":        dir,
				"basename":      base,
				"filename":      stem,
				"extension":     ext,
				"mime_type":     mimeType,
				"size":          stat.Size,
				"last_modified": &lastMod,
			})
		} else {
			rec := models.AssetMeta{
				Container:    container.Handle,
				Folder:       dir,
				Basename:     base,
				Filename:     stem,
				Extension:    ext,
				Path:         cleanPath,
				MimeType:     mimeType,
				Size:         stat.Size,
				LastModified: &lastMod,
				Data:         db.NewJSON(map[string]any{}),
			}
			if err := model.Create(ctx, &rec); err != nil {
				return synced, err
			}
		}
		synced++
	}
	return synced, nil
}

func sanitizePath(p string) string {
	p = strings.ReplaceAll(p, "\\", "/")
	p = path.Clean("/" + p)
	return strings.TrimPrefix(p, "/")
}

func sanitizeFilename(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." {
		return ""
	}
	return strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' || r == 0 {
			return '-'
		}
		return r
	}, name)
}
