package api

import (
	"maps"
	"net/http"
	"slices"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/models"
)

// UsersController handles REST API requests for CMS users, roles, groups, and API tokens.
type UsersController struct{}

type userPayload struct {
	Name        string         `json:"name"`
	Email       string         `json:"email"`
	Password    string         `json:"password"`
	Super       *bool          `json:"super"`
	Avatar      *string        `json:"avatar"`
	Roles       []string       `json:"roles"`
	Groups      []string       `json:"groups"`
	Preferences map[string]any `json:"preferences"`
	Data        map[string]any `json:"data"`
}

func (c *UsersController) IndexUsers(r *web.Request) *web.Response {
	page, err := model.Query[models.User]().OrderBy("name").Paginate(r, r.Page(queryLimit(r, 25)))
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(page.WithQueryString())
}

func (c *UsersController) ShowUser(r *web.Request) *web.Response {
	u, err := model.Find[models.User](r, r.PathValue("user"))
	if err != nil {
		return web.Fail(err)
	}
	return Envelope(u)
}

func (c *UsersController) Me(r *web.Request) *web.Response {
	user := auth.User[models.User](r)
	if user == nil {
		return web.Fail(auth.ErrUnauthenticated)
	}
	return Envelope(user)
}

func (c *UsersController) StoreUser(r *web.Request) *web.Response {
	in, err := r.Bind[userPayload]()
	if err != nil {
		return web.Fail(err)
	}
	in.Name = strings.TrimSpace(in.Name)
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	if in.Name == "" || in.Email == "" || len(in.Password) < 8 {
		return ErrorJSON(http.StatusUnprocessableEntity, "name, email, and password (min 8 chars) are required")
	}
	hashed, err := hash.Make(r, in.Password)
	if err != nil {
		return web.Fail(err)
	}
	if in.Preferences == nil {
		in.Preferences = map[string]any{}
	}
	if in.Data == nil {
		in.Data = map[string]any{}
	}
	super := false
	if in.Super != nil {
		super = *in.Super
	}
	user := models.User{
		Name:        in.Name,
		Email:       in.Email,
		Password:    hashed,
		Super:       super,
		Avatar:      in.Avatar,
		Roles:       db.NewJSON(uniqueStrings(in.Roles)),
		Groups:      db.NewJSON(uniqueStrings(in.Groups)),
		Preferences: db.NewJSON(in.Preferences),
		Data:        db.NewJSON(in.Data),
	}
	if denied := denyManaging(r, user); denied != nil {
		return denied
	}
	if err := model.Create(r, &user); err != nil {
		return web.Fail(err)
	}
	return CreatedEnvelope(user)
}

func (c *UsersController) UpdateUser(r *web.Request) *web.Response {
	user, err := model.Find[models.User](r, r.PathValue("user"))
	if err != nil {
		return web.Fail(err)
	}
	if denied := denyManaging(r, user); denied != nil {
		return denied
	}
	in, err := r.Bind[userPayload]()
	if err != nil {
		return web.Fail(err)
	}
	after := user
	if in.Super != nil {
		after.Super = *in.Super
	}
	if in.Roles != nil {
		after.Roles = db.NewJSON(in.Roles)
	}
	if in.Groups != nil {
		after.Groups = db.NewJSON(in.Groups)
	}
	if denied := denyManaging(r, after); denied != nil {
		return denied
	}
	vals := db.Values{}
	if strings.TrimSpace(in.Name) != "" {
		vals["name"] = strings.TrimSpace(in.Name)
	}
	if strings.TrimSpace(in.Email) != "" {
		vals["email"] = strings.ToLower(strings.TrimSpace(in.Email))
	}
	if in.Password != "" {
		if len(in.Password) < 8 {
			return ErrorJSON(http.StatusUnprocessableEntity, "password must be at least 8 characters")
		}
		hashed, err := hash.Make(r, in.Password)
		if err != nil {
			return web.Fail(err)
		}
		vals["password"] = hashed
	}
	if in.Super != nil {
		vals["super"] = *in.Super
	}
	if in.Avatar != nil {
		vals["avatar"] = in.Avatar
	}
	if in.Roles != nil {
		vals["roles"] = db.NewJSON(uniqueStrings(in.Roles))
	}
	if in.Groups != nil {
		vals["groups"] = db.NewJSON(uniqueStrings(in.Groups))
	}
	if in.Preferences != nil {
		merged := map[string]any{}
		maps.Copy(merged, user.Preferences.V)
		maps.Copy(merged, in.Preferences)
		vals["preferences"] = db.NewJSON(merged)
	}
	if in.Data != nil {
		merged := map[string]any{}
		maps.Copy(merged, user.Data.V)
		maps.Copy(merged, in.Data)
		vals["data"] = db.NewJSON(merged)
	}
	if len(vals) > 0 {
		if err := model.Update(r, &user, vals); err != nil {
			return web.Fail(err)
		}
	}
	return Envelope(user)
}

