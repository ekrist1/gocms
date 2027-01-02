// Package redirects owns validation and matching of CMS redirect rules.
package redirects

import (
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

func encode(f Form) (string, error) { b, err := json.Marshal(f); return string(b), err }

type Form struct {
	ID          string `json:"id"`
	Source      string `json:"source"`
	Destination string `json:"destination"`
	Type        int64  `json:"type"`
	MatchType   string `json:"match_type"`
	Description string `json:"description"`
	Enabled     *bool  `json:"enabled"`
}

// JSON returns the form for the dialog's script.
func (f Form) JSON() (string, error) { return encode(f) }

// prepare tidies the form and returns what is wrong with it.
func (f *Form) Prepare() string {
	f.Source, f.Destination = strings.TrimSpace(f.Source), strings.TrimSpace(f.Destination)
	f.Description = strings.TrimSpace(f.Description)
	if f.Type == 0 {
		f.Type = http.StatusMovedPermanently
	}
	if f.MatchType == "" {
		f.MatchType = "exact"
	}
	if f.Type == http.StatusGone {
		f.Destination = ""
	}
	switch {
	case !SafeDestination(f.Destination):
		return "Enter a local path or an HTTP(S) URL."
	case Types[f.Type] == "":
		return "Choose one of the types in the list."
	case !slices.Contains([]string{"exact", "wildcard", "regex"}, f.MatchType):
		return "Choose one of the matches in the list."
	case f.Source == "":
		return "Enter the address to redirect from."
	case f.Destination == "" && f.Type != http.StatusGone:
		return "Enter where to send visitors, or choose “Gone” as the type."
	}
	if f.MatchType == "regex" {
		if _, err := regexp.Compile(f.Source); err != nil {
			return "The pattern isn’t valid: " + strings.TrimPrefix(err.Error(), "error parsing regexp: ") + "."
		}
		return ""
	}
	if strings.Contains(f.Source, "://") {
		return "Enter only the path to redirect from, such as /old-page."
	}
	if !strings.HasPrefix(f.Source, "/") {
		f.Source = "/" + f.Source
	}
	if f.MatchType == "wildcard" && !strings.Contains(f.Source, "*") {
		return "Put a * in the address, or choose “Exactly this address”."
	}
	if f.MatchType == "exact" && f.Type != http.StatusGone && strings.EqualFold(strings.TrimRight(f.Source, "/"), strings.TrimRight(f.Destination, "/")) {
		return "This would redirect the page to itself."
	}
	return ""
}

var Types = map[int64]string{
	301: "Permanent", 302: "Temporary", 307: "Temporary, keeps the method", 308: "Permanent, keeps the method", 410: "Gone",
}

func SafeDestination(dest string) bool {
	if strings.HasPrefix(dest, "//") || strings.ContainsAny(dest, "\\\r\n") {
		return false
	}
	u, err := url.Parse(dest)
	return err == nil && (u.Scheme == "" || ((u.Scheme == "https" || u.Scheme == "http") && u.Host != ""))
}
