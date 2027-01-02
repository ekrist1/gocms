package api

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/blueprint"
	"github.com/ekrist1/gocms/content"
	"github.com/ekrist1/gocms/models"
)

// CollectionsController handles REST API requests for Statamic collections, entries, and trees.
type CollectionsController struct {
	DefaultSite string
	Access      AccessCheck
}

// AccessCheck returns the access to store, or the part of it that doesn't exist.
type AccessCheck func(ctx context.Context, chosen, current string, forFiles bool) (stored string, ok bool, err error)

// choose sets access to what someone chose, or answers why it can't be used.
func (check AccessCheck) choose(r *web.Request, access *string, current string, forFiles bool) *web.Response {
	stored, ok, err := check(r, *access, current, forFiles)
	if err != nil {
		return web.Fail(err)
	}
	if !ok {
		return ErrorJSON(http.StatusUnprocessableEntity, "There is no access rule or group named "+strconv.Quote(stored)+".")
	}
	*access = stored
	return nil
}

// setting is choose for a collection or container. Leaving the access out keeps
// it, so that nothing opens by accident. Send "public" to remove it.
func (check AccessCheck) setting(r *web.Request, access *string, current string, forFiles bool) *web.Response {
	if *access == "" {
		*access = current
		return nil
	}
	if refused := check.choose(r, access, current, forFiles); refused != nil {
		return refused
	}
	if *access == models.Public {
		*access = ""
	}
	return nil
}

type collectionPayload struct {
	Handle   string                    `json:"handle"`
	Title    string                    `json:"title"`
	Settings models.CollectionSettings `json:"settings"`
}

func (c *CollectionsController) IndexCollections(r *web.Request) *web.Response {
	cols, err := model.Query[models.Collection]().OrderBy("title").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	return Envelope(cols)
}

func (c *CollectionsController) ShowCollection(r *web.Request) *web.Response {
	handle := r.PathValue("collection")
	col, err := model.Query[models.Collection]().WhereEq("handle", handle).First(r)
	if err != nil {
		return web.Fail(err)
	}
	return Envelope(col)
}

func (c *CollectionsController) StoreCollection(r *web.Request) *web.Response {
	in, err := r.Bind[collectionPayload]()
	if err != nil {
		return web.Fail(err)
	}
	in.Title = strings.TrimSpace(in.Title)
	in.Handle = ensureHandle(in.Handle, in.Title)
	if refused := c.Access.setting(r, &in.Settings.Access, "", false); refused != nil {
		return refused
	}
	if in.Settings.Structure != nil && in.Settings.Structure.MaxDepth < 0 {
		return ErrorJSON(422, "Maximum depth cannot be negative.")
	}
	for _, pattern := range in.Settings.Routes {
		if !models.ValidRoute(pattern) {
			return ErrorJSON(422, models.ErrInvalidRoute.Error())
		}
	}
	if in.Handle == "" || in.Title == "" {
		return ErrorJSON(http.StatusUnprocessableEntity, "handle and title are required")
	}

	col := models.Collection{
		Handle:   in.Handle,
		Title:    in.Title,
		Settings: db.NewJSON(in.Settings),
	}
	if err := model.Create(r, &col); err != nil {
		return web.Fail(err)
	}
	return CreatedEnvelope(col)
}

func (c *CollectionsController) UpdateCollection(r *web.Request) *web.Response {
	handle := r.PathValue("collection")
	col, err := model.Query[models.Collection]().WhereEq("handle", handle).First(r)
	if err != nil {
		return web.Fail(err)
	}
	in, err := r.Bind[collectionPayload]()
	if err != nil {
		return web.Fail(err)
	}
	if refused := c.Access.setting(r, &in.Settings.Access, col.Settings.V.Access, false); refused != nil {
		return refused
	}
	title := strings.TrimSpace(in.Title)
	if title == "" {
		title = col.Title
	}
	if err := models.UpdateCollection(r, &col, title, in.Settings); err != nil {
		if errors.Is(err, models.ErrStructure) || errors.Is(err, models.ErrInvalidRoute) || errors.Is(err, models.ErrRouteConflict) {
			return ErrorJSON(422, err.Error())
		}
		return web.Fail(err)
	}
	return Envelope(col)
}

