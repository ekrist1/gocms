package members

import (
	"cmp"
	"context"
	"crypto/rand"
	"fmt"
	"net/mail"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"
	"go.laravel.com/pagination"
	"go.laravel.com/routing"
	"go.laravel.com/schema"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms"
	cms "github.com/ekrist1/gocms/models"
	"github.com/ekrist1/gocms/panel"
)

// Group is a number of members that content can be open to.
type Group struct {
	model.Model

	ID int64 `json:"id"`
	// Handle is stored with the content. It never changes, and no other group
	// gets it, also after this one is deleted.
	Handle    string    `json:"handle"`
	Title     string    `json:"title"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (Group) TableName() string { return "member_groups" }

// place puts a member in a group.
type place struct {
	model.Model

	ID       int64
	MemberID int64
	GroupID  int64
}

func (place) TableName() string { return "member_places" }

func createGroups(ctx context.Context) error {
	if err := schema.Create(ctx, "member_groups", func(table *schema.Blueprint) {
		table.ID()
		table.String("handle").Unique()
		table.String("title")
		table.Timestamps()
	}); err != nil {
		return err
	}
	return schema.Create(ctx, "member_places", func(table *schema.Blueprint) {
		table.ID()
		table.BigInteger("member_id").Index()
		table.BigInteger("group_id").Index()
	})
}

// newGroup makes the handle from the title, with something random at the end.
func newGroup(title string) Group {
	name := strings.Trim(strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			return r
		}
		return '-'
	}, strings.ToLower(title)), "-")
	return Group{Title: title, Handle: cmp.Or(name, "group") + "-" + strings.ToLower(rand.Text()[:8])}
}

// Groups lets people choose the groups in the Control Panel, for collections,
// entries and asset containers.
func Groups() gocms.AccessGroups {
	return gocms.AccessGroups{
		List: func(ctx context.Context) ([]gocms.AccessGroup, error) {
			groups, err := allGroups(ctx)
			out := make([]gocms.AccessGroup, len(groups))
			for i, group := range groups {
				out[i] = gocms.AccessGroup{Handle: group.Handle, Title: group.Title}
			}
			return out, err
		},
		Visitor: func(ctx context.Context) ([]string, error) {
			member := auth.User[Member](ctx)
			if member == nil {
				return nil, nil
			}
			ids, err := model.Query[place]().WhereEq("member_id", member.ID).Pluck[int64](ctx, "group_id")
			if err != nil || len(ids) == 0 {
				return nil, err
			}
			return model.Query[Group]().WhereIn("id", ids).Pluck[string](ctx, "handle")
		},
		Denied:     func(r *web.Request, _ cms.Entry) *web.Response { return signIn(r) },
		DeniedFile: signIn,
	}
}

// signIn sends visitors to the sign-in page. Members who are signed in, but not
// in the right group, get GoCMS's own answer.
func signIn(r *web.Request) *web.Response {
	if auth.User[Member](r) != nil {
		return nil
	}
	return web.Fail(auth.ErrUnauthenticated)
}

func allGroups(ctx context.Context) ([]Group, error) {
	return model.Query[Group]().OrderBy("title").OrderBy("id").Get(ctx)
}

// addToPanel adds the pages where editors manage the members.
func addToPanel(p *panel.Panel) {
	p.Permissions("Members",
		panel.Permission{Handle: "view members", Label: "View members and groups"},
		panel.Permission{Handle: "edit members", Label: "Edit members and groups"}).
		Nav("Members",
			panel.Item{Title: "Members", Icon: "Users", Path: "/members", Permission: "view members"},
			panel.Item{Title: "Groups", Icon: "Layers", Path: "/member-groups", Permission: "view members"}).
		Routes(func(r *routing.Router) {
			r.Get("/members", membersPage)
			r.Get("/member-groups", groupsPage)
			r.Middleware(panel.Require("edit members")).Group(func(r *routing.Router) {
				r.Post("/members", saveMember)
				r.Post("/members/{id}", saveMember)
				r.Post("/members/{id}/delete", deleteMember)
				r.Post("/member-groups", saveGroup)
				r.Post("/member-groups/{id}", saveGroup)
				r.Post("/member-groups/{id}/delete", deleteGroup)
			})
		})
}

type memberRow struct {
	Member
	In []Group
}

// Has reports whether the member is in a group.
func (m memberRow) Has(id int64) bool {
	return slices.ContainsFunc(m.In, func(g Group) bool { return g.ID == id })
}

type membersList struct {
	panel.Page
	Members *pagination.Paginator[memberRow]
	Groups  []Group
	Search  string
	Group   int64
}

func membersPage(r *web.Request) *web.Response { return showMembers(r, "") }

// showMembers also answers a form that can't be saved. The panel then shows the
// problem in the dialog, which is still open.
func showMembers(r *web.Request, problem string) *web.Response {
	page := membersList{Page: panel.NewPage(r, "Members"), Search: strings.TrimSpace(r.URL.Query().Get("q"))}
	page.Group, _ = strconv.ParseInt(r.URL.Query().Get("group"), 10, 64)
	var err error
	if page.Groups, err = allGroups(r); err != nil {
		return web.Fail(err)
	}
	query := model.Query[Member]().OrderBy("name").OrderBy("id")
	if page.Search != "" {
		query = query.WhereGroup(func(q *model.Builder[Member]) *model.Builder[Member] {
			return q.WhereContains("name", page.Search).OrWhereGroup(func(q *model.Builder[Member]) *model.Builder[Member] {
				return q.WhereContains("email", page.Search)
			})
		})
	}
	if page.Group != 0 {
		ids, err := model.Query[place]().WhereEq("group_id", page.Group).Pluck[int64](r, "member_id")
		if err != nil {
			return web.Fail(err)
		}
		query = query.WhereIn("id", ids)
	}
	members, err := query.Paginate(r, r.Page(50))
	if err != nil {
		return web.Fail(err)
	}
	ids := []int64{}
	for _, member := range members.Items() {
		ids = append(ids, member.ID)
	}
	places, err := model.Query[place]().WhereIn("member_id", ids).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	page.Members = members.WithQueryString().Map(func(member Member) memberRow {
		row := memberRow{Member: member}
		for _, group := range page.Groups {
			if slices.ContainsFunc(places, func(p place) bool { return p.MemberID == member.ID && p.GroupID == group.ID }) {
				row.In = append(row.In, group)
			}
		}
		return row
	})
	return answer("members::panel_members", problem, &page.Page, &page)
}

func answer(view, problem string, page *panel.Page, data any) *web.Response {
	if problem == "" {
		return web.View(view, data)
	}
	page.ErrorMsg = problem
	return web.View(view, data).WithStatus(422)
}

func saveMember(r *web.Request) *web.Response {
	form, err := r.Bind[struct {
		Name     string  `json:"name"`
		Email    string  `json:"email"`
		Password string  `json:"password"`
		Groups   []int64 `json:"groups"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	var member Member
	if id := r.PathValue("id"); id != "" {
		if member, err = model.Find[Member](r, id); err != nil {
			return web.Fail(err)
		}
	}
	name, email := strings.TrimSpace(form.Name), strings.ToLower(strings.TrimSpace(form.Email))
	if name == "" {
		return showMembers(r, "Enter a name.")
	}
	if address, err := mail.ParseAddress(email); err != nil || address.Address != email {
		return showMembers(r, "Enter an email address, such as li@example.com.")
	}
	if (member.ID == 0 || form.Password != "") && len(form.Password) < 8 {
		return showMembers(r, "Enter a password of at least 8 characters.")
	}
	password := member.Password
	if form.Password != "" {
		if password, err = hash.Make(r, form.Password); err != nil {
			return web.Fail(err)
		}
	}
	err = db.Transaction(r, func(ctx context.Context) error {
		if member.ID == 0 {
			member = Member{Name: name, Email: email, Password: password}
			if err := model.Create(ctx, &member); err != nil {
				return err
			}
		} else if err := model.Update(ctx, &member, db.Values{"name": name, "email": email, "password": password}); err != nil {
			return err
		}
		if _, err := model.Query[place]().WhereEq("member_id", member.ID).Delete(ctx); err != nil {
			return err
		}
		groups, err := model.Query[Group]().WhereIn("id", form.Groups).Get(ctx)
		if err != nil {
			return err
		}
		for _, group := range groups {
			if err := model.Create(ctx, &place{MemberID: member.ID, GroupID: group.ID}); err != nil {
				return err
			}
		}
		return nil
	})
	if db.IsUniqueViolation(err) {
		return showMembers(r, "Another member has that email address.")
	}
	if err != nil {
		return web.Fail(err)
	}
	panel.Flash(r, fmt.Sprintf("Member “%s” saved.", name))
	return panel.Redirect(r, "/members")
}

