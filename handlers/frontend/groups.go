package frontend

import (
	"context"
	"fmt"
	"slices"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/web"

	"github.com/ekrist1/gocms/models"
)

// GroupPrefix starts the handle of a group where it is stored with content, so
// that a group can't be taken for a rule with the same name.
const GroupPrefix = "group:"

// AccessGroups lets content be open to groups of the application's users that
// can change while it runs, such as customer groups or subscription plans. Use
// [AccessRules] for what is decided in code.
type AccessGroups struct {
	// List returns every group, for people to choose from in the Control Panel.
	List func(ctx context.Context) ([]AccessGroup, error)
	// Visitor returns the handles of the groups that the visitor is in. It is
	// asked at most once per request.
	Visitor func(ctx context.Context) ([]string, error)
	// Denied and DeniedFile answer as in [AccessRule].
	Denied     func(r *web.Request, entry models.Entry) *web.Response
	DeniedFile func(r *web.Request) *web.Response
}

// AccessGroup is a group to choose from.
type AccessGroup struct {
	// Handle is stored with the content. Don't change it, or give it to another
	// group later: that one could then see what was for the first.
	Handle string
	Title  string
}

// Access is everything that can protect content.
type Access struct {
	Rules  AccessRules
	Groups AccessGroups
}

// Check finds mistakes in the configuration.
func (a Access) Check() error {
	if (a.Groups.List == nil) != (a.Groups.Visitor == nil) {
		return fmt.Errorf("AccessGroups needs both List and Visitor")
	}
	return a.Rules.Check()
}

// Used reports whether the application protects anything.
func (a Access) Used() bool { return len(a.Rules) > 0 || a.Groups.List != nil }

// AccessChoice is a rule or group as it is stored with content.
type AccessChoice struct {
	Handle string `json:"handle"`
	Title  string `json:"title"`
	// Missing is set for one that is stored but no longer exists.
	Missing bool `json:"missing,omitempty"`
}

// Choices returns the rules and groups that can be chosen. For files, those that
// decide for each entry are left out. Handles in current are added if they are
// gone, so that saving a form doesn't lose them.
func (a Access) Choices(ctx context.Context, forFiles bool, current string) ([]AccessChoice, error) {
	rules := a.Rules
	if forFiles {
		rules = rules.ForFiles()
	}
	choices := []AccessChoice{}
	for _, rule := range rules {
		choices = append(choices, AccessChoice{Handle: rule.Handle, Title: rule.Label()})
	}
	if a.Groups.List != nil {
		groups, err := a.Groups.List(ctx)
		if err != nil {
			return nil, err
		}
		for _, group := range groups {
			if !ruleHandle.MatchString(group.Handle) {
				warnOnce(ctx, "group "+group.Handle, "cms: an access group needs a handle of letters, digits, hyphens or underscores", "group", group.Handle)
				continue
			}
			title := group.Title
			if title == "" {
				title = group.Handle
			}
			choices = append(choices, AccessChoice{Handle: GroupPrefix + group.Handle, Title: title})
		}
	}
	for _, handle := range models.ParseAccess(current) {
		if handle != models.Public && !slices.ContainsFunc(choices, func(c AccessChoice) bool { return c.Handle == handle }) {
			choices = append(choices, AccessChoice{Handle: handle, Title: strings.TrimPrefix(handle, GroupPrefix), Missing: true})
		}
	}
	return choices, nil
}

// Titles names the rules and groups in access.
func Titles(access string, choices []AccessChoice) []string {
	var out []string
	for _, handle := range models.ParseAccess(access) {
		title := strings.TrimPrefix(handle, GroupPrefix)
		if i := slices.IndexFunc(choices, func(c AccessChoice) bool { return c.Handle == handle }); i >= 0 {
			title = choices[i].Title
		}
		out = append(out, title)
	}
	return out
}

// Clean checks what someone chose, and returns it as it is stored: "" for no
// choice, [models.Public] for everyone, or one or more handles. What current
// already has may be kept, also when it is gone.
func (a Access) Clean(ctx context.Context, chosen, current string, forFiles bool) (string, bool, error) {
	handles := models.ParseAccess(chosen)
	if len(handles) == 0 {
		// A list with nothing in it is a mistake, and mustn't open anything.
		return "", chosen == "", nil
	}
	if len(handles) == 1 && handles[0] == models.Public {
		return models.Public, true, nil
	}
	choices, err := a.Choices(ctx, forFiles, current)
	if err != nil {
		return "", false, err
	}
	for _, handle := range handles {
		if !slices.ContainsFunc(choices, func(c AccessChoice) bool { return c.Handle == handle }) {
			return handle, false, nil
		}
	}
	return strings.Join(handles, ","), true, nil
}

// groups returns the stored handles of the groups that the visitor is in.
func (s *resolver) groups() ([]string, error) {
	ask := s.c.Access.Groups.Visitor
	if ask == nil {
		return nil, nil
	}
	v, ok := s.ctx.Value(visitorKey{}).(*visitor)
	if ok {
		v.mu.Lock()
		defer v.mu.Unlock()
		if v.asked {
			return v.groups, v.groupErr
		}
	}
	handles, err := ask(s.ctx)
	if err != nil {
		handles = nil
	}
	var groups []string
	for _, handle := range handles {
		if ruleHandle.MatchString(handle) {
			groups = append(groups, GroupPrefix+handle)
		}
	}
	if ok {
		v.groups, v.groupErr, v.asked = groups, err, true
	}
	return groups, err
}

// allowed reports whether one of the rules or groups in access lets the visitor
// in. An error only counts if none of the others does.
func (s *resolver) allowed(access string, entry *models.Entry) (bool, error) {
	if access == "" || s.editor() {
		return true, nil
	}
	var problem error
	for _, handle := range models.ParseAccess(access) {
		ok, err := s.passes(handle, entry)
		if ok && err == nil {
			return true, nil
		}
		if problem == nil {
			problem = err
		}
	}
	return false, problem
}

// named returns the rules and groups in access, with what they answer when
// someone isn't let in. Groups have only a name and those answers.
func (c *Controller) named(ctx context.Context, access string) []AccessRule {
	handles := models.ParseAccess(access)
	var choices []AccessChoice
	if slices.ContainsFunc(handles, func(h string) bool { return strings.HasPrefix(h, GroupPrefix) }) {
		var err error
		if choices, err = c.Access.Choices(ctx, false, access); err != nil {
			laravel.Report(ctx, err) // the handles do as names
		}
	}
	titles := Titles(access, choices)
	var out []AccessRule
	for i, handle := range handles {
		rule, ok := c.Access.Rules.Find(handle)
		if !ok {
			rule = AccessRule{Handle: handle, Title: titles[i]}
			if strings.HasPrefix(handle, GroupPrefix) {
				rule.Denied, rule.DeniedFile = c.Access.Groups.Denied, c.Access.Groups.DeniedFile
			}
		}
		out = append(out, rule)
	}
	return out
}
