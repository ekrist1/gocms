package cp

import (
	"context"
	"slices"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"
	"go.laravel.com/pagination"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/models"
	"github.com/ekrist1/gocms/panel"
)

const notYourAccess = "You can't give or change access that you don't have yourself."

// --- Users ---

type UserRow struct {
	models.User
	Editable bool
	Form     UserForm
}

type UsersPage struct {
	Pager  *pagination.Paginator[models.User]
	Search string
	LayoutData
	Users         []UserRow
	Roles         []models.Role
	RoleTitles    map[string]string
	NewPlainToken string
	Form          UserForm
	FormError     string
}

// UserForm is what the user dialog holds. The password is never sent back.
type UserForm struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Email string   `json:"email"`
	Super bool     `json:"super"`
	Roles []string `json:"roles"`
}

// JSON returns the form for the dialog's script.
func (f UserForm) JSON() (string, error) { return formJSON(f) }

func (c *Controller) UsersIndex(r *web.Request) *web.Response {
	return c.usersPage(r, UserForm{}, "")
}

func (c *Controller) usersPage(r *web.Request, form UserForm, problem string) *web.Response {
	q := model.Query[models.User]()
	search := strings.TrimSpace(r.URL.Query().Get("q"))
	if search != "" {
		q = q.WhereContains("name", search).OrWhereLike("email", "%"+search+"%", false)
	}
	listing, err := q.OrderBy("name").OrderBy("id").Paginate(r, r.Page(50))
	if err != nil {
		return web.Fail(err)
	}
	page := UsersPage{Pager: listing.WithQueryString(), Search: search, LayoutData: c.layout(r, "Users & tokens"), RoleTitles: map[string]string{}, Form: form, FormError: problem}
	if page.Roles, err = model.Query[models.Role]().OrderBy("title").Get(r); err != nil {
		return web.Fail(err)
	}
	for _, role := range page.Roles {
		page.RoleTitles[role.Handle] = role.Title
	}
	for _, user := range listing.Items() {
		row := UserRow{User: user, Form: UserForm{ID: user.ID, Name: user.Name, Email: user.Email, Super: user.Super, Roles: user.Roles.V}}
		if page.Can("edit users") {
			if row.Editable, err = page.User.MayManage(r, user); err != nil {
				return web.Fail(err)
			}
		}
		page.Users = append(page.Users, row)
	}
	page.NewPlainToken, _ = r.Session().Value[string]("cms_new_token")
	return formPage("cms::cp.users", page, problem)
}

type userInput struct {
	UserForm
	Password string `json:"password"`
}

func (c *Controller) UserStore(r *web.Request) *web.Response {
	var form userInput
	if err := r.BindInto(&form); err != nil {
		return web.Fail(err)
	}
	form.ID = ""
	refused := func(problem string) *web.Response { return c.usersPage(r, form.UserForm, problem) }
	if strings.TrimSpace(form.Email) == "" {
		return refused("Enter an email address.")
	}
	if len(form.Password) < 8 {
		return refused("Enter a password of at least 8 characters.")
	}
	u := models.User{
		Name:        strings.TrimSpace(form.Name),
		Email:       strings.ToLower(strings.TrimSpace(form.Email)),
		Super:       form.Super,
		Roles:       db.NewJSON(slices.Concat([]string{}, form.Roles)),
		Groups:      db.NewJSON([]string{}),
		Preferences: db.NewJSON(map[string]any{}),
		Data:        db.NewJSON(map[string]any{}),
	}
	if ok, err := auth.User[models.User](r).MayManage(r, u); err != nil {
		return web.Fail(err)
	} else if !ok {
		return refused(notYourAccess)
	}
	var err error
	if u.Password, err = hash.Make(r, form.Password); err != nil {
		return web.Fail(err)
	}
	if err := model.Create(r, &u); err != nil {
		if !db.IsUniqueViolation(err) {
			return web.Fail(err)
		}
		return refused("A user with that email address already exists.")
	}
	c.flash(r, "User \""+u.Name+"\" created.")
	return web.Redirect(c.CPPrefix + "/users")
}