func (c *CollectionsController) DestroyCollection(r *web.Request) *web.Response {
	handle := r.PathValue("collection")
	col, err := model.Query[models.Collection]().WhereEq("handle", handle).First(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := models.DeleteCollection(r, &col); err != nil {
		return web.Fail(err)
	}
	return web.NoContent()
}

// --- Entries ---

type entryPayload struct {
	Version   *int64         `json:"version"`
	ID        string         `json:"id"`
	Site      string         `json:"site"`
	OriginID  *string        `json:"origin_id"`
	Published *bool          `json:"published"`
	Slug      string         `json:"slug"`
	URI       *string        `json:"uri"`
	Date      *string        `json:"date"`
	Order     *int64         `json:"order"`
	Blueprint string         `json:"blueprint"`
	Access    *string        `json:"access"`
	Data      map[string]any `json:"data"`
}

func (c *CollectionsController) IndexEntries(r *web.Request) *web.Response {
	handle := r.PathValue("collection")
	col, err := model.Query[models.Collection]().WhereEq("handle", handle).First(r)
	if err != nil {
		return web.Fail(err)
	}

	q, err := readableEntries(r)
	if err != nil {
		return web.Fail(err)
	}
	q = q.WhereEq("collection", handle)
	if site := strings.TrimSpace(r.URL.Query().Get("site")); site != "" {
		q = q.WhereEq("site", site)
	} else {
		q = q.WhereEq("site", querySite(r, c.DefaultSite))
	}
	admin, err := readsAll(r)
	if err != nil {
		return web.Fail(err)
	}
	if !admin {
		for key := range r.URL.Query() {
			if strings.HasPrefix(key, "filter[") {
				name, _, _ := strings.Cut(strings.TrimSuffix(strings.TrimPrefix(key, "filter["), "]"), ":")
				switch name {
				case "slug", "id", "uri", "date":
				default:
					return ErrorJSON(422, "Only public columns may be filtered.")
				}
			}
		}
		for _, name := range strings.Split(r.URL.Query().Get("sort"), ",") {
			switch strings.TrimPrefix(name, "-") {
			case "", "slug", "id", "date", "created_at", "updated_at", "order":
			default:
				return ErrorJSON(422, "Only public columns may be sorted.")
			}
		}
	}
	q = applyEntryFilters(q, r)
	allowedSort := map[string]string{
		"id":         "id",
		"date":       "date",
		"order":      "order",
		"slug":       "slug",
		"status":     "status",
		"created_at": "created_at",
		"updated_at": "updated_at",
		"title":      "data->title",
	}
	defaultSort := col.Settings.V.SortField
	if !admin && (allowedSort[defaultSort] == "" || defaultSort == "title") {
		defaultSort = ""
	}
	if defaultSort == "" {
		if col.Settings.V.Dated {
			defaultSort = "date"
		} else {
			defaultSort = "created_at"
		}
	}
	defaultDesc := strings.EqualFold(col.Settings.V.SortDir, "desc") || col.Settings.V.SortDir == ""
	if col.Settings.V.Structure != nil {
		defaultSort, defaultDesc = "order", false
	}
	q = applySort(q, r.URL.Query().Get("sort"), allowedSort, defaultSort, defaultDesc)

	page, err := q.Paginate(r, r.Page(queryLimit(r, 25)))
	if err != nil {
		return web.Fail(err)
	}

	fields := queryFields(r)
	schemas := map[string]*blueprint.ResolvedSchema{}
	var problem error
	mapped := page.WithQueryString().Map(func(e models.Entry) map[string]any {
		if !admin {
			if problem != nil {
				return nil
			}
			var result map[string]any
			result, problem = deliverEntry(r, col, e, fields, schemas)
			return result
		}
		return serializeEntry(e, fields)
	})
	if problem != nil {
		return web.Fail(problem)
	}
	return web.JSON(mapped)
}

func (c *CollectionsController) ShowEntry(r *web.Request) *web.Response {
	handle := r.PathValue("collection")
	idOrSlug := r.PathValue("entry")

	entry, err := findEntry(r, handle, idOrSlug, querySite(r, c.DefaultSite))
	if err != nil {
		return web.Fail(err)
	}
	admin, err := readsAll(r)
	if err != nil {
		return web.Fail(err)
	}
	if admin {
		return Envelope(serializeEntry(entry, queryFields(r)))
	}
	col, err := model.Query[models.Collection]().WhereEq("handle", handle).First(r)
	if err != nil {
		return web.Fail(err)
	}
	item, err := deliverEntry(r, col, entry, queryFields(r), map[string]*blueprint.ResolvedSchema{})
	if err != nil {
		return web.Fail(err)
	}
	return Envelope(item)
}

func (c *CollectionsController) StoreEntry(r *web.Request) *web.Response {
	handle := r.PathValue("collection")
	col, err := model.Query[models.Collection]().WhereEq("handle", handle).First(r)
	if err != nil {
		return web.Fail(err)
	}

	in, err := r.Bind[entryPayload]()
	if err != nil {
		return web.Fail(err)
	}
	if in.Data == nil {
		in.Data = map[string]any{}
	}
	site := in.Site
	if site == "" {
		site = querySite(r, c.DefaultSite)
	}
	bpHandle := in.Blueprint
	slug := strings.TrimSpace(in.Slug)
	if slug == "" {
		if t, ok := in.Data["title"].(string); ok {
			slug = slugify(t)
		}
	}
	if slug == "" {
		return ErrorJSON(http.StatusUnprocessableEntity, "slug or data.title is required")
	}

	entryDate, err := parseTimeOptional(in.Date)
	if err != nil {
		return ErrorJSON(http.StatusUnprocessableEntity, err.Error())
	}
	if entryDate == nil && col.Settings.V.Dated {
		now := time.Now().UTC()
		entryDate = &now
	}

	published := col.Settings.V.DefaultPublishState
	if in.Published != nil {
		published = *in.Published
	}

	entry := models.Entry{
		ID:         strings.TrimSpace(in.ID),
		Site:       site,
		OriginID:   in.OriginID,
		Published:  published,
		Slug:       slug,
		URI:        in.URI,
		Date:       entryDate,
		Order:      in.Order,
		Collection: handle,
		Blueprint:  bpHandle,
		Data:       db.NewJSON(in.Data),
	}
	if in.Access != nil {
		if refused := c.Access.choose(r, in.Access, "", false); refused != nil {
			return refused
		}
		entry.Access = *in.Access
	}
	if entry.ID == "" {
		entry.ID = uuid.NewString()
	}
	entry.Status = entry.ComputeStatus(&col, time.Now().UTC())
	if entry.URI == nil {
		entry.URI = entry.ComputeURI(&col)
	}

	if _, err := content.Save(r, &entry, content.Change{Create: true, Author: revisionAuthor(r)}); err != nil {
		if rejected, ok := errors.AsType[models.Rejection](err); ok {
			return ErrorJSON(http.StatusUnprocessableEntity, "The entry was not accepted.", rejected)
		}
		if errors.Is(err, models.ErrOrigin) || errors.Is(err, models.ErrRouteConflict) || errors.Is(err, models.ErrInvalidRoute) {
			return ErrorJSON(422, err.Error())
		}
		return web.Fail(err)
	}
	return CreatedEnvelope(serializeEntry(entry, nil))
}

func (c *CollectionsController) UpdateEntry(r *web.Request) *web.Response {
	handle := r.PathValue("collection")
	idOrSlug := r.PathValue("entry")

	col, err := model.Query[models.Collection]().WhereEq("handle", handle).First(r)
	if err != nil {
		return web.Fail(err)
	}
	entry, err := findEntry(r, handle, idOrSlug, querySite(r, c.DefaultSite))
	if err != nil {
		return web.Fail(err)
	}

	in, err := r.Bind[entryPayload]()
	if err != nil {
		return web.Fail(err)
	}

	mergedData := map[string]any{}
	maps.Copy(mergedData, models.CloneData(entry.Data.V))
	if in.Data != nil {
		if r.Method == http.MethodPut {
			mergedData = in.Data
		} else {
			maps.Copy(mergedData, in.Data)
		}
	}

	bpHandle := entry.Blueprint
	if in.Blueprint != "" {
		bpHandle = in.Blueprint
	}
	if in.Version != nil {
		entry.Version = *in.Version
	}
	if in.Slug != "" {
		entry.Slug = strings.TrimSpace(in.Slug)
	}
	if in.Published != nil {
		entry.Published = *in.Published
	}
	if in.Date != nil {
		d, err := parseTimeOptional(in.Date)
		if err != nil {
			return ErrorJSON(http.StatusUnprocessableEntity, err.Error())
		}
		entry.Date = d
	}
	if in.Access != nil {
		if refused := c.Access.choose(r, in.Access, entry.Access, false); refused != nil {
			return refused
		}
		entry.Access = *in.Access
	}
	if in.Order != nil {
		entry.Order = in.Order
	}
	entry.Blueprint = bpHandle
	entry.Data = db.NewJSON(mergedData)
	entry.Status = entry.ComputeStatus(&col, time.Now().UTC())
	if in.URI != nil {
		entry.URI = in.URI
	} else {
		entry.URI = entry.ComputeURI(&col)
	}

	_, err = content.Save(r, &entry, content.Change{Author: revisionAuthor(r)})
	if errors.Is(err, models.ErrConflict) {
		return ErrorJSON(409, err.Error())
	}
	if rejected, ok := errors.AsType[models.Rejection](err); ok {
		return ErrorJSON(http.StatusUnprocessableEntity, "The entry was not accepted.", rejected)
	}
	if errors.Is(err, models.ErrOrigin) || errors.Is(err, models.ErrRouteConflict) || errors.Is(err, models.ErrInvalidRoute) {
		return ErrorJSON(422, err.Error())
	}
	if err != nil {
		return web.Fail(err)
	}
	return Envelope(serializeEntry(entry, nil))
}

func revisionAuthor(r *web.Request) string {
	if user := auth.User[models.User](r); user != nil {
		return user.Name
	}
	return "API"
}

func (c *CollectionsController) DestroyEntry(r *web.Request) *web.Response {
	handle := r.PathValue("collection")
	idOrSlug := r.PathValue("entry")
	entry, err := findEntry(r, handle, idOrSlug, querySite(r, c.DefaultSite))
	if err != nil {
		return web.Fail(err)
	}
	if err := models.DeleteEntry(r, &entry); err != nil {
		if errors.Is(err, models.ErrRouteConflict) || errors.Is(err, models.ErrInvalidRoute) {
			return ErrorJSON(422, err.Error())
		}
		return web.Fail(err)
	}
	return web.NoContent()
}

// --- Trees ---

func (c *CollectionsController) ShowTree(r *web.Request) *web.Response {
	handle := r.PathValue("collection")
	site := querySite(r, c.DefaultSite)
	col, err := model.Query[models.Collection]().WhereEq("handle", handle).First(r)
	if err != nil {
		return web.Fail(err)
	}
	var nodes []models.TreeNode
	if col.Settings.V.Structure != nil {
		order, err := models.ReadOrder(r, &col, site)
		if err != nil {
			return web.Fail(err)
		}
		nodes = order.Items
	} else {
		tree, err := model.Query[models.Tree]().
			WhereEq("handle", handle).
			WhereEq("type", "collection").
			WhereEq("site", site).
			First(r)
		if isNotFound(err) {
			return Envelope([]models.TreeNode{})
		}
		if err != nil {
			return web.Fail(err)
		}
		nodes = tree.Tree.V
	}
	all, err := readsAll(r)
	if err != nil {
		return web.Fail(err)
	}
	if all {
		return Envelope(nodes)
	}
	q, err := models.PublicEntries(r)
	if err != nil {
		return web.Fail(err)
	}
	ids, err := q.WhereEq("collection", handle).WhereEq("site", site).Pluck[string](r, "id")
	if err != nil {
		return web.Fail(err)
	}
	return Envelope(models.KeepEntries(nodes, ids))
}

func (c *CollectionsController) UpdateTree(r *web.Request) *web.Response {
	handle := r.PathValue("collection")
	site := querySite(r, c.DefaultSite)
	var in struct {
		Tree []models.TreeNode `json:"tree"`
	}
	if err := r.BindInto(&in); err != nil {
		return web.Fail(err)
	}
	if in.Tree == nil {
		in.Tree = []models.TreeNode{}
	}
	col, err := model.Query[models.Collection]().WhereEq("handle", handle).First(r)
	if err != nil {
		return web.Fail(err)
	}
	if col.Settings.V.Structure != nil {
		saved, err := models.SaveOrder(r, handle, site, in.Tree)
		if err != nil {
			if errors.Is(err, models.ErrStructure) || errors.Is(err, models.ErrInvalidRoute) || errors.Is(err, models.ErrRouteConflict) {
				return ErrorJSON(422, err.Error())
			}
			return web.Fail(err)
		}
		return Envelope(saved)
	}
	existing, err := model.Query[models.Tree]().
		WhereEq("handle", handle).
		WhereEq("type", "collection").
		WhereEq("site", site).
		First(r)
	if err == nil {
		if err := model.Update(r, &existing, db.Values{"tree": db.NewJSON(in.Tree)}); err != nil {
			return web.Fail(err)
		}
		return Envelope(existing.Tree.V)
	}
	tree := models.Tree{
		Handle:   handle,
		Type:     "collection",
		Site:     site,
		Tree:     db.NewJSON(in.Tree),
		Settings: db.NewJSON(map[string]any{}),
	}
	if err := model.Create(r, &tree); err != nil {
		return web.Fail(err)
	}
	return Envelope(tree.Tree.V)
}

// readableEntries queries every entry for those who may use the Control Panel,
// and those that are public for others.
func readableEntries(r *web.Request) (*model.Builder[models.Entry], error) {
	all, err := readsAll(r)
	if err != nil {
		return nil, err
	}
	if all {
		return model.Query[models.Entry](), nil
	}
	return models.PublicEntries(r)
}

func findEntry(r *web.Request, collection, idOrSlug, site string) (models.Entry, error) {
	q, err := readableEntries(r)
	if err != nil {
		return models.Entry{}, err
	}
	entry, err := q.
		WhereEq("collection", collection).
		WhereEq("id", idOrSlug).WhereEq("site", site).
		First(r)
	if err == nil {
		return entry, nil
	}
	if !db.IsNotFound(err) {
		return models.Entry{}, err
	}
	return q.
		WhereEq("collection", collection).
		WhereEq("slug", idOrSlug).
		WhereEq("site", site).
		First(r)
}

func deliverEntry(r *web.Request, col models.Collection, e models.Entry, fields []string, schemas map[string]*blueprint.ResolvedSchema) (map[string]any, error) {
	schema, ok := schemas[e.Blueprint]
	if !ok {
		var err error
		schema, err = content.Schema(r, col, e.Blueprint)
		if err != nil {
			return nil, err
		}
		schemas[e.Blueprint] = schema
	}
	data, err := blueprint.Deliver(r, schema, e.Data.V)
	if err != nil {
		return nil, err
	}
	e.Data = db.NewJSON(data)
	out := serializeEntry(e, fields)
	for _, k := range []string{"access", "origin_id", "blueprint", "version"} {
		delete(out, k)
	}
	return out, nil
}
