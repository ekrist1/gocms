package commands

import (
	"context"
	"flag"
	"fmt"

	"go.laravel.com/console"

	"github.com/ekrist1/gocms/content"
	"github.com/ekrist1/gocms/search"
)

type Search struct {
	Action      string
	index, site string
}

func (s *Search) Name() string        { return "cms:search:" + s.Action }
func (s *Search) Description() string { return "Search indexes (" + s.Action + ")" }
func (s *Search) Flags(f *flag.FlagSet) {
	f.StringVar(&s.index, "index", "", "Index handle")
	f.StringVar(&s.site, "site", "", "Limit to one site")
}

func (s *Search) Run(ctx context.Context, c *console.Console) error {
	switch s.Action {
	case "reindex":
		return content.ReindexSearch(ctx, s.index, s.site)
	case "clear":
		if s.index == "" {
			return fmt.Errorf("choose an index with --index")
		}
		return search.Clear(ctx, s.index, s.site)
	case "status":
		rows, err := search.Statuses(ctx, s.site)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if s.index == "" || row.Handle == s.index {
				c.Successf("%s  %d documents, %d outdated", row.Handle, row.Documents, row.Stale)
			}
		}
	}
	return nil
}
