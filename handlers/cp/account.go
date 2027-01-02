package cp

import (
	"errors"
	"html/template"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/models"
	"github.com/ekrist1/gocms/panel"
)

// --- Signing in ---

// signInPage has no LayoutData, because nobody is signed in yet.
func (c *Controller) signInPage(r *web.Request, code bool) *web.Response {
	message, _ := r.Session().Value[string]("cms_error")
	return web.View("cms::cp.login", map[string]any{
		"SiteName":       c.SiteName,
		"CPPrefix":       c.CPPrefix,
		"UISDK":          c.UISDK,
		"UISDKScriptURL": c.UISDKScriptURL,
		"UISDKStyleURL":  c.UISDKStyleURL,
		"ErrorMsg":       message,
		"Code":           code,
	}).WithHeader("Cache-Control", "no-store")
}

// inputMessage returns what to tell about input that was refused.
func inputMessage(err error) (string, bool) {
	invalid, ok := errors.AsType[*web.InputError](err)
	if !ok || len(invalid.Fields) == 0 || len(invalid.Fields[0].Messages) == 0 {
		return "", false
	}
	return invalid.Fields[0].Messages[0], true
}

func (c *Controller) LoginForm(r *web.Request) *web.Response {
	if auth.Check(r) {
		return web.Redirect(c.CPPrefix + "/")
	}
	return c.signInPage(r, false)
}

func (c *Controller) Login(r *web.Request) *web.Response {
	var form struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		Remember bool   `json:"remember"`
	}
	if err := r.BindInto(&form); err != nil {
		c.flashError(r, "Please enter a valid email and password.")
		return web.Redirect(c.CPPrefix + "/login")
	}
	err := auth.Attempt(r, strings.ToLower(strings.TrimSpace(form.Email)), form.Password, form.Remember)
	if errors.Is(err, auth.ErrTwoFactorRequired) {
		return web.Redirect(c.CPPrefix + "/login/code")
	}
	if message, refused := inputMessage(err); refused {
		c.flashError(r, message)
		return web.Redirect(c.CPPrefix + "/login")
	}
	if err != nil {
		return web.Fail(err)
	}
	return c.signedIn(r)
}

// CodeForm asks for the second factor, after the password was right.
func (c *Controller) CodeForm(r *web.Request) *web.Response {
	user, err := auth.ChallengedUser[models.User](r)
	if err != nil {
		return web.Fail(err)
	}
	if user == nil {
		return web.Redirect(c.CPPrefix + "/login")
	}
	return c.signInPage(r, true)
}

func (c *Controller) Code(r *web.Request) *web.Response {
	err := auth.CompleteTwoFactorChallenge(r, codeFrom(r))
	if errors.Is(err, auth.ErrUnauthenticated) {
		c.flashError(r, "That took too long. Sign in again.")
		return web.Redirect(c.CPPrefix + "/login")
	}
	if message, refused := inputMessage(err); refused {
		c.flashError(r, message)
		return web.Redirect(c.CPPrefix + "/login/code")
	}
	if err != nil {
		return web.Fail(err)
	}
	return c.signedIn(r)
}

func codeFrom(r *web.Request) string {
	var form struct {
		Code string `json:"code"`
	}
	_ = r.BindInto(&form) // an empty code is refused like a wrong one
	return strings.TrimSpace(form.Code)
}

func (c *Controller) signedIn(r *web.Request) *web.Response {
	if u := auth.User[models.User](r); u != nil {
		now := time.Now().UTC()
		if err := model.Update(r, u, db.Values{"last_login": &now}); err != nil {
			return web.Fail(err)
		}
	}
	if intended, ok := r.Session().Pull[string](intendedKey); ok {
		return web.Redirect(intended)
	}
	return web.Redirect(c.CPPrefix + "/")
}

func (c *Controller) Logout(r *web.Request) *web.Response {
	if err := auth.Logout(r); err != nil {
		return web.Fail(err)
	}
	return web.Redirect(c.CPPrefix + "/login")
}

