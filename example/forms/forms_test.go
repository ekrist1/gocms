package forms_test

import (
	"net/url"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/ekrist1/gocms/models"

	"example/bootstrap"
	"example/forms"
)

func TestContactForm(t *testing.T) {
	client := laraveltest.New(t, bootstrap.Options(),
		laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:", "CMS_ASSET_DISK": "public"}),
		laraveltest.RefreshDatabase, laraveltest.FakeDisk("public"))
	client.Get("/contact").AssertOK().AssertSee("Message")
	send := func(email string) {
		client.WithoutRedirects().Post("/contact", url.Values{"name": {"Li"}, "email": {email}, "message": {"<b>Hi</b>"}}).AssertStatus(302)
	}
	send("not an address")
	send("li@example.com")
	rows, err := model.Query[forms.Submission]().Get(client.Context())
	if err != nil || len(rows) != 1 {
		t.Fatalf("got %d submissions, want 1: %v", len(rows), err)
	}

	password, err := hash.Make(client.Context(), "secretpass123")
	if err != nil {
		t.Fatal(err)
	}
	user := models.User{Name: "Admin", Email: "a@example.com", Password: password, Super: true, Roles: db.NewJSON([]string{}),
		Groups: db.NewJSON([]string{}), Preferences: db.NewJSON(map[string]any{}), Data: db.NewJSON(map[string]any{})}
	if err := model.Create(client.Context(), &user); err != nil {
		t.Fatal(err)
	}
	// Not ActingAs, which signs in to the site, where the users are members.
	client.Post("/cp/login", url.Values{"email": {"a@example.com"}, "password": {"secretpass123"}})
	client.Get("/cp/forms").AssertOK().AssertSee("&lt;b&gt;Hi&lt;/b&gt;")
	client.Post("/cp/forms/1/delete", url.Values{}).AssertOK().AssertSee("Submission deleted.").AssertSee("Nobody has used the form yet.")
}
