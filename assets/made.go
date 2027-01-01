package assets

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/storage"
)

// MadeImages is the folder with the smaller versions of images, on the same disk
// as the images. Each asset has a folder in it, named after its ID.
const MadeImages = InternalFolder + "/images"

// MadeFrom returns the folder with the smaller versions of one asset.
func MadeFrom(id int64) string { return fmt.Sprintf("%s/%d", MadeImages, id) }

// MadeID returns the ID of the asset that a file in MadeImages was made from.
func MadeID(file string) (int64, bool) {
	rest, ok := strings.CutPrefix(file, MadeImages+"/")
	name, _, nested := strings.Cut(rest, "/")
	id, err := strconv.ParseInt(name, 10, 64)
	return id, ok && nested && err == nil
}

// clearImages deletes the smaller versions of assets that are gone or replaced.
// What it can't delete is reported, since the change itself has been made.
func clearImages(ctx context.Context, disk *storage.Disk, ids ...int64) {
	var err error
	switch len(ids) {
	case 0:
	case 1:
		err = disk.DeleteDirectory(ctx, MadeFrom(ids[0]))
	default:
		// On object storage, one list is quicker than a request for each asset.
		gone := map[int64]bool{}
		for _, id := range ids {
			gone[id] = true
		}
		var files []string
		for file, listErr := range disk.AllFiles(ctx, MadeImages) {
			if listErr != nil {
				err = listErr
				break
			}
			if id, ok := MadeID(file); ok && gone[id] {
				files = append(files, file)
			}
		}
		if err == nil && len(files) > 0 {
			err = disk.DeleteMany(ctx, files)
		}
	}
	if err != nil {
		laravel.Report(ctx, fmt.Errorf("assets: delete smaller images: %w", err))
	}
}
