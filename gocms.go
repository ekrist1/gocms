// Package gocms provides a database-driven, Statamic-compatible CMS package
// built natively for Laravel Go (go.laravel.com) and Laravel Cloud.
//
// Install it in your Laravel Go application's bootstrap/app.go:
//
//	laravel.Options{
//		Packages: []laravel.Package{gocms.New()},
//	}
package gocms

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	fw "go.laravel.com/middleware"
	"go.laravel.com/model"
	"go.laravel.com/routing"

	"github.com/ekrist1/gocms/assets"
	"github.com/ekrist1/gocms/bard"
	"github.com/ekrist1/gocms/commands"
	"github.com/ekrist1/gocms/content"
	"github.com/ekrist1/gocms/field"
	"github.com/ekrist1/gocms/handlers/api"
	"github.com/ekrist1/gocms/handlers/cp"
	"github.com/ekrist1/gocms/handlers/frontend"
	"github.com/ekrist1/gocms/middleware"
	"github.com/ekrist1/gocms/migrations"
	"github.com/ekrist1/gocms/models"
	"github.com/ekrist1/gocms/panel"
	"github.com/ekrist1/gocms/search"
	"github.com/ekrist1/gocms/seo"
	"github.com/ekrist1/gocms/sites"
)

//go:embed views
var embeddedViews embed.FS

//go:embed public
var embeddedPublic embed.FS

// CMS is the Laravel Go package for GoCMS. Install it in laravel.Options.Packages.
type CMS struct {
	configure    []func(cfg *Config)
	cfg          Config
	setRenderers map[string]bard.SetRenderer
}

// New returns a new GoCMS package instance. Optional configure callbacks run
// after CMS_* environment variables are parsed so host apps can override any setting in code.
func New(configure ...func(cfg *Config)) *CMS {
	return &CMS{
		configure:    configure,
		setRenderers: map[string]bard.SetRenderer{},
	}
}

// Config returns the active CMS configuration after Register has run.
func (c *CMS) Config() Config {
	return c.cfg
}

// RegisterBardSet registers a custom HTML renderer for a Statamic Bard Set handle.
func (c *CMS) RegisterBardSet(setType string, fn bard.SetRenderer) *CMS {
	if c.setRenderers == nil {
		c.setRenderers = map[string]bard.SetRenderer{}
	}
	c.setRenderers[setType] = fn
	return c
}

// From retrieves the installed *CMS service from ctx (a *web.Request, command, or job context).
func From(ctx context.Context) *CMS {
	return laravel.ServicesOf[*CMS](ctx)
}

