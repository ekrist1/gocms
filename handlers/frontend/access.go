package frontend

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"

	laravel "go.laravel.com"
	"go.laravel.com/head"
	"go.laravel.com/view"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/models"
)

// AccessRule decides who may see protected entries and files. The application
// knows its own users, so it provides the rules. People choose one or more for a
// collection, entry or asset container in the Control Panel.
type AccessRule struct {
	// Handle is stored with the content, such as "members".
	Handle string
	// Title is shown in the Control Panel. It defaults to the handle.
	Title string
	// Allow decides for this visitor. Lists ask it once per request.
	Allow func(ctx context.Context) (bool, error)
	// AllowEntry decides for one entry at a time, such as a course that was
	// bought. Set this or Allow.
	AllowEntry func(ctx context.Context, entry models.Entry) (bool, error)
	// Denied answers when the page isn't allowed, such as with a redirect.
	// Without it, or if it returns nil, visitors see the view "{collection}.denied", "cms.denied" or a
	// short message.
	Denied func(r *web.Request, entry models.Entry) *web.Response
	// DeniedFile answers when a file in a protected container isn't allowed.
	// Without it, or if it returns nil, visitors get status 403.
	DeniedFile func(r *web.Request) *web.Response
}

// Label is what people see in the Control Panel.
func (a AccessRule) Label() string {
	if a.Title == "" {
		return a.Handle
	}
	return a.Title
}

// AccessRules are the rules of an application, in the order they are shown.
type AccessRules []AccessRule

var ruleHandle = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

// Check finds mistakes in the rules.
func (rules AccessRules) Check() error {
	seen := map[string]bool{}
	for _, rule := range rules {
		switch {
		case !ruleHandle.MatchString(rule.Handle):
			return fmt.Errorf("the access rule %q needs a handle of letters, digits, hyphens or underscores", rule.Handle)
		case rule.Handle == models.Public:
			return fmt.Errorf("the access rule %q needs another handle, because that one means everyone", rule.Handle)
		case seen[rule.Handle]:
			return fmt.Errorf("there are two access rules named %q", rule.Handle)
		case (rule.Allow == nil) == (rule.AllowEntry == nil):
			return fmt.Errorf("the access rule %q needs either Allow or AllowEntry", rule.Handle)
		}
		seen[rule.Handle] = true
	}
	return nil
}

// Find returns the rule with a handle.
func (rules AccessRules) Find(handle string) (AccessRule, bool) {
	i := slices.IndexFunc(rules, func(rule AccessRule) bool { return rule.Handle == handle })
	if i < 0 {
		return AccessRule{}, false
	}
	return rules[i], true
}

// visitor remembers what the rules answered during one request.
type visitor struct {
	resolver *resolver
	mu       sync.Mutex
	answers  map[string]bool
	// What the application answered about the groups, once asked
	groups   []string
	groupErr error
	asked    bool
	// editor is set in previews, which show everything. The rules are about the
	// application's users, and can't be asked there.
	editor bool
}

type visitorKey struct{}

func (s *resolver) editor() bool {
	v, ok := s.ctx.Value(visitorKey{}).(*visitor)
	return ok && v.editor
}

// Preview renders an entry for someone in the Control Panel.
func (c *Controller) Preview(r *web.Request, entry models.Entry, col models.Collection) *web.Response {
	if v, ok := r.Value(visitorKey{}).(*visitor); ok {
		v.editor = true
	}
	return c.RenderEntry(r, entry, col)
}

