package cp

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"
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
	users, err := model.Query[models.User]().OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	page := UsersPage{LayoutData: c.layout(r, "Users & tokens"), RoleTitles: map[string]string{}, Form: form, FormError: problem}
	if page.Roles, err = model.Query[models.Role]().OrderBy("title").Get(r); err != nil {
		return web.Fail(err)
	}
	for _, role := range page.Roles {
		page.RoleTitles[role.Handle] = role.Title
	}
	for _, user := range users {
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
	PermissionsJSON string
	Users           int
	Editable        bool
}

type RolesPage struct {
	LayoutData
	Roles  []RoleRow
	Groups []panel.PermissionGroup
}

func (c *Controller) RolesIndex(r *web.Request) *web.Response {
	roles, err := model.Query[models.Role]().OrderBy("title").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	users, err := model.Query[models.User]().Get(r)
	if err != nil {
		return web.Fail(err)
	}
	page := RolesPage{LayoutData: c.layout(r, "Roles"), Groups: c.Panel.PermissionGroups()}
	known := map[string]bool{}
	for _, group := range page.Groups {
		for _, permission := range group.Permissions {
			known[permission.Handle] = true
		}
	}
	// Permissions of packages that are gone stay visible, so they can be removed.
	other := panel.PermissionGroup{Title: "Other"}
	for _, role := range roles {
		b, err := json.Marshal(slices.Concat([]string{}, role.Permissions.V))
		if err != nil {
			return web.Fail(err)
		}
		row := RoleRow{Role: role, PermissionsJSON: string(b)}
		if row.Editable, err = page.User.MayGrant(r, role.Permissions.V...); err != nil {
			return web.Fail(err)
		}
		for _, user := range users {
			if slices.Contains(user.Roles.V, role.Handle) {
				row.Users++
			}
		}
		for _, permission := range role.Permissions.V {
			if !known[permission] {
				known[permission] = true
				other.Permissions = append(other.Permissions, panel.Permission{Handle: permission, Label: permission})
			}
		}
		page.Roles = append(page.Roles, row)
	}
	if len(other.Permissions) > 0 {
		page.Groups = append(page.Groups, other)
	}
	return web.View("cms::cp.roles", page)
}

func (c *Controller) RoleSave(r *web.Request) *web.Response {
	var form struct {
		Title       string   `json:"title"`
		Handle      string   `json:"handle"`
		Permissions []string `json:"permissions"`
	}
	if err := r.BindInto(&form); err != nil {
		return web.Fail(err)
	}
	title := strings.TrimSpace(form.Title)
	if title == "" {
		c.flashError(r, "Role title is required.")
		return web.Redirect(c.CPPrefix + "/roles")
	}
	slices.Sort(form.Permissions)
	permissions := slices.Concat([]string{}, slices.Compact(form.Permissions))

	var role models.Role
	existing := r.PathValue("role") != ""
	if existing {
		var err error
		if role, err = model.Query[models.Role]().WhereEq("handle", r.PathValue("role")).First(r); err != nil {
			return web.Fail(err)
		}
	}
	if ok, err := auth.User[models.User](r).MayGrant(r, slices.Concat(role.Permissions.V, permissions)...); err != nil {
		return web.Fail(err)
	} else if !ok {
		c.flashError(r, notYourAccess)
		return web.Redirect(c.CPPrefix + "/roles")
	}
	var err error
	handle := strings.ToLower(strings.TrimSpace(form.Handle))
	if existing {
		err = model.Update(r, &role, db.Values{"title": title, "permissions": db.NewJSON(permissions)})
	} else {
		if handle == "" {
			handle = slugify(title)
		}
		if !definitionHandle.MatchString(handle) {
			c.flashError(r, "Use letters, numbers, dashes and underscores in the handle.")
			return web.Redirect(c.CPPrefix + "/roles")
		}
		role = models.Role{Handle: handle, Title: title, Permissions: db.NewJSON(permissions)}
		err = model.Create(r, &role)
	}
	if err != nil {
		return c.saveFailed(r, err, "/roles", "A role with the handle “"+handle+"” already exists.")
	}
	c.flash(r, "Role \""+title+"\" saved.")
	return web.Redirect(c.CPPrefix + "/roles")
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
