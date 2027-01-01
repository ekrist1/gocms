package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createCMSAssetsTables(ctx context.Context) error {
	if err := schema.Create(ctx, "asset_containers", func(table *schema.Blueprint) {
		table.ID()
		table.String("handle").Unique()
		table.String("title")
		table.String("disk").Default("s3")
		table.JSONB("settings")
		table.Timestamps()
	}); err != nil {
		return err
	}

	return schema.Create(ctx, "assets_meta", func(table *schema.Blueprint) {
		table.ID()
		table.String("container").Index()
		table.String("folder").Default("").Index()
		table.String("basename")
		table.String("filename")
		table.String("extension").Default("")
		table.String("path").Index()
		table.String("mime_type").Default("application/octet-stream")
		table.BigInteger("size").Default(0)
		table.Integer("width").Nullable()
		table.Integer("height").Nullable()
		table.Double("duration").Nullable()
		table.Timestamp("last_modified").Nullable()
		table.JSONB("data")
		table.Timestamps()

		table.Unique("container", "path").Name("assets_meta_container_path_unique")
	})
}