func (c *UsersController) DestroyUser(r *web.Request) *web.Response {
	user, err := model.Find[models.User](r, r.PathValue("user"))
	if err != nil {
		return web.Fail(err)
	}
	if denied := denyManaging(r, user); denied != nil {
		return denied
	}
	if err := model.Delete(r, &user); err != nil {
		return web.Fail(err)
	}
	return web.NoContent()
}

// denyManaging refuses changes to accounts with more access than the signed-in user.
func denyManaging(r *web.Request, target models.User) *web.Response {
	ok, err := auth.User[models.User](r).MayManage(r, target)
	return denyUnless(ok, err)
}

func denyGranting(r *web.Request, permissions []string) *web.Response {
	ok, err := auth.User[models.User](r).MayGrant(r, permissions...)
	return denyUnless(ok, err)
}

func denyUnless(ok bool, err error) *web.Response {
	if err != nil {
		return web.Fail(err)
	}
	if !ok {
		return ErrorJSON(http.StatusForbidden, "You can't give or change access that you don't have yourself.")
	}
	return nil
}

// --- Roles ---

type rolePayload struct {
	Handle      string   `json:"handle"`
	Title       string   `json:"title"`
	Permissions []string `json:"permissions"`
}

func (c *UsersController) IndexRoles(r *web.Request) *web.Response {
	roles, err := model.Query[models.Role]().OrderBy("title").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	return Envelope(roles)
}

func (c *UsersController) StoreRole(r *web.Request) *web.Response {
	in, err := r.Bind[rolePayload]()
	if err != nil {
		return web.Fail(err)
	}
	in.Title = strings.TrimSpace(in.Title)
	in.Handle = ensureHandle(in.Handle, in.Title)
	if in.Handle == "" || in.Title == "" {
		return ErrorJSON(http.StatusUnprocessableEntity, "handle and title are required")
	}
	role := models.Role{Handle: in.Handle, Title: in.Title, Permissions: db.NewJSON(uniqueStrings(in.Permissions))}
	if denied := denyGranting(r, role.Permissions.V); denied != nil {
		return denied
	}
	if err := model.Create(r, &role); err != nil {
		return web.Fail(err)
	}
	return CreatedEnvelope(role)
}

func (c *UsersController) UpdateRole(r *web.Request) *web.Response {
	role, err := model.Query[models.Role]().WhereEq("handle", r.PathValue("role")).First(r)
	if err != nil {
		return web.Fail(err)
	}
	in, err := r.Bind[rolePayload]()
	if err != nil {
		return web.Fail(err)
	}
	if denied := denyGranting(r, slices.Concat(role.Permissions.V, in.Permissions)); denied != nil {
		return denied
	}
	vals := db.Values{}
	if strings.TrimSpace(in.Title) != "" {
		vals["title"] = strings.TrimSpace(in.Title)
	}
	if in.Permissions != nil {
		vals["permissions"] = db.NewJSON(uniqueStrings(in.Permissions))
	}
	if err := model.Update(r, &role, vals); err != nil {
		return web.Fail(err)
	}
	return Envelope(role)
}