// passes asks one rule or group. One that doesn't exist allows nobody, so that
// removing it doesn't publish what it protected.
func (s *resolver) passes(handle string, entry *models.Entry) (bool, error) {
	if strings.HasPrefix(handle, GroupPrefix) {
		groups, err := s.groups()
		return slices.Contains(groups, handle), err
	}
	rule, ok := s.c.Access.Rules.Find(handle)
	if !ok {
		warnOnce(s.ctx, "access "+handle, "cms: no access rule has this name, so nobody can see what it protects", "rule", handle)
		return false, nil
	}
	if rule.AllowEntry != nil {
		if entry == nil {
			return false, fmt.Errorf("the access rule %q decides for each entry, so it can't be asked without one", handle)
		}
		return rule.AllowEntry(s.ctx, *entry)
	}
	v, ok := s.ctx.Value(visitorKey{}).(*visitor)
	if !ok {
		return rule.Allow(s.ctx)
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if answer, known := v.answers[handle]; known {
		return answer, nil
	}
	answer, err := rule.Allow(s.ctx)
	if err != nil {
		return false, err
	}
	v.answers[handle] = answer
	return answer, nil
}

// visible queries the entries that this visitor may see in lists. Rules that
// decide for each entry can't be part of a query, so what they protect is left out.
func (s *resolver) visible() (*entryQuery, error) {
	if s.editor() {
		return models.PublishedEntries(s.ctx)
	}
	groups, err := s.groups()
	if err != nil {
		// In no group then. What a rule allows is still listed.
		laravel.Report(s.ctx, err)
	}
	open := slices.Clone(groups)
	for _, rule := range s.c.Access.Rules {
		if rule.Allow == nil {
			continue
		}
		ok, err := s.allowed(rule.Handle, nil)
		if err != nil {
			return nil, err
		}
		if ok {
			open = append(open, rule.Handle)
		}
	}
	return models.PublicEntries(s.ctx, open...)
}

// Protection returns the handles of the rules and groups that the entry is open
// to, separated by commas, or "" if everyone may see it.
func (e *Entry) Protection() (string, error) {
	if e.Access != "" {
		return e.Entry.Protection(nil), nil
	}
	col, err := e.s.collection(e.Collection)
	if err != nil {
		return "", err
	}
	return e.Entry.Protection(col), nil
}

// Allowed reports whether this visitor may open the entry.
func (e *Entry) Allowed() (bool, error) {
	rule, err := e.Protection()
	if err != nil {
		return false, err
	}
	return e.s.allowed(rule, &e.Entry)
}

// asks is cmsAllowed, which names rules and groups in a template.
func (s *resolver) asks(handle string, entry []any) (bool, error) {
	for _, part := range models.ParseAccess(handle) {
		_, ok := s.c.Access.Rules.Find(part)
		if !ok && (!strings.HasPrefix(part, GroupPrefix) || s.c.Access.Groups.Visitor == nil) {
			return false, fmt.Errorf("no access rule is named %q", part)
		}
	}
	if len(models.ParseAccess(handle)) == 0 {
		return false, errors.New("cmsAllowed takes the name of a rule")
	}
	if len(entry) == 0 {
		return s.allowed(handle, nil)
	}
	switch e := entry[0].(type) {
	case models.Entry:
		return s.allowed(handle, &e)
	case *models.Entry:
		return s.allowed(handle, e)
	case *Entry:
		return s.allowed(handle, &e.Entry)
	}
	return false, errors.New("cmsAllowed takes the name of a rule, and an entry")
}

// DeniedPageData is passed to the view for entries that the visitor may not see.
type DeniedPageData struct {
	// Entry has the whole entry, so that the view can show an introduction.
	Entry      *Entry
	Collection models.Collection
	// Rules are the rules and groups that the entry is open to, and Rule is the
	// first of them.
	Rules          []AccessRule
	Rule           AccessRule
	Title          string
	SiteName       string
	UISDK          bool
	UISDKScriptURL string
	UISDKStyleURL  string
}

func (c *Controller) denied(r *web.Request, handle string, entry models.Entry, col models.Collection) *web.Response {
	rules := c.named(r, handle)
	for _, rule := range rules {
		if rule.Denied != nil {
			if answer := rule.Denied(r, entry); answer != nil {
				return answer
			}
		}
	}
	rule := AccessRule{}
	if len(rules) > 0 {
		rule = rules[0]
	}
	head.Merge(r, head.Head{Title: entry.Title(), Robots: "noindex"})
	name := "cms::frontend.denied"
	for _, own := range []string{entry.Collection + ".denied", "cms.denied"} {
		if view.Exists(r, own) {
			name = own
			break
		}
	}
	return web.View(name, DeniedPageData{
		Entry: c.resolver(r).entry(entry), Collection: col, Rules: rules, Rule: rule, Title: entry.Title(), SiteName: c.SiteName,
		UISDK: c.UISDK, UISDKScriptURL: c.UISDKScriptURL, UISDKStyleURL: c.UISDKStyleURL,
	}).WithStatus(http.StatusForbidden)
}

// servePublished shows a published entry to those who may see it.
func (c *Controller) servePublished(r *web.Request, entry models.Entry, col models.Collection) *web.Response {
	rule := entry.Protection(&col)
	if rule == "" {
		return c.RenderEntry(r, entry, col)
	}
	ok, err := c.resolver(r).allowed(rule, &entry)
	if err != nil {
		return web.Fail(err)
	}
	page := c.denied
	if ok {
		page = func(r *web.Request, _ string, entry models.Entry, col models.Collection) *web.Response {
			return c.RenderEntry(r, entry, col)
		}
	}
	return page(r, rule, entry, col).WithHeader("Cache-Control", "private, no-store")
}
