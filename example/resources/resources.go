// Package resources holds the application's own views.
package resources

import (
	"embed"
	"io/fs"
)

//go:embed views
var files embed.FS

// Views are those in resources/views. In debug mode, Laravel reads them from
// disk instead, so that changes show without a restart.
func Views() fs.FS {
	views, err := fs.Sub(files, "views")
	if err != nil {
		panic(err) // the folder is embedded above
	}
	return views
}
