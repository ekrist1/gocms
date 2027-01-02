package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createCMSUsersRolesGroupsTables(ctx context.Context) error {
	if err := schema.Create(ctx, "cms_users", func(table *schema.Blueprint) {
		table.String("id").Length(36).Primary()
		table.String("name")
		table.String("email").Unique()
		table.Timestamp("email_verified_at").Nullable()
		table.String("password")
		table.Boolean("super").Default(false)
		table.String("avatar").Nullable()
		table.JSONB("roles")
		table.JSONB("groups")
		table.JSONB("preferences")
		table.JSONB("data")
		table.Timestamp("last_login").Nullable()
		table.RememberToken()
		table.Timestamps()
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "cms_roles", func(table *schema.Blueprint) {
		table.ID()
		table.String("handle").Unique()
		table.String("title")
		table.JSONB("permissions")
		table.Timestamps()
	}); err != nil {
		return err
	}

	return schema.Create(ctx, "cms_groups", func(table *schema.Blueprint) {
		table.ID()
		table.String("handle").Unique()
		table.String("title")
		table.JSONB("roles")
		table.Timestamps()
	})
}
