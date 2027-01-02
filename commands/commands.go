package commands

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/console"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"

	"github.com/ekrist1/gocms/assets"
	"github.com/ekrist1/gocms/blueprint"
	"github.com/ekrist1/gocms/content"
	"github.com/ekrist1/gocms/handlers/frontend"
	"github.com/ekrist1/gocms/importer"
	"github.com/ekrist1/gocms/models"
)

// MakeUser creates a CMS user (or Super Admin) from the CLI.
type MakeUser struct {
	name     string
	email    string
	password string
	super    bool
}

func (*MakeUser) Name() string        { return "cms:make-user" }
func (*MakeUser) Description() string { return "Create a new GoCMS user or super administrator" }

func (cmd *MakeUser) Flags(flags *flag.FlagSet) {
	flags.StringVar(&cmd.name, "name", "Admin", "Display name of the user")
	flags.StringVar(&cmd.email, "email", "", "Email address of the user (required)")
	flags.StringVar(&cmd.password, "password", "", "Password (min 8 characters, required)")
	flags.BoolVar(&cmd.super, "super", true, "Grant super administrator privileges")
}

func (cmd *MakeUser) Run(ctx context.Context, c *console.Console) error {
	email := strings.ToLower(strings.TrimSpace(cmd.email))
	if email == "" || len(cmd.password) < 8 {
		return errors.New("cms:make-user requires --email and --password (min 8 chars)")
	}
	hashed, err := hash.Make(ctx, cmd.password)
	if err != nil {
		return err
	}
	u := models.User{
		Name:        strings.TrimSpace(cmd.name),
		Email:       email,
		Password:    hashed,
		Super:       cmd.super,
		Roles:       db.NewJSON([]string{}),
		Groups:      db.NewJSON([]string{}),
		Preferences: db.NewJSON(map[string]any{}),
		Data:        db.NewJSON(map[string]any{}),
	}
	if err := model.Create(ctx, &u); err != nil {
		return err
	}
	c.Successf("Created CMS user %s (%s) [super=%v]", u.Name, u.Email, u.Super)
	return nil
}

// ResetTwoFactor turns two-factor authentication off for a user who can't sign in.
type ResetTwoFactor struct{ email string }

func (*ResetTwoFactor) Name() string { return "cms:reset-two-factor" }
func (*ResetTwoFactor) Description() string {
	return "Turn off two-factor sign-in for a user who lost their phone and recovery codes"
}

func (cmd *ResetTwoFactor) Flags(flags *flag.FlagSet) {
	flags.StringVar(&cmd.email, "email", "", "Email address of the user (required)")
}

func (cmd *ResetTwoFactor) Run(ctx context.Context, c *console.Console) error {
	user, err := model.Query[models.User]().WhereEq("email", strings.ToLower(strings.TrimSpace(cmd.email))).First(ctx)
	if db.IsNotFound(err) {
		return fmt.Errorf("there is no user with the email address %q", cmd.email)
	}
	if err != nil {
		return err
	}
	if err := models.ResetTwoFactor(ctx, &user); err != nil {
		return err
	}
	c.Successf("Two-factor sign-in is off for %s", user.Email)
	return nil
}

// ImportStatamic imports an existing Statamic CMS directory directly into GoCMS's database.
type ImportStatamic struct {
	dryRun      bool
	DefaultSite string
	path        string
}

func (*ImportStatamic) Name() string { return "cms:import-statamic" }
func (*ImportStatamic) Description() string {
	return "Import Statamic CMS YAML/Markdown content directly into the database without data manipulation"
}

func (cmd *ImportStatamic) Flags(flags *flag.FlagSet) {
	flags.BoolVar(&cmd.dryRun, "dry-run", false, "Validate the import without saving changes")
	flags.StringVar(&cmd.path, "path", "", "Path to the Statamic project root directory (required)")
}

