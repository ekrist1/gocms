# Configuration

Set options with environment variables, or in code when you register the package. Code runs last, so it wins:

```go
gocms.New(func(cfg *gocms.Config) {
	cfg.SiteName = "My site"
	cfg.AssetDisk = "public"
})
```

| Variable | `Config` field | Default | Purpose |
| --- | --- | --- | --- |
| `CMS_SITE_NAME` | `SiteName` | `APP_NAME` | Name shown in the control panel and page metadata |
| `CMS_DEFAULT_SITE` | `DefaultSite` | `default` | Site handle stored with content |
| `CMS_CP_ENABLED` | `EnableCP` | `true` | Register the control panel |
| `CMS_CP_PREFIX` | `CPPrefix` | `/cp` | Control panel address |
| `CMS_API_ENABLED` | `EnableAPI` | `true` | Register the REST API |
| `CMS_API_PREFIX` | `APIPrefix` | `/cms` | API address, below `/api` |
| `CMS_API_PUBLIC_READ` | `APIPublicRead` | `false` | Allow delivery reads without a token. See [what becomes public](rest-api.md#what-is-public) |
| `CMS_FRONTEND_ENABLED` | `EnableFrontend` | `true` | Serve entries, terms, `/sitemap.xml`, `/robots.txt` and optional `/humans.txt` |
| `CMS_REDIRECTS_ENABLED` | `EnableRedirects` | `true` | Apply redirects |
| `CMS_ASSET_DISK` | `AssetDisk` | `s3` | Disk for containers that don't name one |
| `CMS_MAX_UPLOAD_MB` | `MaxUploadSize` | `64` | Largest asset upload request. The field is in bytes |
| `CMS_LAYOUT` | `Layout` | none | Layout for pages that [don't choose one](templates.md#layouts) |
| `CMS_TOKEN_PREFIX` | `TokenPrefix` | `cms_` | Start of each API token |
| `CMS_UI_SDK` | `UISDK` | `true` | Load UI-SDK web components from their CDN |
| `CMS_UI_SDK_SCRIPT_URL` | `UISDKScriptURL` | `https://ui-sdk.dev/web.js` | Script address |
| `CMS_UI_SDK_STYLE_URL` | `UISDKStyleURL` | `https://ui-sdk.dev/web.css` | Stylesheet address |

By default, UI-SDK's newest release is loaded. Name one in both addresses to stay on it. See [UI-SDK components](templates.md#ui-sdk-components).

Image sizes are set in code, with `Images` and `RichTextImage`. See [Image sizes](assets.md#image-sizes). Who can see content is set with `Access` and `AccessGroups`. See [Protected content](content-access.md).

Uploads are held in memory while they are stored. Choose `CMS_MAX_UPLOAD_MB` with the server's memory in mind, and allow the same size in any proxy in front of it.

Storage disks, the database, sessions and caching use Laravel Go's own configuration.

## Sites

Content has a `site` column and the API accepts `?site=`. The control panel edits the default site only.

## Selecting a site

Set `Config.Sites` to a list of sites with unique handles and absolute URLs. The frontend and API resolve the hostname once per request. Unmatched hosts use `DefaultSite`. For sites sharing a host, register `Config.SiteResolver` to return the configured handle from a `*web.Request`. In package code use `sites.Current(ctx, fallback)`. An explicit API `?site=fr` selects the requested site. Site selection controls content routing and does not grant permissions.
