package assets

import (
	"context"
	"net/url"
	"strings"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/model"
	"go.laravel.com/urls"

	"github.com/ekrist1/gocms/models"
)

// FilePath is where GoCMS serves the files of protected containers.
const FilePath = "/cms-files"

// ErrPublicDisk is given for a container that is protected on a disk that isn't.
const ErrPublicDisk Error = "Anyone can open the files on this disk, so an access rule can't protect them. Use a container on a private disk."

// Privacy says what is known about who can open the files on a disk.
type Privacy string

const (
	PrivateDisk Privacy = "private"
	PublicDisk  Privacy = "public"
	// UnknownDisk is an S3 bucket, whose own policy decides.
	UnknownDisk Privacy = "unknown"
)

// PrivacyOf looks at how a disk is configured.
func PrivacyOf(ctx context.Context, disk string) Privacy {
	files := config.From(ctx).Filesystems
	if _, ok := files.Disks[disk]; !ok {
		disk = files.Default
	}
	switch d := files.Disks[disk].(type) {
	case config.LocalDisk:
		if d.Public {
			return PublicDisk
		}
		return PrivateDisk
	case config.CloudDisk:
		if d.URL != "" {
			return PublicDisk
		}
		return PrivateDisk
	case config.ReadThroughDisk:
		if d.Primary == disk || d.Fallback == disk {
			return UnknownDisk
		}
		primary, fallback := PrivacyOf(ctx, d.Primary), PrivacyOf(ctx, d.Fallback)
		if primary == PublicDisk || fallback == PublicDisk {
			return PublicDisk
		}
		if primary == PrivateDisk && fallback == PrivateDisk {
			return PrivateDisk
		}
	}
	return UnknownDisk
}

// CheckAccess refuses a container whose access rule could be passed by.
func CheckAccess(ctx context.Context, c *models.AssetContainer) error {
	if c.Protected() && PrivacyOf(ctx, c.Disk) == PublicDisk {
		return ErrPublicDisk
	}
	return nil
}

func filePath(c *models.AssetContainer, cleanPath string) string {
	parts := strings.Split(cleanPath, "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	return FilePath + "/" + url.PathEscape(c.Handle) + "/" + strings.Join(parts, "/")
}

// OpenURL returns an address for someone who may see the file, such as an
// editor. For a protected container it works for one to two hours without
// asking the access rule, so never print it on a page for visitors. Other
// containers have the address of [URLFor].
func OpenURL(ctx context.Context, c *models.AssetContainer, assetPath string) string {
	cleanPath := sanitizePath(assetPath)
	if c == nil || !c.Protected() || cleanPath == "" {
		return URLFor(ctx, c, assetPath)
	}
	// On the hour, so that pages give the same address for a while.
	link, err := urls.TemporarySignedURLUntil(ctx, filePath(c, cleanPath), time.Now().Truncate(time.Hour).Add(2*time.Hour), nil)
	if err != nil {
		return ""
	}
	return link
}

// OpenRef is [OpenURL] for a "container::path" reference.
func OpenRef(ctx context.Context, ref string) string { return resolveRef(ctx, ref, OpenURL) }

// ResolveRef returns the URL of a "container::path" reference. It returns other
// values, such as web addresses, unchanged.
func ResolveRef(ctx context.Context, ref string) string { return resolveRef(ctx, ref, URLFor) }

func resolveRef(ctx context.Context, ref string, address func(context.Context, *models.AssetContainer, string) string) string {
	container, assetPath, ok := SplitRef(ref)
	if !ok {
		return ref
	}
	c, err := model.Query[models.AssetContainer]().WhereEq("handle", container).First(ctx)
	if err != nil {
		return ""
	}
	return address(ctx, &c, assetPath)
}
