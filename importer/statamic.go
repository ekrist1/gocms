package importer

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.yaml.in/yaml/v3"

	"github.com/ekrist1/gocms/content"
	"github.com/ekrist1/gocms/models"
)

// Summary reports how many Statamic records were imported into the database.
type Summary struct {
	Collections int
	Entries     int
	Trees       int
	Taxonomies  int
	Terms       int
	Globals     int
	Blueprints  int
	Fieldsets   int
	Containers  int
	Users       int
	Roles       int
	Groups      int
	Redirects   int
}

// ImportStatamicDir imports an existing Statamic CMS project directory directly
// into GoCMS's database tables without requiring any manipulation of Statamic's
// YAML/Markdown data structures.
//
// Supported Statamic paths under rootDir:
//   - content/collections/*.yaml & content/collections/<handle>/*.md
//   - content/trees/collections/<handle>.yaml
//   - content/navigation/*.yaml & content/trees/navigation/[<site>/]<handle>.yaml
//   - content/taxonomies/*.yaml & content/taxonomies/<handle>/*.yaml
//   - content/globals/*.yaml & content/globals/<site>/*.yaml
//   - content/assets/*.yaml
//   - resources/blueprints/**/*.yaml
//   - resources/fieldsets/*.yaml
//   - resources/users/roles.yaml & resources/users/groups.yaml
//   - users/*.yaml
func ImportStatamicDir(ctx context.Context, rootDir string, defaultSite string) (*Summary, error) {
	return Import(ctx, rootDir, defaultSite, false)
}

// Import is atomic. A dry run executes the same checks and rolls back all writes.
func Import(ctx context.Context, rootDir, defaultSite string, dryRun bool) (*Summary, error) {
	if info, err := os.Stat(rootDir); err != nil {
		return nil, err
	} else if !info.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", rootDir)
	}
	rollback := errors.New("dry run")
	var sum *Summary
	err := db.Transaction(ctx, func(tx context.Context) error {
		var err error
		sum, err = importDirectory(tx, rootDir, defaultSite)
		if err != nil {
			return err
		}
		if err := content.ReindexSearch(tx, "", ""); err != nil {
			return err
		}
		if dryRun {
			return rollback
		}
		return nil
	})
	if err != nil && !errors.Is(err, rollback) {
		return nil, err
	}
	return sum, nil
}

func importDirectory(ctx context.Context, rootDir, defaultSite string) (*Summary, error) {
	if defaultSite == "" {
		defaultSite = "default"
	}
	sum := &Summary{}

	if err := importFieldsets(ctx, filepath.Join(rootDir, "resources", "fieldsets"), sum); err != nil {
		return sum, err
	}
	if err := importBlueprints(ctx, filepath.Join(rootDir, "resources", "blueprints"), sum); err != nil {
		return sum, err
	}
	if err := importRolesAndGroups(ctx, filepath.Join(rootDir, "resources", "users"), sum); err != nil {
		return sum, err
	}
	if err := importUsers(ctx, filepath.Join(rootDir, "users"), sum); err != nil {
		return sum, err
	}
	if err := importAssetContainers(ctx, filepath.Join(rootDir, "content", "assets"), sum); err != nil {
		return sum, err
	}
	collections := map[string]*models.Collection{}
	if err := importCollectionsAndEntries(ctx, filepath.Join(rootDir, "content", "collections"), defaultSite, sum, collections); err != nil {
		return sum, err
	}
	if err := importTrees(ctx, filepath.Join(rootDir, "content", "trees", "collections"), "collection", defaultSite, sum); err != nil {
		return sum, err
	}
	if err := importTrees(ctx, filepath.Join(rootDir, "content", "trees", "collections", defaultSite), "collection", defaultSite, sum); err != nil {
		return sum, err
	}
	for _, col := range collections {
		if col.Settings.V.Structure != nil {
			if err := models.UpdateCollection(ctx, col, col.Title, col.Settings.V); err != nil {
				return sum, fmt.Errorf("collection %s: %w", col.Handle, err)
			}
		}
	}
	if err := importNavigation(ctx, filepath.Join(rootDir, "content"), defaultSite, sum); err != nil {
		return sum, err
	}
	if err := importTaxonomiesAndTerms(ctx, filepath.Join(rootDir, "content", "taxonomies"), defaultSite, sum); err != nil {
		return sum, err
	}
	if err := importGlobals(ctx, filepath.Join(rootDir, "content", "globals"), defaultSite, sum); err != nil {
		return sum, err
	}

	return sum, nil
}