// UserUpdate changes a user's name and access. Groups are managed through the API.
func (c *Controller) UserUpdate(r *web.Request) *web.Response {
	user, err := model.Find[models.User](r, r.PathValue("user"))
	if err != nil {
		return web.Fail(err)
	}
	var form userInput
	if err := r.BindInto(&form); err != nil {
		return web.Fail(err)
	}
	roles, err := model.Query[models.Role]().Get(r)
	if err != nil {
		return web.Fail(err)
	}
	after := user
	after.Super = form.Super
	// Keep roles that no longer exist, because the form can't show them.
	kept := slices.DeleteFunc(slices.Clone(user.Roles.V), func(handle string) bool {
		return slices.ContainsFunc(roles, func(role models.Role) bool { return role.Handle == handle })
	})
	after.Roles = db.NewJSON(slices.Concat([]string{}, kept, form.Roles))
	editor := auth.User[models.User](r)
	if ok, err := editor.MayManage(r, user); err != nil {
		return web.Fail(err)
	} else if !ok {
		c.flashError(r, notYourAccess)
		return web.Redirect(c.CPPrefix + "/users")
	}
	form.ID, form.Email = user.ID, user.Email
	if ok, err := editor.MayManage(r, after); err != nil {
		return web.Fail(err)
	} else if !ok {
		return c.usersPage(r, form.UserForm, notYourAccess)
	}
	if editor.ID == user.ID && user.Super && !after.Super {
		form.Super = true
		return c.usersPage(r, form.UserForm, "You can't remove your own administrator access. Ask another administrator.")
	}
	values := db.Values{"super": after.Super, "roles": after.Roles}
	if name := strings.TrimSpace(form.Name); name != "" {
		values["name"] = name
	}
	if err := model.Update(r, &user, values); err != nil {
		return web.Fail(err)
	}
	c.flash(r, "User saved.")
	return web.Redirect(c.CPPrefix + "/users")
}

// --- Roles ---

type RoleRow struct {
	models.Role
	Users       int
	Permissions int
}

type RolesPage struct {
	LayoutData
	Roles []RoleRow
	Form  CreateForm
}

func (c *Controller) RolesIndex(r *web.Request) *web.Response {
	return c.rolesPage(r, CreateForm{})
}

func (c *Controller) rolesPage(r *web.Request, form CreateForm) *web.Response {
	roles, err := model.Query[models.Role]().OrderBy("title").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	users, err := model.Query[models.User]().Get(r)
	if err != nil {
		return web.Fail(err)
	}
	page := RolesPage{LayoutData: c.layout(r, "Roles"), Form: form}
	for _, role := range roles {
		row := RoleRow{Role: role, Permissions: len(role.Permissions.V)}
		for _, user := range users {
			if slices.Contains(user.Roles.V, role.Handle) {
				row.Users++
			}
		}
		page.Roles = append(page.Roles, row)
	}
	return formPage("cms::cp.roles", page, form.Error)
}

type RolePage struct {
	LayoutData
	Role   models.Role
	Groups []panel.PermissionGroup
	Users  []models.User
	// Editable is false for a role with access that the user doesn't have.
	Editable bool
	Error    string
}

// Has reports whether the role has a permission.
func (p RolePage) Has(permission string) bool {
	return slices.Contains(p.Role.Permissions.V, permission)
}

func (c *Controller) RoleEdit(r *web.Request) *web.Response {
	role, err := model.Query[models.Role]().WhereEq("handle", r.PathValue("role")).First(r)
	if err != nil {
		return web.Fail(err)
	}
	return c.rolePage(r, role, "")
}

func (c *Controller) rolePage(r *web.Request, role models.Role, problem string) *web.Response {
	page := RolePage{LayoutData: c.layout(r, role.Title), Role: role, Groups: c.Panel.PermissionGroups(), Error: problem}
	stored, err := model.Query[models.Role]().WhereEq("handle", role.Handle).First(r)
	if err != nil {
		return web.Fail(err)
	}
	if page.Editable, err = page.User.MayGrant(r, stored.Permissions.V...); err != nil {
		return web.Fail(err)
	}
	// Permissions of packages that are gone stay visible, so they can be removed.
	other := panel.PermissionGroup{Title: "Other"}
	for _, permission := range stored.Permissions.V {
		if !slices.ContainsFunc(page.Groups, func(group panel.PermissionGroup) bool {
			return slices.ContainsFunc(group.Permissions, func(p panel.Permission) bool { return p.Handle == permission })
		}) {
			other.Permissions = append(other.Permissions, panel.Permission{Handle: permission, Label: permission})
		}
	}
	if len(other.Permissions) > 0 {
		page.Groups = append(slices.Clone(page.Groups), other)
	}
	users, err := model.Query[models.User]().OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	for _, user := range users {
		if slices.Contains(user.Roles.V, role.Handle) {
			page.Users = append(page.Users, user)
		}
	}
	return formPage("cms::cp.role_edit", page, problem)
}

