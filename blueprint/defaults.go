package blueprint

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
