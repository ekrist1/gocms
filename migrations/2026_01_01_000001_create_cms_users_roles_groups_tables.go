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

	if err := schema.Create(ctx, "cms_groups", func(table *schema.Blueprint) {
		table.ID()
		table.String("handle").Unique()
		table.String("title")
		table.JSONB("roles")
		table.Timestamps()
	}); err != nil {
		return err
	}

	// Ensure Laravel Go's personal_access_tokens table exists with string user_id
	// compatible with Statamic UUID user IDs.
	hasTokens, err := schema.HasTable(ctx, "personal_access_tokens")
	if err != nil {
		return err
	}
	if !hasTokens {
		if err := schema.Create(ctx, "personal_access_tokens", func(table *schema.Blueprint) {
			table.ID()
			table.String("user_id").Length(36).Index()
			table.String("name")
			table.Char("token").Length(64)
			table.Text("scopes")
			table.Timestamp("created_at")
			table.Timestamp("last_used_at").Nullable()
			table.Timestamp("expires_at").Nullable().Index()
		}); err != nil {
			return err
		}
	}

	return nil
}
