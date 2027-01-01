package models

import (
	"context"
	"slices"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/model"
)

// User represents a CMS user stored in cms_users, compatible with Statamic's
// user data model and Laravel Go's auth.Authenticatable interface.
type User struct {
	model.Model

	ID              string                  `json:"id" db:",uuid"`
	Name            string                  `json:"name"`
	Email           string                  `json:"email"`
	EmailVerifiedAt *time.Time              `json:"email_verified_at"`
	Password        string                  `json:"-"`
	Super           bool                    `json:"super" db:",default"`
	Avatar          *string                 `json:"avatar"`
	Roles           db.JSON[[]string]       `json:"roles"`
	Groups          db.JSON[[]string]       `json:"groups"`
	Preferences     db.JSON[map[string]any] `json:"preferences"`
	Data            db.JSON[map[string]any] `json:"data"`
	LastLogin       *time.Time              `json:"last_login"`
	RememberToken   *string                 `json:"-"`
	// TwoFactor is set when the user signs in with a code as well.
	TwoFactor *crypt.Encrypted[auth.TwoFactorCredentials] `json:"-"`
	CreatedAt time.Time                                   `json:"created_at"`
	UpdatedAt time.Time                                   `json:"updated_at"`
}

func (User) TableName() string { return "cms_users" }

func (u User) AuthIdentifier() string { return u.ID }
func (u User) AuthPassword() string   { return u.Password }
func (u User) AuthRememberToken() string {
	if u.RememberToken == nil {
		return ""
	}
	return *u.RememberToken
}

// TwoFactorAccount names the account in an authenticator app.
func (u User) TwoFactorAccount() string { return u.Email }

// TwoFactorCredentials returns nil for users without two-factor authentication.
func (u User) TwoFactorCredentials() *auth.TwoFactorCredentials {
	if u.TwoFactor == nil {
		return nil
	}
	return &u.TwoFactor.Value
}

// EffectiveRoles returns the deduplicated list of role handles granted directly
// or inherited via the user's groups.
func (u User) EffectiveRoles(ctx context.Context) ([]string, error) {
	roles := slices.Clone(u.Roles.V)
	if len(u.Groups.V) > 0 {
		groups, err := model.Query[Group]().WhereIn("handle", u.Groups.V).Get(ctx)
		if err != nil {
			return nil, err
		}
		for _, g := range groups {
			roles = append(roles, g.Roles.V...)
		}
	}
	slices.Sort(roles)
	return slices.Compact(roles), nil
}

// Permissions returns everything the user's roles and groups allow. It doesn't
// reflect Super, which allows everything.
func (u User) Permissions(ctx context.Context) ([]string, error) {
	handles, err := u.EffectiveRoles(ctx)
	if err != nil {
		return nil, err
	}
	return rolePermissions(ctx, handles)
}

func rolePermissions(ctx context.Context, handles []string) ([]string, error) {
	if len(handles) == 0 {
		return nil, nil
	}
	roles, err := model.Query[Role]().WhereIn("handle", handles).Get(ctx)
	if err != nil {
		return nil, err
	}
	var permissions []string
	for _, r := range roles {
		permissions = append(permissions, r.Permissions.V...)
	}
	return permissions, nil
}

// HasPermission checks whether the user is a super admin or holds a role granting permission.
func (u User) HasPermission(ctx context.Context, permission string) (bool, error) {
	return u.MayGrant(ctx, permission)
}

// MayGrant reports whether the user holds every one of the permissions. Nobody
// can give others more access than they have themselves.
func (u User) MayGrant(ctx context.Context, permissions ...string) (bool, error) {
	if u.Super {
		return true, nil
	}
	own, err := u.Permissions(ctx)
	if err != nil {
		return false, err
	}
	if slices.Contains(own, "super") || slices.Contains(own, "*") {
		return true, nil
	}
	for _, permission := range permissions {
		if !slices.Contains(own, permission) {
			return false, nil
		}
	}
	return true, nil
}

// MayManage reports whether the user may create, change or delete an account
// with other's access.
func (u User) MayManage(ctx context.Context, other User) (bool, error) {
	if u.Super {
		return true, nil
	}
	if other.Super {
		return false, nil
	}
	permissions, err := other.Permissions(ctx)
	if err != nil {
		return false, err
	}
	return u.MayGrant(ctx, permissions...)
}

// Role represents a Statamic-compatible CMS role with permission handles.
type Role struct {
	model.Model

	ID          int64             `json:"id"`
	Handle      string            `json:"handle"`
	Title       string            `json:"title"`
	Permissions db.JSON[[]string] `json:"permissions"`
	CreatedAt   time.Time         `json:"created_at"`
	UpdatedAt   time.Time         `json:"updated_at"`
}

func (Role) TableName() string { return "cms_roles" }

// Group represents a Statamic-compatible CMS user group mapping to roles.
type Group struct {
	model.Model

	ID        int64             `json:"id"`
	Handle    string            `json:"handle"`
	Title     string            `json:"title"`
	Roles     db.JSON[[]string] `json:"roles"`
	CreatedAt time.Time         `json:"created_at"`
	UpdatedAt time.Time         `json:"updated_at"`
}

func (Group) TableName() string { return "cms_groups" }

// ResetTwoFactor turns two-factor authentication off for someone who can't.
func ResetTwoFactor(ctx context.Context, user *User) error {
	return model.Update(ctx, user, db.Values{"two_factor": (*crypt.Encrypted[auth.TwoFactorCredentials])(nil)})
}