func (c *UsersController) DestroyRole(r *web.Request) *web.Response {
	role, err := model.Query[models.Role]().WhereEq("handle", r.PathValue("role")).First(r)
	if err != nil {
		return web.Fail(err)
	}
	if denied := denyGranting(r, role.Permissions.V); denied != nil {
		return denied
	}
	if err := model.Delete(r, &role); err != nil {
		return web.Fail(err)
	}
	return web.NoContent()
}

// --- Groups ---

type groupPayload struct {
	Handle string   `json:"handle"`
	Title  string   `json:"title"`
	Roles  []string `json:"roles"`
}

func (c *UsersController) IndexGroups(r *web.Request) *web.Response {
	groups, err := model.Query[models.Group]().OrderBy("title").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	return Envelope(groups)
}

func (c *UsersController) StoreGroup(r *web.Request) *web.Response {
	in, err := r.Bind[groupPayload]()
	if err != nil {
		return web.Fail(err)
	}
	in.Title = strings.TrimSpace(in.Title)
	in.Handle = ensureHandle(in.Handle, in.Title)
	if in.Handle == "" || in.Title == "" {
		return ErrorJSON(http.StatusUnprocessableEntity, "handle and title are required")
	}
	group := models.Group{Handle: in.Handle, Title: in.Title, Roles: db.NewJSON(uniqueStrings(in.Roles))}
	if denied := denyManaging(r, models.User{Roles: group.Roles}); denied != nil {
		return denied
	}
	if err := model.Create(r, &group); err != nil {
		return web.Fail(err)
	}
	return CreatedEnvelope(group)
}

func (c *UsersController) UpdateGroup(r *web.Request) *web.Response {
	group, err := model.Query[models.Group]().WhereEq("handle", r.PathValue("group")).First(r)
	if err != nil {
		return web.Fail(err)
	}
	in, err := r.Bind[groupPayload]()
	if err != nil {
		return web.Fail(err)
	}
	if denied := denyManaging(r, models.User{Roles: db.NewJSON(slices.Concat(group.Roles.V, in.Roles))}); denied != nil {
		return denied
	}
	vals := db.Values{}
	if strings.TrimSpace(in.Title) != "" {
		vals["title"] = strings.TrimSpace(in.Title)
	}
	if in.Roles != nil {
		vals["roles"] = db.NewJSON(uniqueStrings(in.Roles))
	}
	if err := model.Update(r, &group, vals); err != nil {
		return web.Fail(err)
	}
	return Envelope(group)
}

func (c *UsersController) DestroyGroup(r *web.Request) *web.Response {
	group, err := model.Query[models.Group]().WhereEq("handle", r.PathValue("group")).First(r)
	if err != nil {
		return web.Fail(err)
	}
	if denied := denyManaging(r, models.User{Roles: group.Roles}); denied != nil {
		return denied
	}
	if err := model.Delete(r, &group); err != nil {
		return web.Fail(err)
	}
	return web.NoContent()
}

// --- API Token Issuance ---

func (c *UsersController) StoreToken(r *web.Request) *web.Response {
	user := auth.User[models.User](r)
	if user == nil {
		return web.Fail(auth.ErrUnauthenticated)
	}
	var in struct {
		Name   string   `json:"name"`
		Scopes []string `json:"scopes"`
	}
	if err := r.BindInto(&in); err != nil {
		return web.Fail(err)
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = "API Token"
	}
	var opts []auth.TokenOption
	if len(in.Scopes) > 0 {
		opts = append(opts, auth.WithScopes(in.Scopes...))
	}
	tok, err := auth.CreateToken(r, user, name, opts...)
	if err != nil {
		return web.Fail(err)
	}
	return CreatedEnvelope(map[string]any{
		"token":            tok.Token,
		"plain_text_token": tok.PlainText(),
	})
}