func deleteMember(r *web.Request) *web.Response {
	member, err := model.Find[Member](r, r.PathValue("id"))
	if err != nil {
		return web.Fail(err)
	}
	if err := db.Transaction(r, func(ctx context.Context) error {
		if _, err := model.Query[place]().WhereEq("member_id", member.ID).Delete(ctx); err != nil {
			return err
		}
		return model.Delete(ctx, &member)
	}); err != nil {
		return web.Fail(err)
	}
	panel.Flash(r, fmt.Sprintf("Member “%s” deleted.", member.Name))
	return panel.Redirect(r, "/members")
}

type groupRow struct {
	Group
	Members int
	Link    string
}

type groupsList struct {
	panel.Page
	Groups []groupRow
}

func groupsPage(r *web.Request) *web.Response { return showGroups(r, "") }

func showGroups(r *web.Request, problem string) *web.Response {
	page := groupsList{Page: panel.NewPage(r, "Groups")}
	groups, err := allGroups(r)
	if err != nil {
		return web.Fail(err)
	}
	for _, group := range groups {
		n, err := model.Query[place]().WhereEq("group_id", group.ID).Count(r)
		if err != nil {
			return web.Fail(err)
		}
		link := "/members?" + url.Values{"group": {strconv.FormatInt(group.ID, 10)}}.Encode()
		page.Groups = append(page.Groups, groupRow{group, int(n), link})
	}
	return answer("members::panel_groups", problem, &page.Page, &page)
}

