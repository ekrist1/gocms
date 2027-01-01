package assets

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/model"

	"github.com/ekrist1/gocms/models"
)

// Error is a problem that the person managing assets can fix. Its text is safe to show.
type Error string

func (e Error) Error() string { return string(e) }

const (
	ErrExists        Error = "An asset or folder with that name already exists here."
	ErrInvalidName   Error = "Enter a name without slashes or leading dots."
	ErrFolderCycle   Error = "A folder can't be moved into itself."
	ErrFolderMissing Error = "That folder no longer exists."
	ErrReserved      Error = "That folder belongs to another asset container on the same disk."
	ErrFileType      Error = "Web pages can't be uploaded, because they could run scripts on your site."
	ErrUnsafeSVG     Error = "This SVG contains scripts or event handlers. Remove them and try again."
)

// InternalFolder holds files that GoCMS makes itself, at the top of each disk.
const InternalFolder = ".gocms"

func containerRoot(c *models.AssetContainer) string {
	if c == nil {
		return ""
	}
	return sanitizePath(c.Settings.V.Root)
}

// ObjectKey turns a container-relative asset path into its path on the disk.
func ObjectKey(c *models.AssetContainer, assetPath string) string {
	return join(containerRoot(c), sanitizePath(assetPath))
}

func join(folder, name string) string {
	return strings.Trim(folder+"/"+name, "/")
}

// within reports whether p is folder or something inside it.
func within(p, folder string) bool {
	return folder == "" || p == folder || strings.HasPrefix(p, folder+"/")
}

// reservedRoots lists the roots of other containers nested inside c's own root.
func reservedRoots(ctx context.Context, c *models.AssetContainer) ([]string, error) {
	others, err := model.Query[models.AssetContainer]().WhereNe("handle", c.Handle).WhereEq("disk", c.Disk).Get(ctx)
	if err != nil {
		return nil, err
	}
	var roots []string
	for i := range others {
		if root := containerRoot(&others[i]); root != "" && root != containerRoot(c) && within(root, containerRoot(c)) {
			roots = append(roots, root)
		}
	}
	return roots, nil
}

func checkReserved(ctx context.Context, c *models.AssetContainer, p string) error {
	roots, err := reservedRoots(ctx, c)
	if err != nil {
		return err
	}
	key := ObjectKey(c, p)
	if within(key, InternalFolder) {
		return ErrInvalidName
	}
	if slices.ContainsFunc(roots, func(root string) bool { return within(key, root) }) {
		return ErrReserved
	}
	return nil
}

// CheckContainer verifies that c can't claim files that belong to another container.
// Call it before creating a container or changing its disk or root.
func CheckContainer(ctx context.Context, c *models.AssetContainer) error {
	others, err := model.Query[models.AssetContainer]().WhereNe("handle", c.Handle).WhereEq("disk", c.Disk).Get(ctx)
	if err != nil {
		return err
	}
	root := containerRoot(c)
	for i := range others {
		other := containerRoot(&others[i])
		if root == other {
			return Error(fmt.Sprintf("The container “%s” already uses this location on the disk. Choose another folder.", others[i].Title))
		}
		if !within(root, other) {
			continue
		}
		folders, err := Folders(ctx, &others[i])
		if err != nil {
			return err
		}
		if slices.Contains(folders, sanitizePath(strings.TrimPrefix(root, other))) {
			return Error(fmt.Sprintf("The container “%s” already has files in this folder. Choose another folder.", others[i].Title))
		}
	}
	return nil
}

var unsafeSVG = regexp.MustCompile(`(?i)<\s*(script|foreignObject|iframe|embed|object)\b|[\s"'/]on[a-z]+\s*=|javascript:|<!ENTITY`)

// checkSVG rejects the common ways to hide a script in an SVG. It is a safety net,
// not a sanitizer: only give the "upload assets" permission to people you trust.
func checkSVG(raw []byte) error {
	if unsafeSVG.Match(bytes.ToValidUTF8(raw, nil)) {
		return ErrUnsafeSVG
	}
	return nil
}

func checkFilename(name string) error {
	switch strings.ToLower(strings.TrimRight(path.Ext(name), ". ")) {
	case ".html", ".htm", ".xhtml", ".xht", ".shtml", ".mhtml", ".xml", ".xsl", ".xslt":
		return ErrFileType
	}
	return nil
}

func cleanName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 150 || strings.HasPrefix(name, ".") || strings.ContainsAny(name, "/\\") ||
		strings.ContainsFunc(name, func(r rune) bool { return r < ' ' || r == 0x7f }) || strings.Contains(name, "::") {
		return "", ErrInvalidName
	}
	return name, nil
}