// ParseFrontmatter splits a Statamic Markdown file (`---\nYAML\n---\nbody`) into
// its YAML frontmatter map and body text.
func ParseFrontmatter(raw []byte) (map[string]any, string, error) {
	trimmed := bytes.TrimSpace(raw)
	if !bytes.HasPrefix(trimmed, []byte("---")) {
		return map[string]any{}, string(raw), nil
	}
	rest := trimmed[3:]
	// Skip leading newline after ---
	if bytes.HasPrefix(rest, []byte("\r\n")) {
		rest = rest[2:]
	} else if bytes.HasPrefix(rest, []byte("\n")) {
		rest = rest[1:]
	}

	idx := bytes.Index(rest, []byte("\n---"))
	if idx < 0 {
		return map[string]any{}, string(raw), nil
	}
	yamlPart := rest[:idx]
	bodyPart := rest[idx+4:]
	bodyPart = bytes.TrimLeft(bodyPart, "\r\n")

	var data map[string]any
	if err := yaml.Unmarshal(yamlPart, &data); err != nil {
		return nil, "", err
	}
	if data == nil {
		data = map[string]any{}
	}
	return normalizeMap(data), string(bodyPart), nil
}

func importFieldsets(ctx context.Context, dir string, sum *Summary) error {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, de := range entries {
		if de.IsDir() || !isYAML(de.Name()) {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, de.Name()))
		if err != nil {
			return err
		}
		var data map[string]any
		if err := yaml.Unmarshal(raw, &data); err != nil {
			return fmt.Errorf("fieldset %s: %w", de.Name(), err)
		}
		handle := stripExt(de.Name())
		norm := normalizeMap(data)
		existing, err := model.Query[models.Fieldset]().WhereEq("handle", handle).First(ctx)
		if err != nil && !db.IsNotFound(err) {
			return err
		}
		if err == nil {
			if err := model.Update(ctx, &existing, db.Values{"data": db.NewJSON(norm)}); err != nil {
				return fmt.Errorf("update imported record: %w", err)
			}
		} else {
			rec := models.Fieldset{Handle: handle, Data: db.NewJSON(norm)}
			if err := model.Create(ctx, &rec); err != nil {
				return err
			}
		}
		sum.Fieldsets++
	}
	return nil
}

func importBlueprints(ctx context.Context, dir string, sum *Summary) error {
	if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !isYAML(d.Name()) {
			return err
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		var data map[string]any
		if err := yaml.Unmarshal(raw, &data); err != nil {
			return fmt.Errorf("blueprint %s: %w", p, err)
		}
		rel, _ := filepath.Rel(dir, p)
		rel = filepath.ToSlash(rel)
		nsDir := filepath.Dir(rel)
		ns := ""
		if nsDir != "." {
			ns = strings.ReplaceAll(nsDir, "/", ".")
		}
		handle := stripExt(filepath.Base(rel))
		norm := normalizeMap(data)

		existing, err := model.Query[models.Blueprint]().
			WhereEq("namespace", ns).
			WhereEq("handle", handle).
			First(ctx)
		if err != nil && !db.IsNotFound(err) {
			return err
		}
		if err == nil {
			if err := model.Update(ctx, &existing, db.Values{"data": db.NewJSON(norm)}); err != nil {
				return fmt.Errorf("update imported record: %w", err)
			}
		} else {
			rec := models.Blueprint{Namespace: ns, Handle: handle, Data: db.NewJSON(norm)}
			if err := model.Create(ctx, &rec); err != nil {
				return err
			}
		}
		sum.Blueprints++
		return nil
	})
}