func saveGroup(r *web.Request) *web.Response {
	form, err := r.Bind[struct {
		Title string `json:"title"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	title := strings.TrimSpace(form.Title)
	if title == "" {
		return showGroups(r, "Enter a name.")
	}
	if id := r.PathValue("id"); id != "" {
		group, err := model.Find[Group](r, id)
		if err != nil {
			return web.Fail(err)
		}
		if err := model.Update(r, &group, db.Values{"title": title}); err != nil {
			return web.Fail(err)
		}
	} else {
		group := newGroup(title)
		if err := model.Create(r, &group); err != nil {
			return web.Fail(err)
		}
	}
	panel.Flash(r, fmt.Sprintf("Group “%s” saved.", title))
	return panel.Redirect(r, "/member-groups")
}

// deleteGroup leaves the content alone. What was only open to this group stays
// closed, until someone chooses who can see it.
func deleteGroup(r *web.Request) *web.Response {
	group, err := model.Find[Group](r, r.PathValue("id"))
	if err != nil {
		return web.Fail(err)
	}
	if err := db.Transaction(r, func(ctx context.Context) error {
		if _, err := model.Query[place]().WhereEq("group_id", group.ID).Delete(ctx); err != nil {
			return err
		}
		return model.Delete(ctx, &group)
	}); err != nil {
		return web.Fail(err)
	}
	panel.Flash(r, fmt.Sprintf("Group “%s” deleted.", group.Title))
	return panel.Redirect(r, "/member-groups")
}
