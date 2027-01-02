package frontend

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/model"
	"go.laravel.com/pagination"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/models"
)

type entryQuery = model.Builder[models.Entry]

// entryColumns are the names in a query that aren't fields in the entry's data.
var entryColumns = map[string]bool{
	"id": true, "site": true, "slug": true, "uri": true, "date": true, "order": true,
	"collection": true, "blueprint": true, "access": true, "created_at": true, "updated_at": true,
}

var fieldName = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func column(name string) (string, error) {
	if entryColumns[name] {
		return name, nil
	}
	if !fieldName.MatchString(name) {
		return "", fmt.Errorf("%q is not a field name", name)
	}
	return "data->" + name, nil
}

// options are the settings of a query that aren't conditions.
type options struct {
	limit, offset, perPage int
	sort                   string
}

// query reads the arguments of cmsEntries: a collection, several separated by
// commas or "*", and then names and values in pairs.
func (s *resolver) query(handles string, args []any) (*entryQuery, options, error) {
	var opt options
	q, err := s.listed(args)
	if err != nil {
		return nil, opt, err
	}
	var names []string
	for _, h := range strings.Split(handles, ",") {
		if h = strings.TrimSpace(h); h != "" {
			names = append(names, h)
		}
	}
	if len(names) == 0 {
		return nil, opt, errors.New(`name a collection, or "*" for all`)
	}
	if names[0] != "*" {
		q = q.WhereIn("collection", names)
	}
	if len(args)%2 != 0 {
		return nil, opt, errors.New("give names and values in pairs")
	}
	hasSite := false
	for i := 0; i < len(args); i += 2 {
		name, ok := args[i].(string)
		if !ok {
			return nil, opt, fmt.Errorf("%v is in the place of a name", args[i])
		}
		if name == "site" || strings.HasPrefix(name, "site:") {
			hasSite = true
		}
		value := args[i+1]
		switch name {
		case "protected": // read by listed
		case "sort":
			opt.sort = fmt.Sprint(value)
		case "limit", "offset", "per_page":
			n, err := strconv.Atoi(fmt.Sprint(value))
			if err != nil || n < 0 {
				return nil, opt, fmt.Errorf("%s must be a whole number, not %v", name, value)
			}
			switch name {
			case "limit":
				opt.limit = n
			case "offset":
				opt.offset = n
			default:
				opt.perPage = n
			}
		default:
			if q, err = where(q, name, value); err != nil {
				return nil, opt, err
			}
		}
	}
	if !hasSite {
		q = q.WhereEq("site", s.site)
	}
	if len(names) == 1 && names[0] != "*" {
		if col, err := model.Query[models.Collection]().WhereEq("handle", names[0]).First(s.ctx); err == nil {
			if col.Settings.V.Structure != nil {

				if opt.sort == "" {
					opt.sort = "order"
				}
			} else if opt.sort == "" && col.Settings.V.SortField != "" {
				opt.sort = col.Settings.V.SortField
				if !strings.EqualFold(col.Settings.V.SortDir, "asc") {
					opt.sort = "-" + opt.sort
				}
			}
		}
	}
	if opt.sort == "" {
		opt.sort = "-date,-created_at"
	}
	q, err = order(q, opt.sort)
	return q, opt, err
}

// listed starts a query of what the visitor may see, or of everything that is
// published if the arguments ask for protected entries too.
func (s *resolver) listed(args []any) (*entryQuery, error) {
	for i := 0; i+1 < len(args); i += 2 {
		if args[i] == "protected" {
			all, ok := args[i+1].(bool)
			if !ok {
				return nil, errors.New("protected takes true or false")
			}
			if all {
				return models.PublishedEntries(s.ctx)
			}
		}
	}
	return s.visible()
}

func order(q *entryQuery, sort string) (*entryQuery, error) {
	if sort == "random" {
		return q.InRandomOrder(), nil
	}
	for _, name := range strings.Split(sort, ",") {
		name, desc := strings.CutPrefix(strings.TrimSpace(name), "-")
		col, err := column(name)
		if err != nil {
			return nil, err
		}
		if desc {
			q = q.OrderByDesc(col)
		} else {
			q = q.OrderBy(col)
		}
	}
	return q.OrderBy("id"), nil
}

var comparisons = map[string]string{"gt": ">", "gte": ">=", "lt": "<", "lte": "<="}

