package members_test

import (
	"net/url"
	"testing"

	"go.laravel.com/laraveltest"

	"example/bootstrap"
)

func TestMemberArea(t *testing.T) {
	client := laraveltest.New(t, bootstrap.Options(),
		laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:", "CMS_ASSET_DISK": "public"}),
		laraveltest.RefreshDatabase, laraveltest.FakeDisk("public"), laraveltest.FakeDisk("local")).WithoutRedirects()
	client.Seed("members:demo")
	client.Seed("members:demo") // twice does no harm
	const file = "/cms-files/member_files/handbook.pdf"

	client.Get("/members").AssertOK().AssertSee("become a member").AssertSee("All you need to know").AssertSee("Members only")
	client.Get("/members/about-membership").AssertOK().AssertSee("open to everyone")
	client.Get("/members/handbook").AssertRedirect("/login").AssertDontSee("Only members")
	client.Get(file).AssertRedirect("/login").AssertDontSee("PDF")

	client.Post("/login", url.Values{"email": {"member@example.com"}, "password": {"wrong"}}).AssertInvalid("email")
	client.Post("/login", url.Values{"email": {"Member@example.com"}, "password": {"password"}}).AssertRedirect(file)
	client.Get(file).AssertOK().AssertSee("The member handbook")
	client.Get("/members/handbook").AssertOK().AssertSee("Only members").AssertSee(file)
	client.Get("/login").AssertRedirect("/members")
	client.Get("/cp").AssertRedirect("/cp/login") // members aren't editors
	client.Post("/logout", nil).AssertRedirect("/members")
	client.Get(file).AssertRedirect("/login")

	form := url.Values{"name": {"Li"}, "email": {"member@example.com"}, "password": {"short"}}
	client.Post("/register", form).AssertInvalid("email", "password")
	form.Set("email", "li@example.com")
	form.Set("password", "a-long-password")
	client.Post("/register", form).AssertRedirect(file)
	client.Get("/members").AssertOK().AssertSee("Signed in as Li").AssertDontSee("Members only")
}