func importRolesAndGroups(ctx context.Context, dir string, sum *Summary) error {
	if raw, err := os.ReadFile(filepath.Join(dir, "roles.yaml")); err == nil {
		var roles map[string]struct {
			Title       string   `yaml:"title"`
			Permissions []string `yaml:"permissions"`
		}
		if err := yaml.Unmarshal(raw, &roles); err != nil {
			return err
		}
		for handle, r := range roles {
			if r.Permissions == nil {
				r.Permissions = []string{}
			}
			existing, err := model.Query[models.Role]().WhereEq("handle", handle).First(ctx)
			if err != nil && !db.IsNotFound(err) {
				return err
			}
			if err == nil {
				if err := model.Update(ctx, &existing, db.Values{"title": r.Title, "permissions": db.NewJSON(r.Permissions)}); err != nil {
					return fmt.Errorf("update imported record: %w", err)
				}
			} else {
				rec := models.Role{Handle: handle, Title: r.Title, Permissions: db.NewJSON(r.Permissions)}
				if err := model.Create(ctx, &rec); err != nil {
					return err
				}
			}
			sum.Roles++
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	if raw, err := os.ReadFile(filepath.Join(dir, "groups.yaml")); err == nil {
		var groups map[string]struct {
			Title string   `yaml:"title"`
			Roles []string `yaml:"roles"`
		}
		if err := yaml.Unmarshal(raw, &groups); err != nil {
			return err
		}
		for handle, g := range groups {
			if g.Roles == nil {
				g.Roles = []string{}
			}
			existing, err := model.Query[models.Group]().WhereEq("handle", handle).First(ctx)
			if err != nil && !db.IsNotFound(err) {
				return err
			}
			if err == nil {
				if err := model.Update(ctx, &existing, db.Values{"title": g.Title, "roles": db.NewJSON(g.Roles)}); err != nil {
					return fmt.Errorf("update imported record: %w", err)
				}
			} else {
				rec := models.Group{Handle: handle, Title: g.Title, Roles: db.NewJSON(g.Roles)}
				if err := model.Create(ctx, &rec); err != nil {
					return err
				}
			}
			sum.Groups++
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func importUsers(ctx context.Context, dir string, sum *Summary) error {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, de := range entries {
		if de.IsDir() || !isYAML(de.Name()) {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, de.Name()))
		if err != nil {
			return err
		}
		var data map[string]any
		if err := yaml.Unmarshal(raw, &data); err != nil {
			return fmt.Errorf("user %s: %w", de.Name(), err)
		}
		data = normalizeMap(data)
		email := stripExt(de.Name())
		if e, ok := data["email"].(string); ok && e != "" {
			email = e
		}
		id, _ := data["id"].(string)
		if id == "" {
			id = uuid.NewString()
		}
		name, _ := data["name"].(string)
		if name == "" {
			name = email
		}

		super, _ := data["super"].(bool)
		var avatar *string
		if av, ok := data["avatar"].(string); ok && av != "" {
			avatar = &av
		}
		roles := toStringSlice(data["roles"])
		groups := toStringSlice(data["groups"])
		prefs, _ := data["preferences"].(map[string]any)
		if prefs == nil {
			prefs = map[string]any{}
		}
		// Keep extra custom fields in Data.
		custom := map[string]any{}
		for k, v := range data {
			switch k {
			case "id", "name", "email", "password", "password_hash", "remember_token", "two_factor_secret", "two_factor_recovery_codes", "super", "avatar", "roles", "groups", "preferences":
				continue
			default:
				custom[k] = v
			}
		}

		existing, err := model.Query[models.User]().WhereEq("email", email).First(ctx)
		if err != nil && !db.IsNotFound(err) {
			return err
		}
		if err == nil {
			if err := model.Update(ctx, &existing, db.Values{
				"name":        name,
				"super":       super,
				"avatar":      avatar,
				"roles":       db.NewJSON(roles),
				"groups":      db.NewJSON(groups),
				"preferences": db.NewJSON(prefs),
				"data":        db.NewJSON(custom),
			}); err != nil {
				return fmt.Errorf("update imported record: %w", err)
			}
		} else {
			rec := models.User{
				ID:    id,
				Name:  name,
				Email: email,

				Super:       super,
				Avatar:      avatar,
				Roles:       db.NewJSON(roles),
				Groups:      db.NewJSON(groups),
				Preferences: db.NewJSON(prefs),
				Data:        db.NewJSON(custom),
			}
			if err := model.Create(ctx, &rec); err != nil {
				return err
			}
		}
		sum.Users++
	}
	return nil
}

func importAssetContainers(ctx context.Context, dir string, sum *Summary) error {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, de := range entries {
		if de.IsDir() || !isYAML(de.Name()) {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, de.Name()))
		if err != nil {
			return err
		}
		var doc struct {
			Title            string `yaml:"title"`
			Disk             string `yaml:"disk"`
			AllowUploads     *bool  `yaml:"allow_uploads"`
			AllowDownloading *bool  `yaml:"allow_downloading"`
			AllowRenaming    *bool  `yaml:"allow_renaming"`
			AllowMoving      *bool  `yaml:"allow_moving"`
			CreateFolders    *bool  `yaml:"create_folders"`
		}
		if err := yaml.Unmarshal(raw, &doc); err != nil {
			return err
		}
		handle := stripExt(de.Name())
		if doc.Title == "" {
			doc.Title = handle
		}
		if doc.Disk == "" {
			doc.Disk = "s3"
		}
		settings := models.AssetContainerSettings{
			AllowUploads:     boolDefault(doc.AllowUploads, true),
			AllowDownloading: boolDefault(doc.AllowDownloading, true),
			AllowRenaming:    boolDefault(doc.AllowRenaming, true),
			AllowMoving:      boolDefault(doc.AllowMoving, true),
			CreateFolders:    boolDefault(doc.CreateFolders, true),
		}
		existing, err := model.Query[models.AssetContainer]().WhereEq("handle", handle).First(ctx)
		if err != nil && !db.IsNotFound(err) {
			return err
		}
		if err == nil {
			if err := model.Update(ctx, &existing, db.Values{"title": doc.Title, "disk": doc.Disk, "settings": db.NewJSON(settings)}); err != nil {
				return fmt.Errorf("update imported record: %w", err)
			}
		} else {
			rec := models.AssetContainer{Handle: handle, Title: doc.Title, Disk: doc.Disk, Settings: db.NewJSON(settings)}
			if err := model.Create(ctx, &rec); err != nil {
				return err
			}
		}
		sum.Containers++
	}
	return nil
}

var datedEntryFilename = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})\.(.+)$`)

func importCollectionsAndEntries(ctx context.Context, dir, defaultSite string, sum *Summary, colMap map[string]*models.Collection) error {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}

	origins := map[string]bool{}
	for _, de := range entries {
		if de.IsDir() || !isYAML(de.Name()) {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, de.Name()))
		if err != nil {
			return err
		}
		var doc map[string]any
		if err := yaml.Unmarshal(raw, &doc); err != nil {
			return fmt.Errorf("collection %s: %w", de.Name(), err)
		}
		handle := stripExt(de.Name())
		title, _ := doc["title"].(string)
		if title == "" {
			title = handle
		}
		var settings models.CollectionSettings
		if err := yaml.Unmarshal(raw, &settings); err != nil {
			return fmt.Errorf("settings %s: %w", de.Name(), err)
		}
		if rStr, ok := doc["route"].(string); ok && rStr != "" {
			if settings.Routes == nil {
				settings.Routes = map[string]string{}
			}
			settings.Routes[defaultSite] = rStr
		}
		if dateBool, ok := doc["date"].(bool); ok {
			settings.Dated = dateBool
		}
		if settings.Access == "" {
			settings.Access, _ = settings.Inject["protect"].(string)
		}
		settings.Access = models.TidyAccess(settings.Access)

		var col models.Collection
		existing, err := model.Query[models.Collection]().WhereEq("handle", handle).First(ctx)
		if err != nil && !db.IsNotFound(err) {
			return err
		}
		if err == nil {
			if err := model.Update(ctx, &existing, db.Values{"title": title, "settings": db.NewJSON(settings)}); err != nil {
				return fmt.Errorf("update imported record: %w", err)
			}
			col = existing
		} else {
			col = models.Collection{Handle: handle, Title: title, Settings: db.NewJSON(settings)}
			if err := model.Create(ctx, &col); err != nil {
				return err
			}
		}
		colCopy := col
		colMap[handle] = &colCopy
		sum.Collections++
	}

	// Import entry markdown files under content/collections/<handle>/[site/]*.md
	for _, de := range entries {
		if !de.IsDir() {
			continue
		}
		colHandle := de.Name()
		col := colMap[colHandle]
		colDir := filepath.Join(dir, colHandle)
		err := filepath.WalkDir(colDir, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(strings.ToLower(d.Name()), ".md") {
				return err
			}
			raw, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			fm, body, err := ParseFrontmatter(raw)
			if err != nil {
				return fmt.Errorf("entry %s: %w", p, err)
			}

			// Determine site (subdirectory name if multi-site, else defaultSite)
			site := defaultSite
			rel, _ := filepath.Rel(colDir, p)
			relDir := filepath.Dir(filepath.ToSlash(rel))
			if relDir != "." && relDir != "" {
				site = strings.Split(relDir, "/")[0]
			}

			base := stripExt(d.Name())
			published := true
			if strings.HasPrefix(base, "_") {
				published = false
				base = strings.TrimPrefix(base, "_")
			}
			if pubVal, ok := fm["published"].(bool); ok {
				published = pubVal
			}

			slug := base
			var entryDate *time.Time
			if m := datedEntryFilename.FindStringSubmatch(base); len(m) == 3 {
				if parsed, err := time.Parse("2006-01-02", m[1]); err == nil {
					entryDate = &parsed
				}
				slug = m[2]
			}
			if s, ok := fm["slug"].(string); ok && s != "" {
				slug = s
			}
			if dVal, ok := fm["date"]; ok {
				if t := parseTimeAny(dVal); t != nil {
					entryDate = t
				}
			}

			id, _ := fm["id"].(string)
			if id == "" {
				id = uuid.NewString()
			}
			var originID *string
			if orig, ok := fm["origin"].(string); ok && orig != "" {
				originID = &orig
			}
			bp, _ := fm["blueprint"].(string)
			if bp == "" {
				bp = colHandle
			}

			// Preserve body in Data["content"] if non-empty and content isn't already in frontmatter (Bard).
			if strings.TrimSpace(body) != "" {
				if _, hasContent := fm["content"]; !hasContent {
					fm["content"] = body
				}
			}
			// Remove column-level metadata from Data catch-all while keeping Statamic fields intact.
			delete(fm, "id")
			delete(fm, "published")
			delete(fm, "origin")

			entry := models.Entry{
				ID:         id,
				Site:       site,
				OriginID:   originID,
				Published:  published,
				Slug:       slug,
				Date:       entryDate,
				Collection: colHandle,
				Blueprint:  bp,
				Data:       db.NewJSON(fm),
			}
			// Without a rule of the same name, nobody can see what was protected.
			protect, _ := fm["protect"].(string)
			entry.Access = models.TidyAccess(protect)
			entry.Status = entry.ComputeStatus(col, time.Now().UTC())
			entry.URI = entry.ComputeURI(col)

			existing, findErr := model.Find[models.Entry](ctx, id)
			if findErr != nil && !db.IsNotFound(findErr) {
				return findErr
			}
			if findErr == nil {
				if _, err := db.Table("cms_entry_index").WhereEq("entry_id", id).Delete(ctx); err != nil {
					return err
				}
				if err := model.Update(ctx, &existing, db.Values{
					"version":    existing.Version + 1,
					"site":       entry.Site,
					"origin_id":  entry.OriginID,
					"published":  entry.Published,
					"status":     entry.Status,
					"slug":       entry.Slug,
					"uri":        entry.URI,
					"date":       entry.Date,
					"collection": entry.Collection,
					"blueprint":  entry.Blueprint,
					"data":       entry.Data,
					"access":     entry.Access,
				}); err != nil {
					return fmt.Errorf("update imported record: %w", err)
				}
			} else {
				if err := model.Create(ctx, &entry); err != nil {
					return err
				}
			}
			if originID != nil {
				origins[*originID] = true
			}
			sum.Entries++
			return nil
		})
		if err != nil {
			return err
		}
	}
	// Translations are as protected as their original, whichever came first and
	// whatever they say themselves.
	for id := range origins {
		origin, err := model.Find[models.Entry](ctx, id)
		if db.IsNotFound(err) {
			continue
		}
		if err != nil {
			return err
		}
		if origin.OriginID != nil && origins[*origin.OriginID] {
			continue // the first original covers it
		}
		if err := models.ShareAccess(ctx, &origin); err != nil {
			return err
		}
	}
	return nil
}

func importTrees(ctx context.Context, dir, kind, defaultSite string, sum *Summary) error {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, de := range entries {
		if de.IsDir() || !isYAML(de.Name()) {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, de.Name()))
		if err != nil {
			return err
		}
		var doc struct {
			Tree []models.TreeNode `yaml:"tree"`
		}
		if err := yaml.Unmarshal(raw, &doc); err != nil {
			return err
		}
		handle := stripExt(de.Name())
		existing, err := model.Query[models.Tree]().
			WhereEq("handle", handle).
			WhereEq("type", kind).
			WhereEq("site", defaultSite).
			First(ctx)
		if err == nil {
			if err := model.Update(ctx, &existing, db.Values{"tree": db.NewJSON(doc.Tree)}); err != nil {
				return err
			}
		} else {
			rec := models.Tree{
				Handle:   handle,
				Type:     kind,
				Site:     defaultSite,
				Tree:     db.NewJSON(doc.Tree),
				Settings: db.NewJSON(map[string]any{}),
			}
			if err := model.Create(ctx, &rec); err != nil {
				return err
			}
		}
		sum.Trees++
	}
	return nil
}

// importNavigation imports menus: their titles from one folder, and their items
// from another, which has a folder for each site if there are several.
func importNavigation(ctx context.Context, content, defaultSite string, sum *Summary) error {
	dir := filepath.Join(content, "navigation")
	files, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	for _, de := range files {
		if de.IsDir() || !isYAML(de.Name()) {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, de.Name()))
		if err != nil {
			return err
		}
		var doc struct {
			Title    string `yaml:"title"`
			MaxDepth int    `yaml:"max_depth"`
		}
		if err := yaml.Unmarshal(raw, &doc); err != nil {
			return err
		}
		settings := db.NewJSON(map[string]any{"title": doc.Title, "max_depth": doc.MaxDepth})
		menu, err := models.FindNavigation(ctx, stripExt(de.Name()), defaultSite)
		if db.IsNotFound(err) {
			menu = models.Tree{
				Handle: stripExt(de.Name()), Type: models.Navigation, Site: defaultSite,
				Tree: db.NewJSON([]models.TreeNode{}), Settings: settings,
			}
			err = model.Create(ctx, &menu)
		} else if err == nil {
			err = model.Update(ctx, &menu, db.Values{"settings": settings})
		}
		if err != nil {
			return err
		}
	}
	trees := filepath.Join(content, "trees", "navigation")
	if err := importTrees(ctx, trees, models.Navigation, defaultSite, sum); err != nil {
		return err
	}
	return importTrees(ctx, filepath.Join(trees, defaultSite), models.Navigation, defaultSite, sum)
}

func importTaxonomiesAndTerms(ctx context.Context, dir, defaultSite string, sum *Summary) error {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	taxMap := map[string]*models.Taxonomy{}
	for _, de := range entries {
		if de.IsDir() || !isYAML(de.Name()) {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, de.Name()))
		if err != nil {
			return err
		}
		var doc map[string]any
		if err := yaml.Unmarshal(raw, &doc); err != nil {
			return err
		}
		handle := stripExt(de.Name())
		title, _ := doc["title"].(string)
		if title == "" {
			title = handle
		}
		var settings models.TaxonomySettings
		if err := yaml.Unmarshal(raw, &settings); err != nil {
			return fmt.Errorf("settings %s: %w", de.Name(), err)
		}

		var tax models.Taxonomy
		existing, err := model.Query[models.Taxonomy]().WhereEq("handle", handle).First(ctx)
		if err != nil && !db.IsNotFound(err) {
			return err
		}
		if err == nil {
			if err := model.Update(ctx, &existing, db.Values{"title": title, "settings": db.NewJSON(settings)}); err != nil {
				return fmt.Errorf("update imported record: %w", err)
			}
			tax = existing
		} else {
			tax = models.Taxonomy{Handle: handle, Title: title, Settings: db.NewJSON(settings)}
			if err := model.Create(ctx, &tax); err != nil {
				return err
			}
		}
		taxCopy := tax
		taxMap[handle] = &taxCopy
		sum.Taxonomies++
	}

	for _, de := range entries {
		if !de.IsDir() {
			continue
		}
		taxHandle := de.Name()
		tax := taxMap[taxHandle]
		termFiles, err := os.ReadDir(filepath.Join(dir, taxHandle))
		if err != nil {
			return err
		}
		for _, tf := range termFiles {
			if tf.IsDir() || !isYAML(tf.Name()) {
				continue
			}
			raw, err := os.ReadFile(filepath.Join(dir, taxHandle, tf.Name()))
			if err != nil {
				return err
			}
			var data map[string]any
			if err := yaml.Unmarshal(raw, &data); err != nil {
				return err
			}
			data = normalizeMap(data)
			slug := stripExt(tf.Name())
			bp, _ := data["blueprint"].(string)
			if bp == "" {
				bp = taxHandle
			}
			term := models.Term{
				Site:      defaultSite,
				Slug:      slug,
				Taxonomy:  taxHandle,
				Blueprint: bp,
				Data:      db.NewJSON(data),
			}
			term.URI = term.ComputeURI(tax)

			existing, findErr := model.Query[models.Term]().
				WhereEq("taxonomy", taxHandle).
				WhereEq("slug", slug).
				WhereEq("site", defaultSite).
				First(ctx)
			if findErr != nil && !db.IsNotFound(findErr) {
				return findErr
			}
			if findErr == nil {
				if err := model.Update(ctx, &existing, db.Values{"uri": term.URI, "blueprint": term.Blueprint, "data": term.Data}); err != nil {
					return fmt.Errorf("update imported record: %w", err)
				}
			} else {
				if err := model.Create(ctx, &term); err != nil {
					return err
				}
			}
			sum.Terms++
		}
	}
	return nil
}

func importGlobals(ctx context.Context, dir, defaultSite string, sum *Summary) error {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, de := range entries {
		if de.IsDir() || !isYAML(de.Name()) {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, de.Name()))
		if err != nil {
			return err
		}
		var doc map[string]any
		if err := yaml.Unmarshal(raw, &doc); err != nil {
			return err
		}
		doc = normalizeMap(doc)
		handle := stripExt(de.Name())
		title, _ := doc["title"].(string)
		if title == "" {
			title = handle
		}
		varsData, _ := doc["data"].(map[string]any)
		if varsData == nil {
			varsData = map[string]any{}
		}

		existing, err := model.Query[models.GlobalSet]().WhereEq("handle", handle).First(ctx)
		if err != nil && !db.IsNotFound(err) {
			return err
		}
		if err == nil {
			if err := model.Update(ctx, &existing, db.Values{"title": title}); err != nil {
				return fmt.Errorf("update imported record: %w", err)
			}
		} else {
			gs := models.GlobalSet{Handle: handle, Title: title, Settings: db.NewJSON(map[string]any{})}
			if err := model.Create(ctx, &gs); err != nil {
				return err
			}
		}

		existingVar, err := model.Query[models.GlobalVariables]().
			WhereEq("handle", handle).
			WhereEq("site", defaultSite).
			First(ctx)
		if err != nil && !db.IsNotFound(err) {
			return err
		}
		if err == nil {
			if err := model.Update(ctx, &existingVar, db.Values{"data": db.NewJSON(varsData)}); err != nil {
				return fmt.Errorf("update imported record: %w", err)
			}
		} else {
			gv := models.GlobalVariables{Handle: handle, Site: defaultSite, Data: db.NewJSON(varsData)}
			if err := model.Create(ctx, &gv); err != nil {
				return err
			}
		}
		sum.Globals++
	}
	return nil
}

func isYAML(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return ext == ".yaml" || ext == ".yml"
}

func stripExt(name string) string {
	return strings.TrimSuffix(name, filepath.Ext(name))
}

func boolDefault(v *bool, def bool) bool {
	if v == nil {
		return def
	}
	return *v
}

func toStringSlice(v any) []string {
	switch s := v.(type) {
	case []string:
		return s
	case []any:
		out := make([]string, 0, len(s))
		for _, item := range s {
			if str, ok := item.(string); ok {
				out = append(out, str)
			}
		}
		return out
	default:
		return []string{}
	}
}

func parseTimeAny(v any) *time.Time {
	switch t := v.(type) {
	case time.Time:
		return &t
	case int:
		tm := time.Unix(int64(t), 0).UTC()
		return &tm
	case int64:
		tm := time.Unix(t, 0).UTC()
		return &tm
	case string:
		for _, layout := range []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02 15:04", "2006-01-02"} {
			if parsed, err := time.Parse(layout, t); err == nil {
				return &parsed
			}
		}
		if secs, err := strconv.ParseInt(t, 10, 64); err == nil {
			tm := time.Unix(secs, 0).UTC()
			return &tm
		}
	}
	return nil
}

// normalizeMap recursively ensures YAML maps decode cleanly into JSON-serializable map[string]any.
func normalizeMap(in map[string]any) map[string]any {
	if in == nil {
		return map[string]any{}
	}
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = normalizeValue(v)
	}
	return out
}

func normalizeValue(v any) any {
	switch x := v.(type) {
	case map[string]any:
		return normalizeMap(x)
	case map[any]any:
		m := make(map[string]any, len(x))
		for k, val := range x {
			m[fmt.Sprint(k)] = normalizeValue(val)
		}
		return m
	case []any:
		arr := make([]any, len(x))
		for i, item := range x {
			arr[i] = normalizeValue(item)
		}
		return arr
	default:
		return v
	}
}
