package api

import (
	"go.laravel.com/auth"
	fw "go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/middleware"
)

// RouteConfig configures how the CMS REST API routes are mounted.
type RouteConfig struct {
	SiteName    string
	Prefix      string
	DefaultSite string
	DefaultDisk string
	PublicRead  bool
	MaxUpload   int64
	// Access checks the rules and groups that someone chose.
	Access AccessCheck
	// TokenPrefix starts each API token.
	TokenPrefix string
}

// RegisterRoutes mounts the full Statamic-compatible REST API on Laravel Go's API router.
func RegisterRoutes(route *routing.Router, cfg RouteConfig) {
	cols := &CollectionsController{DefaultSite: cfg.DefaultSite, Access: cfg.Access}
	tax := &TaxonomiesController{DefaultSite: cfg.DefaultSite}
	globs := &GlobalsController{DefaultSite: cfg.DefaultSite}
	navs := &NavigationController{DefaultSite: cfg.DefaultSite}
	bps := &BlueprintsController{}
	ast := &AssetsController{DefaultDisk: cfg.DefaultDisk, Access: cfg.Access}
	usr := &UsersController{TokenPrefix: cfg.TokenPrefix}
	seoCtrl := &SEOController{DefaultSite: cfg.DefaultSite, SiteName: cfg.SiteName}

	// These tokens are GoCMS's own. The application can have others for its users.
	base := route.Prefix(cfg.Prefix).Name("cms.api.").JSON().Middleware(auth.Via(tokenUser).Optional())

	// Content read routes (optionally public for published content, like Statamic Content API)
	readRouter := base
	if !cfg.PublicRead {
		readRouter = base.Middleware(auth.Authenticate{})
	}
	readRouter.Group(func(r *routing.Router) {
		r.Get("/search/{index}", searchIndex).Middleware(fw.ThrottlePerMinute(60).WithBucket("cms-search")).Name("search")
		r.Get("/collections/{collection}/entries", cols.IndexEntries).Name("entries.index")
		r.Get("/collections/{collection}/entries/{entry}", cols.ShowEntry).Name("entries.show")
		r.Get("/collections/{collection}/tree", cols.ShowTree).Name("collections.tree.show")

		r.Get("/taxonomies/{taxonomy}/terms", tax.IndexTerms).Name("terms.index")
		r.Get("/taxonomies/{taxonomy}/terms/{term}", tax.ShowTerm).Name("terms.show")

		r.Get("/navigation", navs.IndexNavigation).Name("navigation.index")
		r.Get("/navigation/{navigation}", navs.ShowNavigation).Name("navigation.show")

		r.Get("/collections/{collection}/entries/{entry}/seo", seoCtrl.EntrySEO).Name("entries.seo")
		r.Get("/taxonomies/{taxonomy}/terms/{term}/seo", seoCtrl.TermSEO).Name("terms.seo")
	})

	// Authenticated write routes & user/role/group management
	base.Middleware(auth.Authenticate{}).Group(func(r *routing.Router) {
		r.Get("/collections", cols.IndexCollections).Middleware(middleware.RequirePermission{Permission: "access cp"}).Name("collections.index")
		r.Get("/collections/{collection}", cols.ShowCollection).Middleware(middleware.RequirePermission{Permission: "access cp"}).Name("collections.show")
		r.Get("/taxonomies", tax.IndexTaxonomies).Middleware(middleware.RequirePermission{Permission: "access cp"}).Name("taxonomies.index")
		r.Get("/taxonomies/{taxonomy}", tax.ShowTaxonomy).Middleware(middleware.RequirePermission{Permission: "access cp"}).Name("taxonomies.show")
		r.Get("/globals", globs.IndexGlobals).Middleware(middleware.RequirePermission{Permission: "edit globals"}).Name("globals.index")
		r.Get("/globals/{global}", globs.ShowGlobal).Middleware(middleware.RequirePermission{Permission: "edit globals"}).Name("globals.show")
		r.Get("/blueprints", bps.IndexBlueprints).Middleware(middleware.RequirePermission{Permission: "configure blueprints"}).Name("blueprints.index")
		r.Get("/blueprints/{blueprint}", bps.ShowBlueprint).Middleware(middleware.RequirePermission{Permission: "configure blueprints"}).Name("blueprints.show")
		r.Get("/fieldsets", bps.IndexFieldsets).Middleware(middleware.RequirePermission{Permission: "configure blueprints"}).Name("fieldsets.index")
		r.Get("/fieldsets/{fieldset}", bps.ShowFieldset).Middleware(middleware.RequirePermission{Permission: "configure blueprints"}).Name("fieldsets.show")
		r.Get("/sets", bps.IndexSets).Middleware(middleware.RequirePermission{Permission: "configure blueprints"}).Name("sets.index")
		r.Get("/sets/{set}", bps.ShowSet).Middleware(middleware.RequirePermission{Permission: "configure blueprints"}).Name("sets.show")
		r.Get("/assets/containers", ast.IndexContainers).Middleware(middleware.RequirePermission{Permission: "access cp"}).Name("assets.containers.index")
		r.Get("/assets/containers/{container}", ast.ShowContainer).Middleware(middleware.RequirePermission{Permission: "access cp"}).Name("assets.containers.show")
		r.Get("/assets/{container}", ast.IndexAssets).Middleware(middleware.RequirePermission{Permission: "access cp"}).Name("assets.index")
		r.Get("/assets/{container}/{path...}", ast.ShowAsset).Middleware(middleware.RequirePermission{Permission: "access cp"}).Name("assets.show")
		r.Get("/seo", seoCtrl.IndexSEO).Middleware(middleware.RequirePermission{Permission: "manage seo"}).Name("seo.index")
		r.Get("/seo/{handle}", seoCtrl.ShowSEO).Middleware(middleware.RequirePermission{Permission: "manage seo"}).Name("seo.show")
		r.Get("/redirects", seoCtrl.IndexRedirects).Middleware(middleware.RequirePermission{Permission: "manage redirects"}).Name("redirects.index")
		r.Get("/redirects/{redirect}", seoCtrl.ShowRedirect).Middleware(middleware.RequirePermission{Permission: "manage redirects"}).Name("redirects.show")
		r.Get("/me", usr.Me).Name("me")
		r.Post("/tokens", usr.StoreToken).Name("tokens.store")

		// Collections & Entries
		r.Post("/collections", cols.StoreCollection).Middleware(middleware.RequirePermission{Permission: "configure collections"}).Name("collections.store")
		r.Put("/collections/{collection}", cols.UpdateCollection).Middleware(middleware.RequirePermission{Permission: "configure collections"}).Name("collections.update")
		r.Delete("/collections/{collection}", cols.DestroyCollection).Middleware(middleware.RequirePermission{Permission: "configure collections"}).Name("collections.destroy")
		r.Put("/collections/{collection}/tree", cols.UpdateTree).Middleware(middleware.RequirePermission{Permission: "reorder entries"}).Name("collections.tree.update")

		r.Post("/collections/{collection}/entries", cols.StoreEntry).Middleware(middleware.RequirePermission{Permission: "create entries"}).Name("entries.store")
		r.Put("/collections/{collection}/entries/{entry}", cols.UpdateEntry).Middleware(middleware.RequirePermission{Permission: "edit entries"}).Name("entries.update")
		r.Patch("/collections/{collection}/entries/{entry}", cols.UpdateEntry).Middleware(middleware.RequirePermission{Permission: "edit entries"}).Name("entries.patch")
		r.Delete("/collections/{collection}/entries/{entry}", cols.DestroyEntry).Middleware(middleware.RequirePermission{Permission: "delete entries"}).Name("entries.destroy")

		// Taxonomies & Terms
		r.Post("/taxonomies", tax.StoreTaxonomy).Middleware(middleware.RequirePermission{Permission: "configure taxonomies"}).Name("taxonomies.store")
		r.Put("/taxonomies/{taxonomy}", tax.UpdateTaxonomy).Middleware(middleware.RequirePermission{Permission: "configure taxonomies"}).Name("taxonomies.update")
		r.Delete("/taxonomies/{taxonomy}", tax.DestroyTaxonomy).Middleware(middleware.RequirePermission{Permission: "configure taxonomies"}).Name("taxonomies.destroy")

		r.Post("/taxonomies/{taxonomy}/terms", tax.StoreTerm).Middleware(middleware.RequirePermission{Permission: "edit terms"}).Name("terms.store")
		r.Put("/taxonomies/{taxonomy}/terms/{term}", tax.UpdateTerm).Middleware(middleware.RequirePermission{Permission: "edit terms"}).Name("terms.update")
		r.Patch("/taxonomies/{taxonomy}/terms/{term}", tax.UpdateTerm).Middleware(middleware.RequirePermission{Permission: "edit terms"}).Name("terms.patch")
		r.Delete("/taxonomies/{taxonomy}/terms/{term}", tax.DestroyTerm).Middleware(middleware.RequirePermission{Permission: "delete terms"}).Name("terms.destroy")

		// Globals
		r.Post("/globals", globs.StoreGlobal).Middleware(middleware.RequirePermission{Permission: "configure globals"}).Name("globals.store")
		r.Put("/globals/{global}", globs.UpdateGlobal).Middleware(middleware.RequirePermission{Permission: "edit globals"}).Name("globals.update")
		r.Patch("/globals/{global}", globs.UpdateGlobal).Middleware(middleware.RequirePermission{Permission: "edit globals"}).Name("globals.patch")
		r.Delete("/globals/{global}", globs.DestroyGlobal).Middleware(middleware.RequirePermission{Permission: "configure globals"}).Name("globals.destroy")

		// Navigation
		r.Post("/navigation", navs.StoreNavigation).Middleware(middleware.RequirePermission{Permission: "configure navigation"}).Name("navigation.store")
		r.Put("/navigation/{navigation}", navs.UpdateNavigation).Middleware(middleware.RequirePermission{Permission: "edit navigation"}).Name("navigation.update")
		r.Delete("/navigation/{navigation}", navs.DestroyNavigation).Middleware(middleware.RequirePermission{Permission: "configure navigation"}).Name("navigation.destroy")

		// Blueprints & Fieldsets
		r.Post("/blueprints", bps.StoreBlueprint).Middleware(middleware.RequirePermission{Permission: "configure blueprints"}).Name("blueprints.store")
		r.Put("/blueprints/{blueprint}", bps.UpdateBlueprint).Middleware(middleware.RequirePermission{Permission: "configure blueprints"}).Name("blueprints.update")
		r.Delete("/blueprints/{blueprint}", bps.DestroyBlueprint).Middleware(middleware.RequirePermission{Permission: "configure blueprints"}).Name("blueprints.destroy")

		r.Post("/fieldsets", bps.StoreFieldset).Middleware(middleware.RequirePermission{Permission: "configure blueprints"}).Name("fieldsets.store")
		r.Put("/fieldsets/{fieldset}", bps.UpdateFieldset).Middleware(middleware.RequirePermission{Permission: "configure blueprints"}).Name("fieldsets.update")
		r.Delete("/fieldsets/{fieldset}", bps.DestroyFieldset).Middleware(middleware.RequirePermission{Permission: "configure blueprints"}).Name("fieldsets.destroy")

		r.Post("/sets", bps.StoreSet).Middleware(middleware.RequirePermission{Permission: "configure blueprints"}).Name("sets.store")
		r.Put("/sets/{set}", bps.UpdateSet).Middleware(middleware.RequirePermission{Permission: "configure blueprints"}).Name("sets.update")
		r.Delete("/sets/{set}", bps.DestroySet).Middleware(middleware.RequirePermission{Permission: "configure blueprints"}).Name("sets.destroy")

		// Assets
		r.Post("/assets/containers", ast.StoreContainer).Middleware(middleware.RequirePermission{Permission: "configure asset containers"}).Name("assets.containers.store")
		r.Put("/assets/containers/{container}", ast.UpdateContainer).Middleware(middleware.RequirePermission{Permission: "configure asset containers"}).Name("assets.containers.update")
		r.Delete("/assets/containers/{container}", ast.DestroyContainer).Middleware(middleware.RequirePermission{Permission: "configure asset containers"}).Name("assets.containers.destroy")

		r.Limits(web.Limits{Uploads: cfg.MaxUpload}).Post("/assets/{container}", ast.UploadAsset).Middleware(middleware.RequirePermission{Permission: "upload assets"}).Name("assets.upload")
		r.Post("/assets/{container}/presign", ast.PresignAsset).Middleware(middleware.RequirePermission{Permission: "upload assets"}).Name("assets.presign")
		r.Post("/assets/{container}/sync", ast.SyncAssets).Middleware(middleware.RequirePermission{Permission: "upload assets"}).Name("assets.sync")
		r.Put("/assets/{container}/{path...}", ast.UpdateAsset).Middleware(middleware.RequirePermission{Permission: "edit assets"}).Name("assets.update")
		r.Delete("/assets/{container}/{path...}", ast.DestroyAsset).Middleware(middleware.RequirePermission{Permission: "delete assets"}).Name("assets.destroy")

		// Users, Roles, Groups (always require auth)
		r.Get("/users", usr.IndexUsers).Middleware(middleware.RequirePermission{Permission: "view users"}).Name("users.index")
		r.Get("/users/{user}", usr.ShowUser).Middleware(middleware.RequirePermission{Permission: "view users"}).Name("users.show")
		r.Post("/users", usr.StoreUser).Middleware(middleware.RequirePermission{Permission: "create users"}).Name("users.store")
		r.Put("/users/{user}", usr.UpdateUser).Middleware(middleware.RequirePermission{Permission: "edit users"}).Name("users.update")
		r.Patch("/users/{user}", usr.UpdateUser).Middleware(middleware.RequirePermission{Permission: "edit users"}).Name("users.patch")
		r.Delete("/users/{user}", usr.DestroyUser).Middleware(middleware.RequirePermission{Permission: "delete users"}).Name("users.destroy")

		r.Get("/roles", usr.IndexRoles).Middleware(middleware.RequirePermission{Permission: "edit roles"}).Name("roles.index")
		r.Post("/roles", usr.StoreRole).Middleware(middleware.RequirePermission{Permission: "edit roles"}).Name("roles.store")
		r.Put("/roles/{role}", usr.UpdateRole).Middleware(middleware.RequirePermission{Permission: "edit roles"}).Name("roles.update")
		r.Delete("/roles/{role}", usr.DestroyRole).Middleware(middleware.RequirePermission{Permission: "edit roles"}).Name("roles.destroy")

		r.Get("/groups", usr.IndexGroups).Middleware(middleware.RequirePermission{Permission: "edit groups"}).Name("groups.index")
		r.Post("/groups", usr.StoreGroup).Middleware(middleware.RequirePermission{Permission: "edit groups"}).Name("groups.store")
		r.Put("/groups/{group}", usr.UpdateGroup).Middleware(middleware.RequirePermission{Permission: "edit groups"}).Name("groups.update")
		r.Delete("/groups/{group}", usr.DestroyGroup).Middleware(middleware.RequirePermission{Permission: "edit groups"}).Name("groups.destroy")

		// SEO & Redirects
		r.Put("/seo/{handle}", seoCtrl.UpdateSEO).Middleware(middleware.RequirePermission{Permission: "manage seo"}).Name("seo.update")
		r.Post("/redirects", seoCtrl.StoreRedirect).Middleware(middleware.RequirePermission{Permission: "manage redirects"}).Name("redirects.store")
		r.Put("/redirects/{redirect}", seoCtrl.UpdateRedirect).Middleware(middleware.RequirePermission{Permission: "manage redirects"}).Name("redirects.update")
		r.Delete("/redirects/{redirect}", seoCtrl.DestroyRedirect).Middleware(middleware.RequirePermission{Permission: "manage redirects"}).Name("redirects.destroy")
	})
}
