package frontend

import (
	"slices"
	"strings"

	"go.laravel.com/model"

	"github.com/ekrist1/gocms/assets"
	"github.com/ekrist1/gocms/blueprint"
	"github.com/ekrist1/gocms/models"
)

// Preload one level. Recursing through related entries could follow cycles.
func (s *resolver) preload(rows []models.Entry) {
	var ids []string
	paths := map[string][]string{}
	for _, entry := range rows {
		fields := s.schema("collections."+entry.Collection, entry.Blueprint)
		_ = blueprint.WalkValues(s.ctx, fields, entry.Data.V, func(f blueprint.ResolvedField, row map[string]any) error {
			if f.Type != "entries" && f.Type != "assets" && f.Type != "link" {
				return nil
			}
			for _, ref := range texts(row[f.Handle]) {
				if f.Type == "entries" || strings.HasPrefix(ref, "entry::") {
					ids = append(ids, strings.TrimPrefix(ref, "entry::"))
					continue
				}
				container, path, ok := assets.SplitRef(ref)
				if !ok {
					container, _ = f.Raw["container"].(string)
					path = ref
				}
				if container == "" {
					continue
				}
				key := container + "::" + path
				if _, ok := s.metadata[key]; !ok {
					s.metadata[key] = models.AssetMeta{}
					paths[container] = append(paths[container], path)
				}
			}
			return nil
		})
	}
	s.loadRelated(ids)
	for container, list := range paths {
		for batch := range slices.Chunk(list, 300) {
			items, err := model.Query[models.AssetMeta]().WhereEq("container", container).WhereIn("path", batch).Get(s.ctx)
			if err != nil {
				continue
			}
			for _, item := range items {
				s.metadata[container+"::"+item.Path] = item
			}
		}
	}
}

func (s *resolver) loadRelated(ids []string) {
	var missing []string
	for _, id := range ids {
		if _, ok := s.related[id]; !ok {
			s.related[id] = nil
			missing = append(missing, id)
		}
	}
	if len(missing) == 0 {
		return
	}
	q, err := s.visible()
	if err != nil {
		return
	}
	for batch := range slices.Chunk(missing, 300) {
		rows, err := q.WhereEq("site", s.site).WhereIn("id", batch).Get(s.ctx)
		if err != nil {
			continue
		}
		for _, row := range rows {
			s.related[row.ID] = s.entry(row)
		}
	}
}
