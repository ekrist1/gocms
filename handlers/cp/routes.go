package cp

import (
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/head"
	fw "go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/middleware"
)

// RegisterRoutes mounts the Control Panel routes under c.CPPrefix on Laravel Go's web router.
func (c *Controller) RegisterRoutes(route *routing.Router) {
	cpRouter := route.Prefix(c.CPPrefix).
		Without(fw.ValidateCSRFToken{}). // it runs in c.Session
		Middleware(c.Session).
		WithHead(head.Head{Robots: "noindex, nofollow"}).
		Name("cms.cp.")

	// These names leave "login" to the application.
	cpRouter.Get("/login", c.LoginForm).Name("login")
	cpRouter.Post("/login", c.Login).Name("login.store")
	cpRouter.Get("/login/code", c.CodeForm).Name("login.code")
	cpRouter.Post("/login/code", c.Code).Name("login.code.store")

	// Authenticated Control Panel routes
	cpRouter.Middleware(web.MiddlewareFunc(c.requireUser), middleware.RequirePermission{Permission: "access cp"}, c.Panel.Guard()).Group(func(r *routing.Router) {
		r.Get("/", c.Dashboard).Name("dashboard")
		r.Post("/logout", c.Logout).Name("logout")

		// The user's own sign-in. Passwords and codes can't be guessed at speed.
		r.Get("/account", c.Account).Name("account")
		account := r.Middleware(fw.ThrottlePerMinute(10).WithBucket("cms-account"))
		account.Post("/account/two-factor", c.confirmed(auth.EnableTwoFactor, "", false)).Name("account.two-factor")
		account.Post("/account/two-factor/confirm", c.TwoFactorConfirm).Name("account.two-factor.confirm")
		account.Post("/account/two-factor/cancel", c.TwoFactorCancel).Name("account.two-factor.cancel")
		account.Post("/account/two-factor/codes", c.confirmed(auth.RegenerateRecoveryCodes, "Your old recovery codes no longer work.", true)).Name("account.two-factor.codes")
		account.Post("/account/two-factor/off", c.confirmed(auth.DisableTwoFactor, "Two-factor sign-in is off.", false)).Name("account.two-factor.off")

		// Collections & Entries
		r.Get("/collections", c.CollectionsIndex).Name("collections.index")
		r.Post("/collections", c.CollectionStore).Middleware(middleware.RequirePermission{Permission: "configure collections"}).Name("collections.store")
		r.Get("/collections/{collection}", c.EntriesIndex).Name("entries.index")
		r.Post("/collections/{collection}/settings", c.CollectionSettings).Middleware(middleware.RequirePermission{Permission: "configure collections"}).Name("collections.settings")
		r.Post("/collections/{collection}/order", c.EntryOrder).Middleware(middleware.RequirePermission{Permission: "reorder entries"}).Name("entries.order")
		r.Get("/collections/{collection}/create", c.EntryCreate).Name("entries.create")
		r.Post("/collections/{collection}/entries", c.EntrySave).Middleware(middleware.RequirePermission{Permission: "create entries"}).Name("entries.store")
		r.Get("/collections/{collection}/entries/{entry}", c.EntryEdit).Name("entries.edit")
		r.Post("/collections/{collection}/entries/{entry}", c.EntrySave).Middleware(middleware.RequirePermission{Permission: "edit entries"}).Name("entries.update")
		r.Post("/collections/{collection}/entries/{entry}/delete", c.EntryDelete).Middleware(middleware.RequirePermission{Permission: "delete entries"}).Name("entries.delete")

		r.Post("/collections/{collection}/preview", c.EntryPreview).Middleware(middleware.RequirePermission{Permission: "create entries"}).Name("entries.previewNew")
		r.Post("/collections/{collection}/entries/{entry}/preview", c.EntryPreview).Middleware(middleware.RequirePermission{Permission: "edit entries"}).Name("entries.preview")

		// Taxonomies & Terms
		r.Get("/taxonomies", c.TaxonomiesIndex).Name("taxonomies.index")
		r.Post("/taxonomies", c.TaxonomyStore).Middleware(middleware.RequirePermission{Permission: "configure taxonomies"}).Name("taxonomies.store")
		r.Get("/taxonomies/{taxonomy}", c.TermsIndex).Name("terms.index")
		r.Get("/taxonomies/{taxonomy}/create", c.TermCreate).Middleware(middleware.RequirePermission{Permission: "edit terms"}).Name("terms.create")
		r.Get("/taxonomies/{taxonomy}/terms/{term}", c.TermEdit).Middleware(middleware.RequirePermission{Permission: "edit terms"}).Name("terms.edit")
		r.Post("/taxonomies/{taxonomy}/terms", c.TermStore).Middleware(middleware.RequirePermission{Permission: "edit terms"}).Name("terms.store")
		r.Post("/taxonomies/{taxonomy}/terms/{term}", c.TermStore).Middleware(middleware.RequirePermission{Permission: "edit terms"}).Name("terms.update")
		r.Post("/taxonomies/{taxonomy}/terms/{term}/delete", c.TermDelete).Middleware(middleware.RequirePermission{Permission: "delete terms"}).Name("terms.delete")

		// Globals
		r.Get("/globals", c.GlobalsIndex).Name("globals.index")
		r.Post("/globals", c.GlobalStore).Middleware(middleware.RequirePermission{Permission: "configure globals"}).Name("globals.store")
		r.Get("/globals/{global}", c.GlobalEdit).Name("globals.edit")
		r.Post("/globals/{global}", c.GlobalSave).Middleware(middleware.RequirePermission{Permission: "edit globals"}).Name("globals.save")

		// Navigation
		r.Get("/navigation", c.NavigationIndex).Name("navigation.index")
		r.Post("/navigation", c.NavigationStore).Middleware(middleware.RequirePermission{Permission: "configure navigation"}).Name("navigation.store")
		r.Get("/navigation/{navigation}", c.NavigationEdit).Name("navigation.edit")
		r.Post("/navigation/{navigation}", c.NavigationSave).Middleware(middleware.RequirePermission{Permission: "edit navigation"}).Name("navigation.save")
		r.Post("/navigation/{navigation}/settings", c.NavigationSettings).Middleware(middleware.RequirePermission{Permission: "configure navigation"}).Name("navigation.settings")
		r.Post("/navigation/{navigation}/delete", c.NavigationDelete).Middleware(middleware.RequirePermission{Permission: "configure navigation"}).Name("navigation.delete")
		r.Post("/collections/{collection}/actions", c.EntryAction)
		r.Post("/collections/{collection}/entries/{entry}/actions", c.EntryAction)
		r.Get("/finder", c.Finder).Name("finder")
		r.Get("/search", c.SearchIndexes).Middleware(middleware.RequirePermission{Permission: "configure collections"}).Name("search.index")
		r.Post("/search/{index}/rebuild", c.RebuildSearch).Middleware(middleware.RequirePermission{Permission: "configure collections"}).Name("search.rebuild")
		r.Get("/entry-search", c.EntrySearch).Name("entries.search")
		r.Get("/term-search", c.TermSearch).Name("terms.search")

		// Blueprints & Fieldsets
		r.Get("/blueprints", c.BlueprintsIndex).Name("blueprints.index")
		r.Post("/blueprints", c.BlueprintSave).Middleware(middleware.RequirePermission{Permission: "configure blueprints"}).Name("blueprints.save")
		r.Post("/blueprints/sets/{set}/delete", c.SharedSetDelete).Middleware(middleware.RequirePermission{Permission: "configure blueprints"}).Name("blueprints.sets.delete")

		// Assets
		// Storage work on many or large files can take longer than an ordinary page.
		slow := r.Timeout(5 * time.Minute)
		r.Get("/assets", c.AssetsIndex).Name("assets.index")
		r.Get("/assets/browse", c.AssetsBrowse).Name("assets.browse")
		r.Get("/assets/{asset}/usage", c.AssetUsage).Name("assets.usage")
		slow.Limits(web.Limits{Uploads: c.MaxUpload}).Post("/assets/upload", c.AssetUpload).Middleware(middleware.RequirePermission{Permission: "upload assets"}).Name("assets.upload")
		slow.Post("/assets/move", c.AssetsMove).Middleware(middleware.RequirePermission{Permission: "edit assets"}).Name("assets.move")
		slow.Post("/assets/delete", c.AssetsDelete).Middleware(middleware.RequirePermission{Permission: "delete assets"}).Name("assets.delete")
		slow.Post("/assets/{asset}", c.AssetSave).Middleware(middleware.RequirePermission{Permission: "edit assets"}).Name("assets.save")
		r.Post("/asset-folders", c.AssetFolderStore).Middleware(middleware.RequirePermission{Permission: "upload assets"}).Name("assets.folders.store")
		slow.Post("/asset-folders/move", c.AssetFolderMove).Middleware(middleware.RequirePermission{Permission: "edit assets"}).Name("assets.folders.move")
		slow.Post("/asset-folders/delete", c.AssetFolderDelete).Middleware(middleware.RequirePermission{Permission: "delete assets"}).Name("assets.folders.delete")
		r.Post("/asset-containers", c.AssetContainerSave).Middleware(middleware.RequirePermission{Permission: "configure asset containers"}).Name("assets.containers.store")
		r.Post("/asset-containers/{container}", c.AssetContainerSave).Middleware(middleware.RequirePermission{Permission: "configure asset containers"}).Name("assets.containers.update")
		r.Post("/asset-containers/{container}/delete", c.AssetContainerDelete).Middleware(middleware.RequirePermission{Permission: "configure asset containers"}).Name("assets.containers.delete")
		slow.Post("/asset-containers/{container}/sync", c.AssetContainerSync).Middleware(middleware.RequirePermission{Permission: "configure asset containers"}).Name("assets.containers.sync")

		// Users & API Tokens
		r.Get("/users", c.UsersIndex).Middleware(middleware.RequirePermission{Permission: "view users"}).Name("users.index")
		r.Post("/users", c.UserStore).Middleware(middleware.RequirePermission{Permission: "create users"}).Name("users.store")
		r.Post("/users/{user}", c.UserUpdate).Middleware(middleware.RequirePermission{Permission: "edit users"}).Name("users.update")
		r.Post("/users/{user}/two-factor/reset", c.UserTwoFactorReset).Middleware(middleware.RequirePermission{Permission: "edit users"}).Name("users.two-factor.reset")
		r.Get("/roles", c.RolesIndex).Middleware(middleware.RequirePermission{Permission: "edit roles"}).Name("roles.index")
		r.Post("/roles", c.RoleSave).Middleware(middleware.RequirePermission{Permission: "edit roles"}).Name("roles.store")
		r.Get("/roles/{role}", c.RoleEdit).Middleware(middleware.RequirePermission{Permission: "edit roles"}).Name("roles.edit")
		r.Post("/roles/{role}", c.RoleSave).Middleware(middleware.RequirePermission{Permission: "edit roles"}).Name("roles.update")
		r.Post("/roles/{role}/delete", c.RoleDelete).Middleware(middleware.RequirePermission{Permission: "edit roles"}).Name("roles.delete")
		r.Post("/tokens", c.TokenStore).Name("tokens.store")

		// SEO & Redirects

		r.Get("/redirects", c.RedirectsIndex).Name("redirects.index")
		r.Get("/redirects/export", c.ExportRedirects).Middleware(middleware.RequirePermission{Permission: "manage redirects"}).Name("redirects.export")
		r.Post("/redirects/import", c.ImportRedirects).Middleware(middleware.RequirePermission{Permission: "manage redirects"}).Name("redirects.import")
		r.Post("/redirects", c.RedirectStore).Middleware(middleware.RequirePermission{Permission: "manage redirects"}).Name("redirects.store")
		r.Post("/redirects/{redirect}", c.RedirectStore).Middleware(middleware.RequirePermission{Permission: "manage redirects"}).Name("redirects.update")
		r.Post("/redirects/{redirect}/delete", c.RedirectDelete).Middleware(middleware.RequirePermission{Permission: "manage redirects"}).Name("redirects.delete")

		// Pages from other packages
		c.Panel.Mount(r)
	})
}
