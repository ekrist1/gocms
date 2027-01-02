package members_test

import (
	"net/url"
	"strconv"
	"testing"

	"go.laravel.com/hash"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	cms "github.com/ekrist1/gocms/models"

	"example/bootstrap"
	"example/members"
)

func TestMemberArea(t *testing.T) {
	client := laraveltest.New(t, bootstrap.Options(),
		laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:", "CMS_ASSET_DISK": "public"}),
		laraveltest.RefreshDatabase, laraveltest.FakeDisk("public"), laraveltest.FakeDisk("local")).WithoutRedirects()
	client.Seed("members:demo")
	client.Seed("members:demo") // twice does no harm
	const file = "/cms-files/member_files/handbook.pdf"

	client.Get("/members").AssertOK().AssertSee("become a member").AssertSee("All you need to know").AssertSee("Locked")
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
	client.Get("/members").AssertOK().AssertSee("Signed in as Li")
}

func TestGroups(t *testing.T) {
	client := laraveltest.New(t, bootstrap.Options(),
		laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:", "CMS_ASSET_DISK": "public"}),
		laraveltest.RefreshDatabase, laraveltest.FakeDisk("public"), laraveltest.FakeDisk("local")).WithoutRedirects()
	client.Seed("members:demo")
	ctx := client.Context()
	signIn := func(path, email, password string) {
		client.Post(path, url.Values{"email": {email}, "password": {password}}).AssertStatus(302)
	}
	const minutes = "/members/board-minutes"
	client.Get(minutes).AssertRedirect("/login")
	signIn("/login", "member@example.com", "password")
	client.Get(minutes).AssertStatus(403).AssertDontSee("Only the group")
	client.Post("/cp/members", url.Values{"name": {"X"}}).AssertRedirect("/cp/login") // members aren't editors

	password, err := hash.Make(ctx, "secretpass123")
	if err != nil {
		t.Fatal(err)
	}
	if err := model.Create(ctx, &cms.User{Name: "Admin", Email: "admin@example.com", Password: password, Super: true}); err != nil {
		t.Fatal(err)
	}
	signIn("/cp/login", "admin@example.com", "secretpass123")
	client.Get("/cp/members").AssertOK().AssertSee("member@example.com").AssertSee("Board")
	client.Get("/cp/members?q=nobody").AssertOK().AssertSee("No members match")
	board, err := model.Query[members.Group]().First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	member, err := model.Query[members.Member]().First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	one := "/cp/members/" + strconv.FormatInt(member.ID, 10)
	group := "/cp/member-groups/" + strconv.FormatInt(board.ID, 10)
	form := url.Values{"name": {"Demo"}, "email": {"member@example.com"}, "groups[]": {strconv.FormatInt(board.ID, 10)}}
	client.Post(one, form).AssertRedirect("/cp/members")
	client.Get(minutes).AssertOK().AssertSee("Only the group") // the password is kept too
	client.Get("/cp/member-groups").AssertOK().AssertSee("/cp/members?group=")

	form.Set("email", "nonsense")
	client.Post(one, form).AssertStatus(422).AssertSee("Enter an email address")
	client.Post("/cp/members", url.Values{"name": {"Copy"}, "email": {"Member@example.com"}, "password": {"a-long-password"}}).AssertStatus(422).AssertSee("Another member")
	client.Post("/cp/members", url.Values{"name": {"Li"}, "email": {"li@example.com"}, "password": {"short"}}).AssertStatus(422)

	// A new group can be chosen at once. A new one with the same name isn't the old one.
	client.Post(group, url.Values{"title": {"The board"}}).AssertRedirect("/cp/member-groups")
	client.Get("/cp/collections/members/create").AssertOK().AssertSee("The board")
	client.Post(group+"/delete", nil).AssertRedirect("/cp/member-groups")
	client.Get(minutes).AssertStatus(403)
	client.Post("/cp/member-groups", url.Values{"title": {"Board"}}).AssertRedirect("/cp/member-groups")
	again, err := model.Query[members.Group]().First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if again.Handle == board.Handle {
		t.Error("the new group has the handle of the deleted one")
	}

	client.Post(one+"/delete", nil).AssertRedirect("/cp/members")
	client.Get("/members").AssertOK().AssertSee("become a member")
}
