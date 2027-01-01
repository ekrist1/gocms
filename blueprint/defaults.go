package blueprint

import (
	"maps"
	"regexp"
	"slices"
	"strings"
)

// DefaultEntryData builds the starting publish form for a collection.
func DefaultEntryData(title string, taxonomies ...string) map[string]any {

	tabs := map[string]any{
		"main": map[string]any{
			"display": "Main",
			"sections": []any{
				map[string]any{
					"display": "Content",
					"fields": []any{
						map[string]any{
							"handle": "title",
							"field": map[string]any{
								"type":     "text",
								"display":  "Title",
								"validate": []any{"required"},
							},
						},
						map[string]any{
							"handle": "excerpt",
							"field": map[string]any{
								"type":        "textarea",
								"display":     "Excerpt",
								"placeholder": "Short summary for cards and SEO fallback...",
							},
						},
						map[string]any{
							"handle": "content",
							"field": map[string]any{
								"type":    "bard",
								"display": "Content",
								"sets": map[string]any{
									"callout": map[string]any{
										"display": "Callout",
										"fields": []any{
											map[string]any{"handle": "tone", "display": "Tone (info/warning/success/danger)"},
											map[string]any{"handle": "heading", "display": "Heading"},
											map[string]any{"handle": "body", "display": "Body"},
										},
									},
									"quote": map[string]any{
										"display": "Pull Quote",
										"fields": []any{
											map[string]any{"handle": "quote", "display": "Quote"},
											map[string]any{"handle": "author", "display": "Author"},
										},
									},
									"code": map[string]any{
										"display": "Code Snippet",
										"fields": []any{
											map[string]any{"handle": "language", "display": "Language"},
											map[string]any{"handle": "code", "display": "Code"},
										},
									},
									"cta": map[string]any{
										"display": "Call to Action",
										"fields": []any{
											map[string]any{"handle": "heading", "display": "Heading"},
											map[string]any{"handle": "text", "display": "Text"},
											map[string]any{"handle": "label", "display": "Button Label"},
											map[string]any{"handle": "url", "display": "URL"},
										},
									},
								},
							},
						},
					},
				},
			},
		},
	}
	if len(taxonomies) > 0 {
		fields := make([]any, 0, len(taxonomies))
		for _, handle := range taxonomies {
			fields = append(fields, map[string]any{"handle": handle, "field": map[string]any{"type": "terms", "display": titleCase(handle), "taxonomies": []any{handle}}})
		}
		tabs["organize"] = map[string]any{"display": "Organize", "sections": []any{map[string]any{"display": "Taxonomies", "fields": fields}}}
	}
	return map[string]any{"title": title, "tabs": tabs}
}

func oneSection(title string, fields []any) map[string]any {
	return map[string]any{"title": title, "tabs": map[string]any{"main": map[string]any{
		"display": "Main", "sections": []any{map[string]any{"display": "Content", "fields": fields}},
	}}}
}

// DefaultTermData is the form that terms have until the taxonomy gets a blueprint.
func DefaultTermData(title string) map[string]any {
	return oneSection(title, []any{
		map[string]any{"handle": "title", "field": map[string]any{"type": "text", "display": "Title", "validate": []any{"required"}}},
		map[string]any{"handle": "description", "field": map[string]any{"type": "textarea", "display": "Description"}},
	})
}

var plainHandle = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

// DefaultGlobalData suggests a form for the values that a global set has.
func DefaultGlobalData(title string, values map[string]any) map[string]any {
	fields := []any{}
	for _, handle := range slices.Sorted(maps.Keys(values)) {
		if !plainHandle.MatchString(handle) {
			continue
		}
		kind := "text"
		switch v := values[handle].(type) {
		case string:
			if len(v) > 80 || strings.Contains(v, "\n") {
				kind = "textarea"
			}
		case float64:
			kind = "float"
		case bool:
			kind = "toggle"
		case []any:
			kind = "array"
			if !slices.ContainsFunc(v, func(item any) bool { _, ok := item.(string); return !ok }) {
				kind = "list"
			}
		case map[string]any:
			kind = "array"
		}
		fields = append(fields, map[string]any{"handle": handle, "field": map[string]any{"type": kind, "display": titleCase(handle)}})
	}
	return oneSection(title, fields)
}
