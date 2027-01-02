package bootstrap_test

import (
	"testing"

	"go.laravel.com/laraveltest"

	"github.com/ekrist1/gocms/commands"

	"example/bootstrap"
)

func TestSearch(t *testing.T) {
	client := laraveltest.New(t, bootstrap.Options(), laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:", "CMS_ASSET_DISK": "public"}), laraveltest.RefreshDatabase, laraveltest.FakeDisk("public"))
	if err := commands.SeedDemoData(client.Context(), "default", "public"); err != nil {
		t.Fatal(err)
	}
	client.Get("/search?q=structured").AssertOK().AssertSee("/blog/hello-laravel-go")
}
