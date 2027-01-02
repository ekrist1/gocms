package gocms

import (
	"strings"

	"go.laravel.com/config"

	"github.com/ekrist1/gocms/handlers/frontend"
	"github.com/ekrist1/gocms/images"
	"github.com/ekrist1/gocms/seo"
)

// Site describes a configured CMS site/locale (mirrors Statamic's config/statamic/sites.php).
type Site struct {
	Handle string `json:"handle"`
	Name   string `json:"name"`
	Locale string `json:"locale"`
	URL    string `json:"url"`
}

// View is a template or layout that people can choose in the Control Panel.
type View = frontend.View

// AccessRule decides who may see protected entries.
type AccessRule = frontend.AccessRule

// AccessRules are the rules that people can choose in the Control Panel.
type AccessRules = frontend.AccessRules

// AccessGroups lets content be open to groups of the application's users.
type AccessGroups = frontend.AccessGroups

// AccessGroup is a group that people can choose in the Control Panel.
type AccessGroup = frontend.AccessGroup

// Config holds the runtime settings for the gocms Laravel Go package.
// Every setting can be driven by environment variables (CMS_*) or overridden
// in code via functional options passed to gocms.New(...).
type Config struct {
	// SitemapHook can filter CMS URLs or add application routes before XML encoding.
	SitemapHook seo.SitemapHook
	// CPPrefix is the URL prefix for the Control Panel (CMS_CP_PREFIX, default "/cp").
	CPPrefix string

	// APIPrefix is the URL prefix under Laravel's API router (CMS_API_PREFIX, default "/cms",
	// resulting in /api/cms/...).
	APIPrefix string

	// EnableCP registers the Control Panel routes and views (CMS_CP_ENABLED, default true).
	EnableCP bool

	// EnableAPI registers the REST API routes (CMS_API_ENABLED, default true).
	EnableAPI bool

	// APIPublicRead allows unauthenticated GET access to published collections, entries,
	// taxonomies, terms, globals, and assets, matching Statamic's Content API.
	// Write routes, drafts, and users/roles/groups always require authentication.
	// (CMS_API_PUBLIC_READ, default true).
	APIPublicRead bool

	// EnableFrontend registers the catch-all frontend content router for entries and terms,
	// plus /sitemap.xml and /robots.txt (CMS_FRONTEND_ENABLED, default true).
	EnableFrontend bool

	// EnableRedirects registers the global/web redirect middleware backed by cms_redirects
	// (CMS_REDIRECTS_ENABLED, default true).
	EnableRedirects bool

	// DefaultSite is the default Statamic site handle (CMS_DEFAULT_SITE, default "default").
	DefaultSite string

	// Sites lists the configured sites for multi-site content localization.
	Sites []Site

	// AssetDisk is the default Laravel storage disk name for asset containers
	// (CMS_ASSET_DISK, default "s3"). On Laravel Cloud, attach an Object Storage bucket
	// under this disk name; in local dev, set CMS_ASSET_DISK=public or local.
	AssetDisk string

	// MaxUploadSize limits one asset upload request, in bytes (CMS_MAX_UPLOAD_MB, default 64 MB).
	// Uploads are held in memory while they are stored.
	MaxUploadSize int64

	// UISDK toggles loading UI-SDK Web Components (https://ui-sdk.dev/docs/web-components)
	// in the Control Panel and frontend views (CMS_UI_SDK, default true).
	// When false, views render semantic HTML with Tailwind CSS and Alpine.js only.
	UISDK bool

	// UISDKScriptURL is the module script URL for UI-SDK web components.
	UISDKScriptURL string

	// UISDKStyleURL is the stylesheet URL for UI-SDK web components.
	UISDKStyleURL string

	// TokenPrefix is the prefix for issued API personal access tokens (CMS_TOKEN_PREFIX, default "cms_").
	TokenPrefix string

	// Templates and Layouts are the views people can choose for a collection or
	// an entry in the Control Panel.
	Templates []View
	Layouts   []View

	// Layout is the layout for entries and terms that don't choose one (CMS_LAYOUT).
	// Without it, each template names its own layout.
	Layout string

	// Images are the sizes that templates can show images in, by name.
	Images images.Presets

	// RichTextImage names the one for images in rich text and the built-in image
	// set. Without it, they show the files themselves.
	RichTextImage string

	// ImageDriver makes them. The default makes WebP and needs nothing installed.
	ImageDriver images.Driver

	// Access are the rules for who may see protected collections, entries and files.
	// Without any, everything that is published is public.
	Access AccessRules

	// AccessGroups are groups of your application's users that content can be open
	// to. Unlike rules, they can come from the database.
	AccessGroups AccessGroups

	// SiteName is the brand title shown in the Control Panel and SEO defaults.
	SiteName string
}

func configFromEnv(env *config.Env, appCfg *config.Config) Config {
	defaultSite := env.String("CMS_DEFAULT_SITE", "default")
	siteName := env.String("CMS_SITE_NAME", "")
	if siteName == "" && appCfg != nil {
		siteName = appCfg.App.Name
	}
	if siteName == "" {
		siteName = "GoCMS"
	}

	locale := "en_US"
	if appCfg != nil && appCfg.App.Locale != "" {
		locale = appCfg.App.Locale
	}

	siteURL := "/"
	if appCfg != nil && appCfg.App.URL != "" {
		siteURL = strings.TrimRight(appCfg.App.URL, "/") + "/"
	}

	return Config{
		CPPrefix:        normalizePrefix(env.String("CMS_CP_PREFIX", "/cp")),
		APIPrefix:       normalizePrefix(env.String("CMS_API_PREFIX", "/cms")),
		EnableCP:        env.Bool("CMS_CP_ENABLED", true),
		EnableAPI:       env.Bool("CMS_API_ENABLED", true),
		APIPublicRead:   env.Bool("CMS_API_PUBLIC_READ", true),
		EnableFrontend:  env.Bool("CMS_FRONTEND_ENABLED", true),
		EnableRedirects: env.Bool("CMS_REDIRECTS_ENABLED", true),
		DefaultSite:     defaultSite,
		Sites: []Site{
			{
				Handle: defaultSite,
				Name:   siteName,
				Locale: locale,
				URL:    siteURL,
			},
		},
		AssetDisk:      env.String("CMS_ASSET_DISK", "s3"),
		MaxUploadSize:  int64(env.Int("CMS_MAX_UPLOAD_MB", 64)) << 20,
		UISDK:          env.Bool("CMS_UI_SDK", true),
		UISDKScriptURL: env.String("CMS_UI_SDK_SCRIPT_URL", "https://ui-sdk.dev/web.js"),
		UISDKStyleURL:  env.String("CMS_UI_SDK_STYLE_URL", "https://ui-sdk.dev/web.css"),
		TokenPrefix:    env.String("CMS_TOKEN_PREFIX", "cms_"),
		SiteName:       siteName,
		Layout:         env.String("CMS_LAYOUT", ""),
		ImageDriver:    images.WebP{},
	}
}

func normalizePrefix(p string) string {
	p = strings.TrimSpace(p)
	if p == "" || p == "/" {
		return ""
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return strings.TrimRight(p, "/")
}

// SiteByHandle returns the site with the given handle, or the default site.
func (c Config) SiteByHandle(handle string) Site {
	for _, s := range c.Sites {
		if s.Handle == handle {
			return s
		}
	}
	if len(c.Sites) > 0 {
		return c.Sites[0]
	}
	return Site{Handle: c.DefaultSite, Name: c.SiteName, Locale: "en_US", URL: "/"}
}