// Folders lists every folder in a container, including ones that only hold other folders.
func Folders(ctx context.Context, c *models.AssetContainer) ([]string, error) {
	used, err := model.Query[models.AssetMeta]().WhereEq("container", c.Handle).Distinct().Pluck[string](ctx, "folder")
	if err != nil {
		return nil, err
	}
	created, err := model.Query[models.AssetFolder]().WhereEq("container", c.Handle).Pluck[string](ctx, "path")
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, folder := range append(used, created...) {
		for folder != "" && folder != "." {
			seen[folder] = true
			folder = path.Dir(folder)
		}
	}
	folders := make([]string, 0, len(seen))
	for folder := range seen {
		folders = append(folders, folder)
	}
	slices.SortFunc(folders, func(a, b string) int {
		return cmp.Or(strings.Compare(strings.ToLower(a), strings.ToLower(b)), strings.Compare(a, b))
	})
	return folders, nil
}

// CreateFolder adds an empty folder and returns its path.
func CreateFolder(ctx context.Context, c *models.AssetContainer, parent, name string) (string, error) {
	name, err := cleanName(name)
	if err != nil {
		return "", err
	}
	folder := join(sanitizePath(parent), name)
	folders, err := Folders(ctx, c)
	if err != nil {
		return "", err
	}
	if parent = sanitizePath(parent); parent != "" && !slices.Contains(folders, parent) {
		return "", ErrFolderMissing
	}
	if slices.Contains(folders, folder) {
		return "", ErrExists
	}
	if taken, err := exists(ctx, c, folder); err != nil {
		return "", err
	} else if taken {
		return "", ErrExists
	}
	if err := checkReserved(ctx, c, folder); err != nil {
		return "", err
	}
	row := models.AssetFolder{Container: c.Handle, Path: folder}
	return folder, model.Create(ctx, &row)
}

// exists reports whether p is taken in the database or by an unsynced file on the disk.
func exists(ctx context.Context, c *models.AssetContainer, p string) (bool, error) {
	n, err := model.Query[models.AssetMeta]().WhereEq("container", c.Handle).WhereEq("path", p).Count(ctx)
	if err != nil || n > 0 {
		return n > 0, err
	}
	return DiskFor(ctx, c).Exists(ctx, ObjectKey(c, p))
}

// AvailableName returns filename, or a numbered variation if the folder already
// holds a file with that name. Upload itself replaces an existing file.
func AvailableName(ctx context.Context, c *models.AssetContainer, folder, filename string) (string, error) {
	name := sanitizeFilename(filename)
	if name == "" {
		return "", ErrInvalidName
	}
	ext := path.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for i := 1; ; i++ {
		taken, err := exists(ctx, c, join(sanitizePath(folder), name))
		if err != nil || !taken {
			return name, err
		}
		name = fmt.Sprintf("%s-%d%s", stem, i, ext)
	}
}

type relocation struct {
	asset  *models.AssetMeta
	folder string
	name   string
}

func (m relocation) path() string { return join(m.folder, m.name) }

// Move puts assets in another folder and updates the content that refers to them.
func Move(ctx context.Context, c *models.AssetContainer, items []models.AssetMeta, folder string) error {
	folder = sanitizePath(folder)
	if folder != "" {
		folders, err := Folders(ctx, c)
		if err != nil {
			return err
		}
		if !slices.Contains(folders, folder) {
			return ErrFolderMissing
		}
	}
	moves := make([]relocation, 0, len(items))
	for i := range items {
		moves = append(moves, relocation{&items[i], folder, items[i].Basename})
	}
	return relocate(ctx, c, moves, nil)
}

// Rename changes an asset's filename. It keeps the extension, and updates the
// content that refers to the asset.
func Rename(ctx context.Context, c *models.AssetContainer, asset *models.AssetMeta, stem string) error {
	stem, err := cleanName(stem)
	if err != nil {
		return err
	}
	return relocate(ctx, c, []relocation{{asset, asset.Folder, stem + path.Ext(asset.Basename)}}, nil)
}

// MoveFolder renames or moves a folder with everything in it.
func MoveFolder(ctx context.Context, c *models.AssetContainer, from, parent, name string) (string, error) {
	name, err := cleanName(name)
	if err != nil {
		return "", err
	}
	from, parent = sanitizePath(from), sanitizePath(parent)
	to := join(parent, name)
	if from == to {
		return to, nil
	}
	if from == "" || within(to, from) {
		return "", ErrFolderCycle
	}
	folders, err := Folders(ctx, c)
	if err != nil {
		return "", err
	}
	if !slices.Contains(folders, from) || parent != "" && !slices.Contains(folders, parent) {
		return "", ErrFolderMissing
	}
	if slices.Contains(folders, to) {
		return "", ErrExists
	}
	if taken, err := exists(ctx, c, to); err != nil {
		return "", err
	} else if taken {
		return "", ErrExists
	}
	affected := slices.DeleteFunc(slices.Clone(folders), func(f string) bool { return !within(f, from) })
	items, err := model.Query[models.AssetMeta]().WhereEq("container", c.Handle).WhereIn("folder", affected).Get(ctx)
	if err != nil {
		return "", err
	}
	moves := make([]relocation, 0, len(items))
	for i := range items {
		moves = append(moves, relocation{&items[i], to + strings.TrimPrefix(items[i].Folder, from), items[i].Basename})
	}
	return to, relocate(ctx, c, moves, func(tx context.Context) error {
		if _, err := model.Query[models.AssetFolder]().WhereEq("container", c.Handle).WhereIn("path", affected).Delete(tx); err != nil {
			return err
		}
		for _, folder := range affected {
			row := models.AssetFolder{Container: c.Handle, Path: to + strings.TrimPrefix(folder, from)}
			if err := model.Create(tx, &row); err != nil {
				return err
			}
		}
		return nil
	})
}

