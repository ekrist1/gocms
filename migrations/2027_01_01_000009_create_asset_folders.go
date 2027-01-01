package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createAssetFolders(ctx context.Context) error {
	return schema.Create(ctx, "asset_folders", func(table *schema.Blueprint) {
		table.ID()
		table.String("container")
		table.String("path")
		table.Timestamps()

		table.Unique("container", "path").Name("asset_folders_container_path_unique")
	})
}
