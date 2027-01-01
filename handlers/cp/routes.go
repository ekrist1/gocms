package cp

import (
	"go.laravel.com/auth"
	"go.laravel.com/head"
	"go.laravel.com/routing"

	"github.com/ekrist1/gocms/middleware"
)

// RegisterRoutes mounts the Control Panel routes under c.CPPrefix on Laravel Go's web router.
func (c *Controller) RegisterRoutes(route *routing.Router) {
	cpRouter := route.Prefix(c.CPPrefix).
		WithHead(head.Head{Robots: "noindex, nofollow"}).
		Name("cms.cp.")

	// Public CP login route (also named "login" so auth.Authenticate redirects guests here)
	route.Get(c.CPPrefix+"/login", c.LoginForm).Name("login")
	cpRouter.Post("/login", c.Login).Name("login.store")

	// Authenticated Control Panel routes
	cpRouter.Middleware(auth.Authenticate{}, middleware.RequirePermission{Permission: "access cp"}).Group(func(r *routing.Router) {
		r.Get("/", c.Dashboard).Name("dashboard")
		r.Post("/logout", c.Logout).Name("logout")

		// Collections & Entries
		r.Get("/collections", c.CollectionsIndex).Name("collections.index")
		r.Post("/collections", c.CollectionStore).Middleware(middleware.RequirePermission{Permission: "configure collections"}).Name("collections.store")
		r.Get("/collections/{collection}", c.EntriesIndex).Name("entries.index")
		r.Post("/collections/{collection}/settings", c.CollectionSettings).Middleware(middleware.RequirePermission{Permission: "configure collections"}).Name("collections.settings")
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
		r.Post("/taxonomies/{taxonomy}/terms", c.TermStore).Middleware(middleware.RequirePermission{Permission: "edit terms"}).Name("terms.store")
		r.Post("/taxonomies/{taxonomy}/terms/{term}", c.TermStore).Middleware(middleware.RequirePermission{Permission: "edit terms"}).Name("terms.update")
		r.Post("/taxonomies/{taxonomy}/terms/{term}/delete", c.TermDelete).Middleware(middleware.RequirePermission{Permission: "delete terms"}).Name("terms.delete")

		// Globals
		r.Get("/globals", c.GlobalsIndex).Name("globals.index")
		r.Post("/globals", c.GlobalStore).Middleware(middleware.RequirePermission{Permission: "configure globals"}).Name("globals.store")
		r.Post("/globals/{global}", c.GlobalSave).Middleware(middleware.RequirePermission{Permission: "edit globals"}).Name("globals.save")

		// Blueprints & Fieldsets
		r.Get("/blueprints", c.BlueprintsIndex).Name("blueprints.index")
		r.Post("/blueprints", c.BlueprintSave).Middleware(middleware.RequirePermission{Permission: "configure blueprints"}).Name("blueprints.save")

		// Assets
		r.Get("/assets", c.AssetsIndex).Name("assets.index")
		r.Post("/assets/upload", c.AssetUpload).Middleware(middleware.RequirePermission{Permission: "upload assets"}).Name("assets.upload")
		r.Post("/assets/{asset}", c.AssetSave).Middleware(middleware.RequirePermission{Permission: "edit assets"}).Name("assets.save")
		r.Post("/assets/{asset}/delete", c.AssetDelete).Middleware(middleware.RequirePermission{Permission: "delete assets"}).Name("assets.delete")

		// Users & API Tokens
		r.Get("/users", c.UsersIndex).Middleware(middleware.RequirePermission{Permission: "view users"}).Name("users.index")
		r.Post("/users", c.UserStore).Middleware(middleware.RequirePermission{Permission: "create users"}).Name("users.store")
		r.Post("/tokens", c.TokenStore).Name("tokens.store")

		// SEO & Redirects
		r.Get("/seo", c.SEOIndex).Name("seo.index")
		r.Post("/seo", c.SEOSave).Middleware(middleware.RequirePermission{Permission: "manage seo"}).Name("seo.save")
		r.Get("/redirects", c.RedirectsIndex).Name("redirects.index")
		r.Post("/redirects", c.RedirectStore).Middleware(middleware.RequirePermission{Permission: "manage redirects"}).Name("redirects.store")
		r.Post("/redirects/{redirect}", c.RedirectStore).Middleware(middleware.RequirePermission{Permission: "manage redirects"}).Name("redirects.update")
		r.Post("/redirects/{redirect}/delete", c.RedirectDelete).Middleware(middleware.RequirePermission{Permission: "manage redirects"}).Name("redirects.delete")
	})
}