// relocate moves files, then records the new paths and rewrites references in one
// transaction. If anything fails, files go back to where they were.
func relocate(ctx context.Context, c *models.AssetContainer, moves []relocation, also func(context.Context) error) (err error) {
	moves = slices.DeleteFunc(moves, func(m relocation) bool { return m.path() == m.asset.Path })
	targets := map[string]bool{}
	for _, m := range moves {
		taken, err := exists(ctx, c, m.path())
		if err != nil {
			return err
		}
		if taken || targets[m.path()] {
			return ErrExists
		}
		targets[m.path()] = true
		if err := checkReserved(ctx, c, m.path()); err != nil {
			return err
		}
	}
	disk := DiskFor(ctx, c)
	done := 0
	defer func() {
		if err == nil {
			return
		}
		undo := context.WithoutCancel(ctx)
		for _, m := range moves[:done] {
			err = errors.Join(err, disk.Move(undo, ObjectKey(c, m.path()), ObjectKey(c, m.asset.Path)))
		}
	}()
	renamed := map[string]string{}
	for _, m := range moves {
		if err := disk.Move(ctx, ObjectKey(c, m.asset.Path), ObjectKey(c, m.path())); err != nil {
			return fmt.Errorf("assets: move %q: %w", m.asset.Path, err)
		}
		done++
		renamed[m.asset.Path] = m.path()
	}
	return db.Transaction(ctx, func(tx context.Context) error {
		for _, m := range moves {
			// Update a copy, so that m.asset keeps the old path if the transaction fails.
			row := *m.asset
			if err := model.Update(tx, &row, db.Values{
				"folder": m.folder, "path": m.path(), "basename": m.name,
				"filename": strings.TrimSuffix(m.name, path.Ext(m.name)),
			}); err != nil {
				return err
			}
			if err := event.Dispatch(tx, models.AssetMoved{Asset: row, From: m.asset.Path}); err != nil {
				return err
			}
		}
		if also != nil {
			if err := also(tx); err != nil {
				return err
			}
		}
		if len(renamed) == 0 {
			return nil
		}
		return updateReferences(tx, c.Handle, renamed)
	})
}

// DeleteFolder deletes a folder with every asset and folder inside it.
func DeleteFolder(ctx context.Context, c *models.AssetContainer, folder string) error {
	folder = sanitizePath(folder)
	if folder == "" {
		return ErrFolderMissing
	}
	folders, err := Folders(ctx, c)
	if err != nil {
		return err
	}
	folders = slices.DeleteFunc(folders, func(f string) bool { return !within(f, folder) })
	if len(folders) == 0 {
		return ErrFolderMissing
	}
	items, err := model.Query[models.AssetMeta]().WhereEq("container", c.Handle).WhereIn("folder", folders).Get(ctx)
	if err != nil {
		return err
	}
	for _, item := range items {
		if err := Delete(ctx, c, item.Path); err != nil {
			return err
		}
	}
	_, err = model.Query[models.AssetFolder]().WhereEq("container", c.Handle).WhereIn("path", folders).Delete(ctx)
	return err
}

// DeleteContainer forgets a container and its metadata. The files stay on the disk.
func DeleteContainer(ctx context.Context, c *models.AssetContainer) error {
	ids, err := model.Query[models.AssetMeta]().WhereEq("container", c.Handle).Pluck[int64](ctx, "id")
	if err != nil {
		return err
	}
	err = db.Transaction(ctx, func(tx context.Context) error {
		if _, err := model.Query[models.AssetMeta]().WhereEq("container", c.Handle).Delete(tx); err != nil {
			return err
		}
		if _, err := model.Query[models.AssetFolder]().WhereEq("container", c.Handle).Delete(tx); err != nil {
			return err
		}
		return model.Delete(tx, c)
	})
	if err == nil {
		clearImages(ctx, DiskFor(ctx, c), ids...)
	}
	return err
}