// --- Account ---

type AccountPage struct {
	LayoutData
	// QR and Key are set while two-factor authentication is being set up.
	QR  template.HTML
	Key string
	// Codes are shown once after they are made. CodesLeft is how many are unused.
	Codes     []string
	CodesLeft int
}

// Account is where people look after their own sign-in.
func (c *Controller) Account(r *web.Request) *web.Response {
	page := AccountPage{LayoutData: c.layout(r, "Your account")}
	if credentials := page.User.TwoFactorCredentials(); credentials != nil {
		page.CodesLeft = len(credentials.RecoveryCodes())
		if show, _ := r.Session().Value[bool](panel.ShowCodes); show {
			page.Codes = credentials.RecoveryCodes()
		}
	} else {
		setup, err := auth.PendingTwoFactorSetup(r)
		if err != nil {
			return web.Fail(err)
		}
		if setup != nil {
			svg, err := setup.QRCodeSVG()
			if err != nil {
				return web.Fail(err)
			}
			page.QR, page.Key = template.HTML(svg), setup.Secret()
		}
	}
	return web.View("cms::cp.account", page).WithHeader("Cache-Control", "no-store")
}

// confirmed runs change if the password in the form is right. Someone who finds
// an open browser shouldn't be able to change how its owner signs in.
func (c *Controller) confirmed(change func(r *web.Request) error, message string, showCodes bool) web.Handler {
	return func(r *web.Request) *web.Response {
		var form struct {
			Password string `json:"password"`
		}
		if err := r.BindInto(&form); err != nil {
			return web.Fail(err)
		}
		if !auth.CheckPassword(r, form.Password) {
			c.flashError(r, "That isn’t your password.")
			return web.Redirect(c.CPPrefix + "/account")
		}
		return c.changed(r, change(r), message, showCodes)
	}
}

func (c *Controller) changed(r *web.Request, err error, message string, showCodes bool) *web.Response {
	if problem, refused := inputMessage(err); refused {
		c.flashError(r, problem)
	} else if err != nil {
		return web.Fail(err)
	} else {
		if message != "" {
			c.flash(r, message)
		}
		if showCodes {
			r.Session().Flash(panel.ShowCodes, true)
		}
	}
	return web.Redirect(c.CPPrefix + "/account")
}

// TwoFactorConfirm turns it on once the app shows the right code.
func (c *Controller) TwoFactorConfirm(r *web.Request) *web.Response {
	return c.changed(r, auth.ConfirmTwoFactor(r, codeFrom(r)), "Two-factor sign-in is on.", true)
}

// TwoFactorCancel stops a setup that wasn't finished. It changes nothing for
// someone who already uses codes.
func (c *Controller) TwoFactorCancel(r *web.Request) *web.Response {
	if auth.HasTwoFactor(auth.User[models.User](r)) {
		return web.Redirect(c.CPPrefix + "/account")
	}
	return c.changed(r, auth.DisableTwoFactor(r), "", false)
}

// UserTwoFactorReset lets an administrator help someone who lost their phone and
// recovery codes.
func (c *Controller) UserTwoFactorReset(r *web.Request) *web.Response {
	user, err := model.Find[models.User](r, r.PathValue("user"))
	if err != nil {
		return web.Fail(err)
	}
	editor := auth.User[models.User](r)
	if editor.ID == user.ID {
		return web.Redirect(c.CPPrefix + "/account")
	}
	if ok, err := editor.MayManage(r, user); err != nil {
		return web.Fail(err)
	} else if !ok {
		c.flashError(r, notYourAccess)
		return web.Redirect(c.CPPrefix + "/users")
	}
	if err := models.ResetTwoFactor(r, &user); err != nil {
		return web.Fail(err)
	}
	c.flash(r, "Two-factor sign-in is off for "+user.Name+". Ask them to set it up again.")
	return web.Redirect(c.CPPrefix + "/users")
}
