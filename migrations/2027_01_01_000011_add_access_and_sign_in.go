package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// addAccessAndSignIn adds who may see an entry, two-factor authentication, and
// API tokens that are apart from those of the application's own users.
func addAccessAndSignIn(ctx context.Context) error {
	if err := schema.Alter(ctx, "entries", func(table *schema.Blueprint) {
		table.String("access").Default("")
	}); err != nil {
		return err
	}
	if err := schema.Alter(ctx, "cms_users", func(table *schema.Blueprint) {
		table.Text("two_factor").Nullable()
	}); err != nil {
		return err
	}
	return schema.Create(ctx, "cms_tokens", func(table *schema.Blueprint) {
		table.ID()
		table.String("user_id").Length(36).Index()
		table.String("name")
		table.Char("token").Length(64).Unique()
		table.Timestamp("last_used_at").Nullable()
		table.Timestamps()
	})
}