func (cmd *ImportStatamic) Run(ctx context.Context, c *console.Console) error {
	if strings.TrimSpace(cmd.path) == "" {
		return errors.New("cms:import-statamic requires --path=/path/to/statamic")
	}
	sum, err := importer.Import(ctx, cmd.path, cmd.DefaultSite, cmd.dryRun)
	if err != nil {
		return err
	}
	if cmd.dryRun {
		c.Successf("Dry run complete. No changes saved.")
	}
	c.Successf(
		"Statamic content: %d collections, %d entries, %d trees, %d taxonomies, %d terms, %d globals, %d blueprints, %d fieldsets, %d containers, %d users, %d roles, %d groups.",
		sum.Collections, sum.Entries, sum.Trees, sum.Taxonomies, sum.Terms, sum.Globals,
		sum.Blueprints, sum.Fieldsets, sum.Containers, sum.Users, sum.Roles, sum.Groups,
	)
	return nil
}

// SyncAssets scans S3 / Laravel Cloud Object Storage / disk objects and syncs assets_meta.
type SyncAssets struct {
	container string
}

func (*SyncAssets) Name() string { return "cms:sync-assets" }
func (*SyncAssets) Description() string {
	return "Sync S3 / storage disk objects into the assets_meta table"
}

func (cmd *SyncAssets) Flags(flags *flag.FlagSet) {
	flags.StringVar(&cmd.container, "container", "", "Asset container handle (syncs all containers if empty)")
}

func (cmd *SyncAssets) Run(ctx context.Context, c *console.Console) error {
	q := model.Query[models.AssetContainer]()
	if cmd.container != "" {
		q = q.WhereEq("handle", cmd.container)
	}
	containers, err := q.Get(ctx)
	if err != nil {
		return err
	}
	total := 0
	for i := range containers {
		n, err := assets.SyncContainer(ctx, &containers[i])
		if err != nil {
			return err
		}
		total += n
		c.Infof("Synced %d assets in container %q (%s)", n, containers[i].Handle, containers[i].Disk)
	}
	c.Successf("Asset sync complete (%d total assets).", total)
	return nil
}

// MakeImages makes the smaller versions of images before visitors ask for them.
type MakeImages struct {
	Frontend  *frontend.Controller
	container string
}

func (*MakeImages) Name() string { return "cms:make-images" }
func (*MakeImages) Description() string {
	return "Make images in every size that is missing, and delete those no longer used"
}

func (cmd *MakeImages) Flags(flags *flag.FlagSet) {
	flags.StringVar(&cmd.container, "container", "", "Asset container handle (all containers if empty)")
}

func (cmd *MakeImages) Run(ctx context.Context, c *console.Console) error {
	q := model.Query[models.AssetContainer]()
	if cmd.container != "" {
		q = q.WhereEq("handle", cmd.container)
	}
	containers, err := q.Get(ctx)
	if err != nil {
		return err
	}
	if cmd.container != "" && len(containers) == 0 {
		return fmt.Errorf("there is no asset container %q", cmd.container)
	}
	done, err := cmd.Frontend.MakeImages(ctx, containers, func(ref string, err error) {
		c.Warnf("%s: %v", ref, err)
	})
	if err != nil {
		return err
	}
	c.Successf("Made %d images and deleted %d that were no longer used. %d were there already.", done.Made, done.Removed, done.Kept)
	if done.Failed > 0 {
		// Not an error, so that it can run as part of a deployment.
		c.Warnf("%d couldn't be resized. Pages show the originals.", done.Failed)
	}
	return nil
}

// SeedDemo populates starter collections, blueprints, Bard entries, taxonomies, globals, SEO, redirects, and an admin user.
type SeedDemo struct {
	DefaultSite string
	DefaultDisk string
}

func (*SeedDemo) Name() string { return "cms:seed-demo" }
func (*SeedDemo) Description() string {
	return "Seed a starter GoCMS site with Statamic-compatible Bard entries and an admin user"
}