// where adds the condition name or name:operator.
func where(q *entryQuery, key string, value any) (*entryQuery, error) {
	name, operator, _ := strings.Cut(key, ":")
	col, err := column(name)
	if err != nil {
		return nil, err
	}
	values, err := compareWith(name, value)
	if err != nil {
		return nil, err
	}
	if name == "access" && (operator == "" || operator == "not") {
		// An entry can name several, and matches if it has one of them.
		handles := make([]string, len(values))
		for i, v := range values {
			handles[i] = fmt.Sprint(v)
		}
		if operator == "" {
			return models.WhereAccess(q, handles...), nil
		}
		return models.WhereNoAccess(q, handles...), nil
	}
	inData := strings.HasPrefix(col, "data->")

	switch operator {
	case "":
		if len(values) == 0 {
			return q.WhereRaw("1 = 0"), nil
		}
		return q.WhereGroup(func(g *entryQuery) *entryQuery {
			for _, v := range values {
				g = g.OrWhereEq(col, v)
				if inData {
					g = g.OrWhereGroup(func(g *entryQuery) *entryQuery { return g.WhereJSONContains(col, v) })
				}
			}
			return g
		}), nil
	case "not":
		for _, v := range values {
			q = q.WhereGroup(func(g *entryQuery) *entryQuery {
				return g.WhereNull(col).OrWhereGroup(func(g *entryQuery) *entryQuery {
					g = g.WhereNe(col, v)
					if inData {
						g = g.WhereJSONDoesntContain(col, v)
					}
					return g
				})
			})
		}
		return q, nil
	}
	if len(values) != 1 {
		return nil, fmt.Errorf("%s takes one value", key)
	}
	if operator == "contains" {
		return q.WhereContains(col, fmt.Sprint(values[0])), nil
	}
	if sign, ok := comparisons[operator]; ok {
		return q.Where(col, sign, values[0]), nil
	}
	return nil, fmt.Errorf("%q has an unknown operator: use not, contains, gt, gte, lt or lte", key)
}

// compareWith turns a value from a template into the values to compare with.
func compareWith(name string, value any) ([]any, error) {
	if value == nil {
		return nil, nil
	}
	if v := reflect.ValueOf(value); v.Kind() == reflect.Slice {
		var all []any
		for i := range v.Len() {
			one, err := compareWith(name, v.Index(i).Interface())
			if err != nil {
				return nil, err
			}
			all = append(all, one...)
		}
		return all, nil
	}
	isTime := name == "date" || name == "created_at" || name == "updated_at"
	switch v := value.(type) {
	case time.Time:
		if !isTime {
			return []any{v.Format(time.DateOnly)}, nil
		}
		return []any{v.UTC()}, nil
	case string:
		if !isTime {
			return []any{v}, nil
		}
		for _, layout := range []string{time.DateOnly, time.RFC3339} {
			if t, err := time.Parse(layout, v); err == nil {
				return []any{t.UTC()}, nil
			}
		}
		return nil, fmt.Errorf("%s needs a date such as 2026-01-31, not %q", name, v)
	case models.Term:
		return []any{v.Slug}, nil
	case *Term:
		return []any{v.Slug}, nil
	case *Entry:
		return []any{v.ID}, nil
	}
	return []any{value}, nil
}

func (s *resolver) entries(handles string, args ...any) ([]*Entry, error) {
	q, opt, err := s.query(handles, args)
	if err != nil {
		return nil, err
	}
	if opt.perPage > 0 {
		return nil, errors.New("per_page is for cmsPaginate: use limit here")
	}
	if opt.offset > 0 {
		q = q.Offset(opt.offset)
		if opt.limit == 0 {
			opt.limit = 1 << 30 // SQLite needs a limit with an offset.
		}
	}
	if opt.limit > 0 {
		q = q.Limit(opt.limit)
	}
	rows, err := q.Get(s.ctx)
	if err != nil {
		return nil, err
	}
	return s.wrap(rows), nil
}

func (s *resolver) paginate(handles string, args ...any) (*pagination.Paginator[*Entry], error) {
	r, ok := s.ctx.Value(requestKey{}).(*web.Request)
	if !ok {
		return nil, errors.New("cmsPaginate needs a web request to read the page number from")
	}
	q, opt, err := s.query(handles, args)
	if err != nil {
		return nil, err
	}
	if opt.limit > 0 || opt.offset > 0 || opt.sort == "random" {
		return nil, errors.New("cmsPaginate takes per_page, and can't use limit, offset or a random order")
	}
	if opt.perPage == 0 {
		opt.perPage = 15
	}
	page, err := q.Paginate(s.ctx, r.Page(opt.perPage))
	if err != nil {
		return nil, err
	}
	s.preload(page.Items())
	return page.WithQueryString().Map(func(e models.Entry) *Entry { return s.entry(e) }), nil
}

type requestKey struct{}

// RememberRequest lets template functions read the page number from the request,
// and remember what the access rules answered.
type RememberRequest struct {
	// Private keeps pages out of shared caches. It's set when there are access
	// rules, because a template on any page can ask them, also the application's.
	Private bool
}

func (m RememberRequest) Handle(r *web.Request, next web.Next) *web.Response {
	res := next(r.WithContext(context.WithValue(context.WithValue(r.Context(), requestKey{}, r), visitorKey{}, &visitor{answers: map[string]bool{}})))
	if m.Private && res.Header.Get("Cache-Control") == "" {
		res.WithHeader("Cache-Control", "private, no-cache")
	}
	return res
}