// RoleSave creates a role or changes one. Its handle stays as it was created.
func (c *Controller) RoleSave(r *web.Request) *web.Response {
	var form struct {
		Title       string   `json:"title"`
		Handle      string   `json:"handle"`
		Permissions []string `json:"permissions"`
	}
	if err := r.BindInto(&form); err != nil {
		return web.Fail(err)
	}
	slices.Sort(form.Permissions)
	permissions := slices.Concat([]string{}, slices.Compact(form.Permissions))
	editor := auth.User[models.User](r)

	if handle := r.PathValue("role"); handle != "" {
		role, err := model.Query[models.Role]().WhereEq("handle", handle).First(r)
		if err != nil {
			return web.Fail(err)
		}
		typed := role
		typed.Title, typed.Permissions = strings.TrimSpace(form.Title), db.NewJSON(permissions)
		if typed.Title == "" {
			return c.rolePage(r, typed, "Enter a title.")
		}
		if ok, err := editor.MayGrant(r, slices.Concat(role.Permissions.V, permissions)...); err != nil {
			return web.Fail(err)
		} else if !ok {
			return c.rolePage(r, typed, notYourAccess)
		}
		if err := model.Update(r, &role, db.Values{"title": typed.Title, "permissions": typed.Permissions}); err != nil {
			return web.Fail(err)
		}
		c.flash(r, "Role saved.")
		return web.Redirect(c.CPPrefix + "/roles/" + handle)
	}

	create := CreateForm{Title: form.Title, Handle: form.Handle}
	if create.Error = create.prepare(); create.Error != "" {
		return c.rolesPage(r, create)
	}
	if ok, err := editor.MayGrant(r, permissions...); err != nil {
		return web.Fail(err)
	} else if !ok {
		create.Error = notYourAccess
		return c.rolesPage(r, create)
	}
	role := models.Role{Handle: create.Handle, Title: create.Title, Permissions: db.NewJSON(permissions)}
	if err := model.Create(r, &role); err != nil {
		if !db.IsUniqueViolation(err) {
			return web.Fail(err)
		}
		create.Error = "A role with the handle “" + create.Handle + "” already exists."
		return c.rolesPage(r, create)
	}
	c.flash(r, "Role created. Choose what it can do.")
	return web.Redirect(c.CPPrefix + "/roles/" + role.Handle)
}

// RoleDelete also takes the role from everyone who has it. Otherwise a new role
// with the same handle would silently give them access again.
func (c *Controller) RoleDelete(r *web.Request) *web.Response {
	role, err := model.Query[models.Role]().WhereEq("handle", r.PathValue("role")).First(r)
	if err != nil {
		return web.Fail(err)
	}
	if ok, err := auth.User[models.User](r).MayGrant(r, role.Permissions.V...); err != nil {
		return web.Fail(err)
	} else if !ok {
		c.flashError(r, notYourAccess)
		return web.Redirect(c.CPPrefix + "/roles")
	}
	err = db.Transaction(r, func(tx context.Context) error {
		users, err := model.Query[models.User]().Get(tx)
		if err != nil {
			return err
		}
		without := func(handles []string) db.JSON[[]string] {
			return db.NewJSON(slices.DeleteFunc(slices.Concat([]string{}, handles), func(h string) bool { return h == role.Handle }))
		}
		for i := range users {
			if slices.Contains(users[i].Roles.V, role.Handle) {
				if err := model.Update(tx, &users[i], db.Values{"roles": without(users[i].Roles.V)}); err != nil {
					return err
				}
			}
		}
		groups, err := model.Query[models.Group]().Get(tx)
		if err != nil {
			return err
		}
		for i := range groups {
			if slices.Contains(groups[i].Roles.V, role.Handle) {
				if err := model.Update(tx, &groups[i], db.Values{"roles": without(groups[i].Roles.V)}); err != nil {
					return err
				}
			}
		}
		return model.Delete(tx, &role)
	})
	if err != nil {
		return web.Fail(err)
	}
	c.flash(r, "Role deleted.")
	return web.Redirect(c.CPPrefix + "/roles")
}

func (c *Controller) TokenStore(r *web.Request) *web.Response {
	user := auth.User[models.User](r)
	if user == nil {
		return web.Fail(auth.ErrUnauthenticated)
	}
	var form struct {
		Name string `json:"name"`
	}
	_ = r.BindInto(&form)
	name := strings.TrimSpace(form.Name)
	if name == "" {
		name = "CP API Token"
	}
	_, plain, err := models.CreateToken(r, user, c.TokenPrefix, name)
	if err != nil {
		return web.Fail(err)
	}
	r.Session().Flash("cms_new_token", plain)
	c.flash(r, "API token created. Copy it now — it will only be shown once.")
	return web.Redirect(c.CPPrefix + "/users")
}