// Register wires GoCMS's migrations, views, assets, middleware, Control Panel,
// REST API, frontend content router, SEO routes, seeders, and console commands
// into the host Laravel Go application.
func (c *CMS) Register(app *laravel.Registrar) error {
	cfg := configFromEnv(app.Env(), app.Config())
	for _, fn := range c.configure {
		if fn != nil {
			fn(&cfg)
		}
	}
	if err := cfg.Images.Check(); err != nil {
		return err
	}
	if _, ok := cfg.Images[cfg.RichTextImage]; !ok && cfg.RichTextImage != "" {
		return fmt.Errorf("RichTextImage names the image preset %q, which isn't in Images", cfg.RichTextImage)
	}
	access := frontend.Access{Rules: cfg.Access, Groups: cfg.AccessGroups}
	if err := access.Check(); err != nil {
		return err
	}
	siteMiddleware, err := sites.Middleware(cfg.Sites, cfg.DefaultSite, cfg.SiteResolver)
	if err != nil {
		return err
	}
	c.cfg = cfg

	app.Services(c)
	search.For(app).DefaultSite = cfg.DefaultSite
	app.Migrations(migrations.All...)
	app.Jobs(seo.Audit{})
	app.Listeners(laravel.Listen(func(ctx context.Context, e models.EntryDeleted) error {
		return search.RefreshTranslations(ctx, e.Entry.ID)
	}))

	viewsFS, err := fs.Sub(embeddedViews, "views")
	if err != nil {
		return err
	}
	app.Views("cms", viewsFS)

	publicFS, err := fs.Sub(embeddedPublic, "public")
	if err != nil {
		return err
	}
	app.Assets("cms", publicFS)

	frontCtrl := &frontend.Controller{
		SitemapHook:    cfg.SitemapHook,
		DefaultSite:    cfg.DefaultSite,
		SiteName:       cfg.SiteName,
		UISDK:          cfg.UISDK,
		UISDKScriptURL: cfg.UISDKScriptURL,
		UISDKStyleURL:  cfg.UISDKStyleURL,
		SetRenderers:   c.setRenderers,
		Layout:         cfg.Layout,
		Images:         cfg.Images,
		ImageDriver:    cfg.ImageDriver,
		RichTextImage:  cfg.RichTextImage,
		Access:         access,
	}
	app.ViewFuncs(frontCtrl.ViewFuncs)

	field.For(app) // available even when no package adds a type
	cpPanel := panel.For(app)
	cpPanel.Configure(panel.Settings{
		SiteName:       cfg.SiteName,
		DefaultSite:    cfg.DefaultSite,
		CPPrefix:       cfg.CPPrefix,
		APIPrefix:      cfg.APIPrefix,
		UISDK:          cfg.UISDK,
		UISDKScriptURL: cfg.UISDKScriptURL,
		UISDKStyleURL:  cfg.UISDKStyleURL,
	})
	cp.RegisterNav(cpPanel, cfg.DefaultSite)

	cpCtrl := &cp.Controller{
		Panel:          cpPanel,
		RenderEntry:    frontCtrl.Preview,
		Access:         access,
		Session:        cp.Session{Prefix: cfg.CPPrefix},
		TokenPrefix:    cfg.TokenPrefix,
		AssetImage:     frontCtrl.AssetImage,
		Templates:      cfg.Templates,
		Layouts:        cfg.Layouts,
		SetRenderers:   c.setRenderers,
		CPPrefix:       cfg.CPPrefix,
		APIPrefix:      cfg.APIPrefix,
		DefaultSite:    cfg.DefaultSite,
		DefaultDisk:    cfg.AssetDisk,
		MaxUpload:      cfg.MaxUploadSize,
		SiteName:       cfg.SiteName,
		UISDK:          cfg.UISDK,
		UISDKScriptURL: cfg.UISDKScriptURL,
		UISDKStyleURL:  cfg.UISDKStyleURL,
	}

	cpCtrl.RegisterSEO()
	for _, site := range cfg.Sites {
		cpCtrl.SEOSites = append(cpCtrl.SEOSites, site.Handle)
	}
	redirector := &middleware.Redirects{Site: cfg.DefaultSite, SkipPrefixes: []string{"/api", "/vendor", cfg.APIPrefix, cfg.CPPrefix}}
	if cfg.EnableRedirects {
		observe[models.Redirect](app, func(context.Context) error { redirector.Invalidate(); return nil })
	}
	observe[models.Blueprint](app, content.InvalidateIndex)
	observe[models.Fieldset](app, content.InvalidateIndex)
	observe[models.SharedSet](app, content.InvalidateIndex)
	app.Middleware(func(m *laravel.Middleware) {
		for _, mw := range m.Web {
			if start, ok := mw.(fw.StartSession); ok {
				cpCtrl.Session.Store = start.Store
			}
		}
		m.Web.Append(siteMiddleware)
		m.API.Append(siteMiddleware)
		m.Web.Append(frontend.RememberRequest{Private: access.Used()})
		if cfg.EnableRedirects {
			m.Web.Append(redirector)
		}
	})

	// Without sessions and cookies, so that a CDN can keep the images.
	app.Bare(func(route *routing.Router, _ *config.Config) {
		// Many can be asked for at once, and then wait for each other.
		route.Timeout(2*time.Minute).Get(frontend.ImagePath+"/{signature}/{asset}/{preset}/{width}/{name}", frontCtrl.Image).Name("cms.image")
	})

	app.Web(func(route *routing.Router, _ *config.Config) {
		if cfg.EnableCP {
			cpCtrl.RegisterRoutes(route)
		}
		// Without a time limit, for large files on slow connections.
		route.Get(assets.FilePath+"/{container}/{path...}", frontCtrl.File).Timeout(0).Name("cms.file")
		if cfg.EnableFrontend {
			route.Get("/sitemap.xml", frontCtrl.Sitemap).Name("cms.sitemap")
			route.Get("/humans.txt", frontCtrl.Humans).Name("cms.humans")
			route.Get("/robots.txt", frontCtrl.Robots).Name("cms.robots")
			route.Fallback(frontCtrl.ResolveContent).Name("cms.frontend.resolve")
		}
	})

	if cfg.EnableAPI {
		app.API(func(route *routing.Router, _ *config.Config) {
			api.RegisterRoutes(route, api.RouteConfig{
				Prefix:      cfg.APIPrefix,
				SiteName:    cfg.SiteName,
				DefaultSite: cfg.DefaultSite,
				DefaultDisk: cfg.AssetDisk,
				PublicRead:  cfg.APIPublicRead,
				MaxUpload:   cfg.MaxUploadSize,
				Access:      access.Clean,
				TokenPrefix: cfg.TokenPrefix,
			})
		})
	}

	app.Commands(
		&commands.Search{Action: "reindex"}, &commands.Search{Action: "status"}, &commands.Search{Action: "clear"},
		&commands.Doctor{}, &commands.MakeAddon{}, &commands.Reindex{},
		&commands.MakeUser{},
		&commands.ResetTwoFactor{},
		&commands.ImportStatamic{DefaultSite: cfg.DefaultSite},
		&commands.SyncAssets{},
		&commands.MakeImages{Frontend: frontCtrl},
		&commands.SeedDemo{DefaultSite: cfg.DefaultSite, DefaultDisk: cfg.AssetDisk},
	)

	app.Seeders(laravel.Seeder{
		Name: "cms:demo",
		Run: func(ctx context.Context) error {
			return commands.SeedDemoData(ctx, cfg.DefaultSite, cfg.AssetDisk)
		},
	})

	return nil
}

// Observe model writes by both CMS controllers and installed packages.
func observe[T any](app *laravel.Registrar, changed func(context.Context) error) {
	app.Listeners(
		laravel.Listen(func(ctx context.Context, _ model.Created[T]) error { return changed(ctx) }),
		laravel.Listen(func(ctx context.Context, _ model.Updated[T]) error { return changed(ctx) }),
		laravel.Listen(func(ctx context.Context, _ model.Deleted[T]) error { return changed(ctx) }),
	)
}
