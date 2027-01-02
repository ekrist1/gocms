package assets

import (
	"context"
	"errors"
	"fmt"
	_ "image/gif"
	"io"
	"mime"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/model"
	"go.laravel.com/storage"
	"go.laravel.com/urls"

	"github.com/ekrist1/gocms/images"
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

// IsPublic reports whether an asset has an address of its own that anyone can open.
func IsPublic(ctx context.Context, container *models.AssetContainer, assetPath string) bool {
	if container != nil && container.Protected() {
		return false
	}
	link, err := DiskFor(ctx, container).URL(ctx, ObjectKey(container, assetPath))
	return err == nil && link != ""
}

// URLFor returns a public URL for asset when supported by the disk, or a 1-hour
// signed temporary URL for private S3 / Laravel Cloud Object Storage buckets.
// Files in a protected container get an address that asks its access rule.
func URLFor(ctx context.Context, container *models.AssetContainer, assetPath string) string {
	disk := DiskFor(ctx, container)
	cleanPath := sanitizePath(assetPath)
	if cleanPath == "" {
		return ""
	}
	if container != nil && container.Protected() {
		return urls.To(ctx, filePath(container, cleanPath))
	}
	cleanPath = ObjectKey(container, cleanPath)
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
	if err := checkFilename(cleanPath); err != nil {
		return storage.SignedRequest{}, err
	}
	if err := checkReserved(ctx, container, cleanPath); err != nil {
		return storage.SignedRequest{}, err
	}
	cleanPath = ObjectKey(container, cleanPath)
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

	if err := checkFilename(safeName); err != nil {
		return nil, err
	}
	if err := checkReserved(ctx, container, assetPath); err != nil {
		return nil, err
	}

	raw, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("assets: read upload: %w", err)
	}

	if strings.EqualFold(path.Ext(safeName), ".svg") {
		if err := checkSVG(raw); err != nil {
			return nil, err
		}
		contentType = "image/svg+xml"
	}

	disk := DiskFor(ctx, container)
	if err := disk.Put(ctx, ObjectKey(container, assetPath), raw); err != nil {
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
		if iw, ih, ok := images.Size(raw); ok {
			w, h := int64(iw), int64(ih)
			width, height = &w, &h
		}
	}

	now := time.Now().UTC().Truncate(time.Microsecond) // as precise as databases keep it
	if meta == nil {
		meta = map[string]any{}
	}

	var record models.AssetMeta
	replaced := false
	err = db.Transaction(ctx, func(tx context.Context) error {
		existing, err := model.Query[models.AssetMeta]().
			WhereEq("container", container.Handle).
			WhereEq("path", assetPath).
			First(tx)

		replaced = err == nil
		if replaced {
			if existing.Data.V != nil {
				for k, v := range existing.Data.V {
					if _, exists := meta[k]; !exists {
						meta[k] = v
					}
				}
			}
			err = model.Update(tx, &existing, db.Values{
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
				return err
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
			if err := model.Create(tx, &record); err != nil {
				return err
			}
		}
		return event.Dispatch(tx, models.AssetUploaded{Asset: record, Replaced: replaced})
	})
	if err != nil {
		return nil, err
	}

	if replaced {
		clearImages(ctx, disk, record.ID)
	}

	return &AssetView{
		AssetMeta: record,
		URL:       OpenURL(ctx, container, record.Path),
	}, nil
}

// Delete removes the asset from the storage disk and deletes its metadata row.
func Delete(ctx context.Context, container *models.AssetContainer, assetPath string) error {
	cleanPath := sanitizePath(assetPath)
	disk := DiskFor(ctx, container)
	if err := disk.Delete(ctx, ObjectKey(container, cleanPath)); err != nil {
		return err
	}
	var ids []int64
	err := db.Transaction(ctx, func(tx context.Context) error {
		items, err := model.Query[models.AssetMeta]().WhereEq("container", container.Handle).WhereEq("path", cleanPath).Get(tx)
		if err != nil {
			return err
		}
		for i := range items {
			if err := model.Delete(tx, &items[i]); err != nil {
				return err
			}
			if err := event.Dispatch(tx, models.AssetDeleted{Asset: items[i]}); err != nil {
				return err
			}
			ids = append(ids, items[i].ID)
		}
		return nil
	})
	if err == nil {
		clearImages(ctx, disk, ids...)
	}
	return err
}

// SyncContainer scans every file on the container's storage disk (S3 / Laravel Cloud / local)
// and ensures assets_meta has up-to-date metadata records.
func SyncContainer(ctx context.Context, container *models.AssetContainer) (int, error) {
	disk := DiskFor(ctx, container)
	synced := 0
	root := containerRoot(container)
	reserved, err := reservedRoots(ctx, container)
	if err != nil {
		return 0, err
	}
	for filePath, err := range disk.AllFiles(ctx, root) {
		if err != nil {
			return synced, err
		}
		// Containers can share a disk. Leave files that belong to a nested container alone.
		if slices.ContainsFunc(reserved, func(r string) bool { return within(filePath, r) }) {
			continue
		}
		if within(sanitizePath(filePath), InternalFolder) {
			continue
		}
		stat, err := disk.Stat(ctx, filePath)
		if err != nil {
			continue
		}
		cleanPath := sanitizePath(strings.TrimPrefix(sanitizePath(filePath), root))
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