func (cmd *SeedDemo) Run(ctx context.Context, c *console.Console) error {
	if err := SeedDemoData(ctx, cmd.DefaultSite, cmd.DefaultDisk); err != nil {
		return err
	}
	c.Successf("Demo CMS data seeded! Sign in at /cp with admin@example.com / password")
	return nil
}

// SeedDemoData idempotently creates starter CMS content for development and testing.
func SeedDemoData(ctx context.Context, defaultSite, defaultDisk string) error {
	if defaultSite == "" {
		defaultSite = "default"
	}
	if defaultDisk == "" {
		defaultDisk = "public"
	}

	// 1. Roles & Super Admin user
	if _, err := model.Query[models.Role]().WhereEq("handle", "editor").First(ctx); err != nil {
		role := models.Role{
			Handle: "editor",
			Title:  "Editor",
			Permissions: db.NewJSON([]string{
				"access cp",
				"create entries", "edit entries", "delete entries", "reorder entries",
				"edit terms", "edit globals", "edit navigation", "upload assets", "edit assets",
			}),
		}
		_ = model.Create(ctx, &role)
	}

	if _, err := model.Query[models.User]().WhereEq("email", "admin@example.com").First(ctx); err != nil {
		hashed, err := hash.Make(ctx, "password")
		if err != nil {
			return err
		}
		admin := models.User{
			Name:        "Admin",
			Email:       "admin@example.com",
			Password:    hashed,
			Super:       true,
			Roles:       db.NewJSON([]string{}),
			Groups:      db.NewJSON([]string{}),
			Preferences: db.NewJSON(map[string]any{"locale": "en"}),
			Data:        db.NewJSON(map[string]any{}),
		}
		if err := model.Create(ctx, &admin); err != nil {
			return err
		}
	}

	// 2. Default Asset Container
	if _, err := model.Query[models.AssetContainer]().WhereEq("handle", "assets").First(ctx); err != nil {
		cont := models.AssetContainer{
			Handle: "assets",
			Title:  "Assets",
			Disk:   defaultDisk,
			Settings: db.NewJSON(models.AssetContainerSettings{
				AllowUploads:     true,
				AllowDownloading: true,
				AllowRenaming:    true,
				AllowMoving:      true,
				CreateFolders:    true,
			}),
		}
		_ = model.Create(ctx, &cont)
	}

	// 3. Collections: pages & blog
	if _, err := model.Query[models.Collection]().WhereEq("handle", "pages").First(ctx); err != nil {
		pagesCol := models.Collection{
			Handle: "pages",
			Title:  "Pages",
			Settings: db.NewJSON(models.CollectionSettings{
				Routes:              map[string]string{defaultSite: "/{slug}"},
				DefaultPublishState: true,
				Structure:           &models.CollectionStructure{Root: true, MaxDepth: 3},
			}),
		}
		_ = model.Create(ctx, &pagesCol)

		homeURI := "/"
		home := models.Entry{
			Site:       defaultSite,
			Published:  true,
			Status:     "published",
			Slug:       "home",
			URI:        &homeURI,
			Collection: "pages",
			Blueprint:  "pages",
			Data: db.NewJSON(map[string]any{
				"title":   "Welcome to GoCMS",
				"excerpt": "A database-driven, Statamic-compatible CMS built natively for Laravel Go and Laravel Cloud.",
				"content": []any{
					map[string]any{
						"type": "paragraph",
						"content": []any{
							map[string]any{"type": "text", "text": "GoCMS brings Statamic's content model — Collections, Taxonomies, Globals, Blueprints, S3 Assets, Users, SEO, Redirects, and Bard rich text with Sets — straight to "},
							map[string]any{"type": "text", "text": "Laravel Go", "marks": []any{map[string]any{"type": "bold"}}},
							map[string]any{"type": "text", "text": "."},
						},
					},
					map[string]any{
						"type": "set",
						"attrs": map[string]any{
							"id":      "set_welcome_callout",
							"enabled": true,
							"values": map[string]any{
								"type":    "callout",
								"tone":    "info",
								"heading": "Statamic Data Parity, Database-First",
								"body":    "Copy your Statamic collections, entries, Bard JSON, blueprints, taxonomies, and globals straight into GoCMS without changing your data structure.",
							},
						},
					},
					map[string]any{
						"type": "set",
						"attrs": map[string]any{
							"id":      "set_welcome_cta",
							"enabled": true,
							"values": map[string]any{
								"type":    "cta",
								"heading": "Open the Control Panel",
								"text":    "Sign in with admin@example.com / password to edit entries with the Bard editor.",
								"label":   "Go to /cp",
								"url":     "/cp",
							},
						},
					},
				},
			}),
		}
		_ = model.Create(ctx, &home)
	}

	if _, err := model.Query[models.Collection]().WhereEq("handle", "blog").First(ctx); err != nil {
		blogCol := models.Collection{
			Handle: "blog",
			Title:  "Blog",
			Settings: db.NewJSON(models.CollectionSettings{
				Routes:              map[string]string{defaultSite: "/blog/{slug}"},
				Dated:               true,
				DefaultPublishState: true,
				SortField:           "date",
				SortDir:             "desc",
				Taxonomies:          []string{"tags"},
			}),
		}
		_ = model.Create(ctx, &blogCol)

		now := time.Now().UTC()
		postURI := "/blog/hello-laravel-go"
		post := models.Entry{
			Site:       defaultSite,
			Published:  true,
			Status:     "published",
			Slug:       "hello-laravel-go",
			URI:        &postURI,
			Date:       &now,
			Collection: "blog",
			Blueprint:  "blog",
			Data: db.NewJSON(map[string]any{
				"title":   "Hello Laravel Go & Bard Sets",
				"excerpt": "How GoCMS renders Statamic Bard ProseMirror JSON with structured Sets in Go html/template.",
				"tags":    []string{"golang", "laravel-go"},
				"content": []any{
					map[string]any{
						"type":    "heading",
						"attrs":   map[string]any{"level": 2},
						"content": []any{map[string]any{"type": "text", "text": "Structured Rich Text with Sets"}},
					},
					map[string]any{
						"type": "paragraph",
						"content": []any{
							map[string]any{"type": "text", "text": "Every paragraph, heading, link, and custom Set is stored in exact Statamic Bard JSON format inside the "},
							map[string]any{"type": "text", "text": "entries.data", "marks": []any{map[string]any{"type": "code"}}},
							map[string]any{"type": "text", "text": " JSONB column."},
						},
					},
					map[string]any{
						"type": "set",
						"attrs": map[string]any{
							"id":      "set_code_1",
							"enabled": true,
							"values": map[string]any{
								"type":     "code",
								"language": "go",
								"code":     "Packages: []laravel.Package{\n    gocms.New(),\n}",
							},
						},
					},
					map[string]any{
						"type": "set",
						"attrs": map[string]any{
							"id":      "set_quote_1",
							"enabled": true,
							"values": map[string]any{
								"type":   "quote",
								"quote":  "Single binary speed meets Statamic-grade editorial ergonomics.",
								"author": "GoCMS",
							},
						},
					},
				},
			}),
		}
		_ = model.Create(ctx, &post)
	}

	// Keep demo forms editable and leave any custom blueprints intact on reseed.
	for _, handle := range []string{"pages", "blog"} {
		ns := "collections." + handle
		count, err := model.Query[models.Blueprint]().WhereEq("namespace", ns).Count(ctx)
		if err != nil {
			return err
		}
		if count != 0 {
			continue
		}
		col, err := model.Query[models.Collection]().WhereEq("handle", handle).First(ctx)
		if err != nil {
			return err
		}
		bp := models.Blueprint{Namespace: ns, Handle: handle, Data: db.NewJSON(blueprint.DefaultEntryData(col.Title, col.Settings.V.Taxonomies...))}
		if err := model.Create(ctx, &bp); err != nil {
			return err
		}
	}

	// 4. Taxonomy: tags
	if _, err := model.Query[models.Taxonomy]().WhereEq("handle", "tags").First(ctx); err != nil {
		tags := models.Taxonomy{
			Handle:   "tags",
			Title:    "Tags",
			Settings: db.NewJSON(models.TaxonomySettings{Collections: []string{"blog"}}),
		}
		_ = model.Create(ctx, &tags)

		for _, item := range []struct{ slug, title string }{
			{"golang", "Go"},
			{"laravel-go", "Laravel Go"},
		} {
			uri := "/tags/" + item.slug
			term := models.Term{
				Site:      defaultSite,
				Slug:      item.slug,
				URI:       &uri,
				Taxonomy:  "tags",
				Blueprint: "tags",
				Data:      db.NewJSON(map[string]any{"title": item.title}),
			}
			_ = model.Create(ctx, &term)
		}
	}

	// 5. Global Set: site
	if _, err := model.Query[models.GlobalSet]().WhereEq("handle", "site").First(ctx); err != nil {
		gs := models.GlobalSet{Handle: "site", Title: "Site Settings", Settings: db.NewJSON(map[string]any{})}
		_ = model.Create(ctx, &gs)
		gv := models.GlobalVariables{
			Handle: "site",
			Site:   defaultSite,
			Data: db.NewJSON(map[string]any{
				"site_name": "GoCMS Demo",
				"tagline":   "Database-driven Statamic-compatible CMS for Laravel Go",
			}),
		}
		_ = model.Create(ctx, &gv)
	}

	// 6. Menu
	if _, err := models.FindNavigation(ctx, "main", defaultSite); err != nil {
		nodes := []models.TreeNode{}
		for _, link := range []struct{ uri, title string }{{"/", "Home"}, {"/blog/hello-laravel-go", "Hello Laravel Go"}} {
			e, err := model.Query[models.Entry]().WhereEq("site", defaultSite).WhereEq("uri", link.uri).First(ctx)
			if err == nil {
				nodes = append(nodes, models.TreeNode{Entry: e.ID, Title: link.title})
			}
		}
		if nodes, err = models.PrepareNavigation(nodes, 0); err != nil {
			return err
		}
		menu := models.Tree{
			Handle: "main", Type: models.Navigation, Site: defaultSite,
			Tree: db.NewJSON(nodes), Settings: db.NewJSON(map[string]any{"title": "Main menu"}),
		}
		_ = model.Create(ctx, &menu)
	}

	// 7. SEO Default & Sample Redirect
	if _, err := model.Query[models.SEODefault]().WhereEq("handle", "site").First(ctx); err != nil {
		seoDef := models.SEODefault{
			Handle: "site",
			Site:   defaultSite,
			Data: db.NewJSON(models.SEODefaultData{
				SiteName:          "GoCMS",
				TitleSeparator:    "·",
				Description:       "A Statamic-compatible CMS package for Laravel Go.",
				Robots:            "index, follow",
				TwitterCard:       "summary_large_image",
				SitemapChangeFreq: "weekly",
			}),
		}
		_ = model.Create(ctx, &seoDef)
	}

	if _, err := model.Query[models.Redirect]().WhereEq("source", "/welcome").First(ctx); err != nil {
		desc := "Legacy welcome route"
		redir := models.Redirect{
			Source:      "/welcome",
			Destination: "/",
			Type:        301,
			MatchType:   "exact",
			Enabled:     true,
			Description: &desc,
		}
		_ = model.Create(ctx, &redir)
	}

	return content.ReindexSearch(ctx, "", "")
}
