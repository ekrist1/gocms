package commands

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"go/format"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"

	"go.laravel.com/console"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/schema"

	"github.com/ekrist1/gocms/blueprint"
	"github.com/ekrist1/gocms/content"
	"github.com/ekrist1/gocms/field"
	"github.com/ekrist1/gocms/models"
)

type Reindex struct{ migrate bool }

func (*Reindex) Name() string        { return "cms:reindex" }
func (*Reindex) Description() string { return "Rebuild the entry search and asset index" }
func (cmd *Reindex) Flags(f *flag.FlagSet) {
	f.BoolVar(&cmd.migrate, "migrate", false, "Apply field migrations and publish changed records")
}

func (cmd *Reindex) Run(ctx context.Context, c *console.Console) error {
	if err := content.Reindex(ctx, cmd.migrate); err != nil {
		return err
	}
	c.Successf("Rebuilt the entry index")
	return nil
}

type Doctor struct{}

func (*Doctor) Name() string { return "cms:doctor" }
func (*Doctor) Description() string {
	return "Check migrations, blueprint imports and field registrations"
}

func (*Doctor) Run(ctx context.Context, c *console.Console) error {
	for _, table := range []string{"entries", "cms_search_documents", "cms_entry_index", "cms_seo_pages", "blueprints"} {
		ok, err := schema.HasTable(ctx, table)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("missing %s, run migrations", table)
		}
	}
	if db.From(ctx).Dialect() == db.SQLite {
		if _, err := db.Table("cms_search_fts").WhereRaw("cms_search_fts MATCH ?", "doctor").Count(ctx); err != nil {
			return fmt.Errorf("SQLite FTS5 search unavailable: %w", err)
		}
	}
	defs, err := model.Query[models.Blueprint]().Get(ctx)
	if err != nil {
		return err
	}
	var issues []error
	for _, def := range defs {
		s, err := blueprint.Resolve(ctx, &def)
		if err != nil {
			issues = append(issues, fmt.Errorf("%s/%s: %w", def.Namespace, def.Handle, err))
			continue
		}
		for _, f := range s.Fields {
			if _, ok := field.From(ctx).Get(f.Type); !ok && !slices.Contains(field.Core, f.Type) {
				issues = append(issues, fmt.Errorf("%s/%s.%s uses unregistered type %s", def.Namespace, def.Handle, f.Handle, f.Type))
			}
		}
	}
	if len(issues) > 0 {
		return errors.Join(issues...)
	}
	c.Successf("Checked migrations and %d blueprints with %d custom field types", len(defs), len(field.From(ctx).All()))
	return nil
}

type MakeAddon struct{ name string }

func (*MakeAddon) Name() string        { return "cms:make-addon" }
func (*MakeAddon) Description() string { return "Create a Laravel Go package with a dashboard widget" }
func (cmd *MakeAddon) Flags(f *flag.FlagSet) {
	f.StringVar(&cmd.name, "name", "", "Lowercase Go package name")
}

func (cmd *MakeAddon) Run(_ context.Context, c *console.Console) error {
	name := cmd.name
	if !regexp.MustCompile("^[a-z][a-z0-9]*$").MatchString(name) || !token.IsIdentifier(name) || name == "main" || name == "init" {
		return errors.New("choose a lowercase Go package name")
	}
	source, err := format.Source(fmt.Appendf(nil, `package %[1]s

import (
 "embed"
 laravel "go.laravel.com"
 "github.com/ekrist1/gocms/panel"
)

//go:embed widget.html
var views embed.FS

type Addon struct{}
func (Addon) Register(app *laravel.Registrar) error {
 app.Views("%[1]s",views)
 panel.For(app).Component(panel.Component{
 Handle:"%[1]s",Label:"%[1]s",Placement:panel.Dashboard,View:"%[1]s::widget",
 })
 return nil
}
`, name))
	if err != nil {
		return err
	}
	if err := os.Mkdir(name, 0755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(name, "addon.go"), source, 0644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(name, "widget.html"), []byte("<section><h2>"+name+"</h2></section>\n"), 0644); err != nil {
		return err
	}
	c.Successf("Register %s.Addon{} in your application's Packages", name)
	return nil
}
