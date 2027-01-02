package bard

import (
	"encoding/json"
	"fmt"
	"html"
	"html/template"
	"maps"
	"slices"
	"strings"
)

// Mark mirrors a Statamic Bard / ProseMirror inline mark (bold, italic, link, etc.).
type Mark struct {
	Type  string         `json:"type" yaml:"type"`
	Attrs map[string]any `json:"attrs,omitempty" yaml:"attrs,omitempty"`
}

// Node mirrors a Statamic Bard / ProseMirror document node.
// Custom Statamic Sets have Type == "set" and Attrs containing:
//
//	{
//	  "id": "abc123",
//	  "enabled": true,
//	  "values": { "type": "callout", "heading": "...", "body": "..." }
//	}
type Node struct {
	Type    string         `json:"type" yaml:"type"`
	Attrs   map[string]any `json:"attrs,omitempty" yaml:"attrs,omitempty"`
	Content []Node         `json:"content,omitempty" yaml:"content,omitempty"`
	Marks   []Mark         `json:"marks,omitempty" yaml:"marks,omitempty"`
	Text    string         `json:"text,omitempty" yaml:"text,omitempty"`
}

// SetRenderer renders a custom Statamic Bard Set into trusted HTML.
type SetRenderer func(setType string, values map[string]any) template.HTML

// RenderOptions configures HTML rendering of a Bard value.
type RenderOptions struct {
	// SetRenderers maps a Statamic set handle (values.type) to a custom renderer.
	SetRenderers map[string]SetRenderer
	// DefaultSetRenderer is called for any set type not in SetRenderers.
	DefaultSetRenderer SetRenderer
	// AssetURL resolves a Statamic asset path (e.g. "assets::hero.jpg") to a URL.
	AssetURL func(ref string) string
	// Hide leaves out images that the visitor may not see.
	Hide func(ref string) bool
	// Image returns an img element for an image, with more attributes as names
	// and values, or "" to show it at its own address.
	Image func(src string, attributes ...string) template.HTML
}

// image returns an img element, or "" if the address can't be used.
func (o RenderOptions) image(src string, attributes ...string) string {
	if o.Hide != nil && o.Hide(src) {
		return ""
	}
	if o.Image != nil {
		if img := o.Image(src, attributes...); img != "" {
			return string(img)
		}
	}
	if o.AssetURL != nil && strings.Contains(src, "::") {
		if resolved := o.AssetURL(src); resolved != "" {
			src = resolved
		}
	}
	if !safeURL(src) {
		return ""
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, `<img src="%s"`, html.EscapeString(src))
	for i := 0; i+1 < len(attributes); i += 2 {
		fmt.Fprintf(&sb, ` %s="%s"`, attributes[i], html.EscapeString(attributes[i+1]))
	}
	sb.WriteString(">")
	return sb.String()
}

// Parse normalizes any Statamic Bard field value ([]Node, []any, ProseMirror doc map,
// JSON string, or raw HTML/text string) into a slice of Nodes and a flag indicating
// whether it was raw HTML/string.
func Parse(value any) ([]Node, string, bool) {
	if value == nil {
		return nil, "", false
	}
	switch v := value.(type) {
	case []Node:
		return v, "", false
	case Node:
		if v.Type == "doc" {
			return v.Content, "", false
		}
		return []Node{v}, "", false
	case string:
		trimmed := strings.TrimSpace(v)
		if trimmed == "" {
			return nil, "", false
		}
		if strings.HasPrefix(trimmed, "[") {
			var nodes []Node
			if err := json.Unmarshal([]byte(trimmed), &nodes); err == nil {
				return nodes, "", false
			}
		}
		if strings.HasPrefix(trimmed, "{") {
			var doc Node
			if err := json.Unmarshal([]byte(trimmed), &doc); err == nil && doc.Type != "" {
				if doc.Type == "doc" {
					return doc.Content, "", false
				}
				return []Node{doc}, "", false
			}
		}
		return nil, v, true
	default:
		// Convert arbitrary map/slice (from JSONB or YAML) via JSON round-trip.
		b, err := json.Marshal(v)
		if err != nil {
			return nil, fmt.Sprint(v), true
		}
		trimmed := strings.TrimSpace(string(b))
		if strings.HasPrefix(trimmed, "[") {
			var nodes []Node
			if err := json.Unmarshal(b, &nodes); err == nil {
				return nodes, "", false
			}
		}
		if strings.HasPrefix(trimmed, "{") {
			var doc Node
			if err := json.Unmarshal(b, &doc); err == nil && doc.Type != "" {
				if doc.Type == "doc" {
					return doc.Content, "", false
				}
				return []Node{doc}, "", false
			}
		}
		return nil, "", false
	}
}

// Render converts a Statamic Bard value into safe HTML ready for html/template.
func Render(value any, opts ...RenderOptions) template.HTML {
	var opt RenderOptions
	if len(opts) > 0 {
		opt = opts[0]
	}

	nodes, raw, isRaw := Parse(value)
	if isRaw {
		// Statamic Bard stores simple HTML strings directly when no sets are used.
		// Wrap plain text paragraphs cleanly; preserve basic HTML if present.
		if strings.Contains(raw, "<") && strings.Contains(raw, ">") {
			return template.HTML(raw)
		}
		var sb strings.Builder
		for _, para := range strings.Split(strings.TrimSpace(raw), "\n\n") {
			para = strings.TrimSpace(para)
			if para == "" {
				continue
			}
			sb.WriteString("<p>")
			sb.WriteString(strings.ReplaceAll(html.EscapeString(para), "\n", "<br>"))
			sb.WriteString("</p>\n")
		}
		return template.HTML(sb.String())
	}

	var sb strings.Builder
	renderNodes(&sb, nodes, opt)
	return template.HTML(sb.String())
}

// PlainText extracts readable plain text from a Statamic Bard field (for SEO descriptions,
// excerpts, and search indexing).
func PlainText(value any) string {
	nodes, raw, isRaw := Parse(value)
	if isRaw {
		return stripTags(raw)
	}
	var parts []string
	collectText(nodes, &parts)
	return strings.TrimSpace(strings.Join(parts, " "))
}

func collectText(nodes []Node, parts *[]string) {
	for _, n := range nodes {
		if n.Type == "text" && strings.TrimSpace(n.Text) != "" {
			*parts = append(*parts, strings.TrimSpace(n.Text))
			continue
		}
		if n.Type == "set" {
			if enabled, ok := n.Attrs["enabled"].(bool); ok && !enabled {
				continue
			}
			if vals, ok := n.Attrs["values"].(map[string]any); ok {
				for k, v := range vals {
					if k == "type" || k == "id" {
						continue
					}
					if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
						*parts = append(*parts, stripTags(s))
					}
				}
			}
			continue
		}
		if len(n.Content) > 0 {
			collectText(n.Content, parts)
		}
	}
}

func renderNodes(sb *strings.Builder, nodes []Node, opt RenderOptions) {
	for _, n := range nodes {
		renderNode(sb, n, opt)
	}
}

func renderNode(sb *strings.Builder, n Node, opt RenderOptions) {
	switch n.Type {
	case "doc":
		renderNodes(sb, n.Content, opt)
	case "paragraph":
		fmt.Fprintf(sb, "<p%s>", alignStyle(n.Attrs))
		renderNodes(sb, n.Content, opt)
		sb.WriteString("</p>\n")
	case "heading":
		level := attrInt(n.Attrs, "level", 2)
		if level < 1 || level > 6 {
			level = 2
		}
		fmt.Fprintf(sb, "<h%d%s>", level, alignStyle(n.Attrs))
		renderNodes(sb, n.Content, opt)
		fmt.Fprintf(sb, "</h%d>\n", level)
	case "bulletList", "bullet_list":
		sb.WriteString("<ul>\n")
		renderNodes(sb, n.Content, opt)
		sb.WriteString("</ul>\n")
	case "orderedList", "ordered_list":
		start := attrInt(n.Attrs, "start", 1)
		if start > 1 {
			fmt.Fprintf(sb, "<ol start=\"%d\">\n", start)
		} else {
			sb.WriteString("<ol>\n")
		}
		renderNodes(sb, n.Content, opt)
		sb.WriteString("</ol>\n")
	case "listItem", "list_item":
		sb.WriteString("<li>")
		renderNodes(sb, n.Content, opt)
		sb.WriteString("</li>\n")
	case "blockquote":
		sb.WriteString("<blockquote>\n")
		renderNodes(sb, n.Content, opt)
		sb.WriteString("</blockquote>\n")
	case "codeBlock", "code_block":
		lang := attrString(n.Attrs, "language")
		if lang != "" {
			fmt.Fprintf(sb, "<pre><code class=\"language-%s\">", html.EscapeString(lang))
		} else {
			sb.WriteString("<pre><code>")
		}
		renderNodes(sb, n.Content, opt)
		sb.WriteString("</code></pre>\n")
	case "horizontalRule", "horizontal_rule":
		sb.WriteString("<hr>\n")
	case "hardBreak", "hard_break":
		sb.WriteString("<br>")
	case "image":
		title := attrString(n.Attrs, "title")
		attributes := []string{"alt", attrString(n.Attrs, "alt")}
		if title != "" {
			attributes = append(attributes, "title", title)
		}
		attributes = append(attributes, "class", "rounded-lg max-w-full h-auto")
		if img := opt.image(attrString(n.Attrs, "src"), attributes...); img != "" {
			sb.WriteString(`<figure class="my-6">` + img)
			if title != "" {
				fmt.Fprintf(sb, `<figcaption class="mt-2 text-sm text-gray-500">%s</figcaption>`, html.EscapeString(title))
			}
			sb.WriteString("</figure>\n")
		}
	case "table":
		sb.WriteString("<div class=\"overflow-x-auto my-6\"><table>\n")
		renderNodes(sb, n.Content, opt)
		sb.WriteString("</table></div>\n")
	case "tableRow", "table_row":
		sb.WriteString("<tr>")
		renderNodes(sb, n.Content, opt)
		sb.WriteString("</tr>\n")
	case "tableHeader", "table_header":
		fmt.Fprintf(sb, "<th%s>", spanAttrs(n.Attrs))
		renderNodes(sb, n.Content, opt)
		sb.WriteString("</th>")
	case "tableCell", "table_cell":
		fmt.Fprintf(sb, "<td%s>", spanAttrs(n.Attrs))
		renderNodes(sb, n.Content, opt)
		sb.WriteString("</td>")
	case "text":
		out := html.EscapeString(n.Text)
		for _, m := range n.Marks {
			out = applyMark(out, m)
		}
		sb.WriteString(out)
	case "set":
		renderSet(sb, n, opt)
	default:
		if len(n.Content) > 0 {
			renderNodes(sb, n.Content, opt)
		}
	}
}

func renderSet(sb *strings.Builder, n Node, opt RenderOptions) {
	if enabled, ok := n.Attrs["enabled"].(bool); ok && !enabled {
		return
	}
	values, _ := n.Attrs["values"].(map[string]any)
	if values == nil {
		return
	}
	setType, _ := values["type"].(string)
	if setType == "" {
		setType = "custom"
	}

	if opt.SetRenderers != nil {
		if fn, ok := opt.SetRenderers[setType]; ok && fn != nil {
			sb.WriteString(string(fn(setType, values)))
			return
		}
	}
	if opt.DefaultSetRenderer != nil {
		sb.WriteString(string(opt.DefaultSetRenderer(setType, values)))
		return
	}

	sb.WriteString(string(DefaultSetHTML(setType, values, opt)))
}

// DefaultSetHTML provides clean Tailwind-styled default rendering for common Statamic Bard Sets.
func DefaultSetHTML(setType string, values map[string]any, opt RenderOptions) template.HTML {
	str := func(k string) string {
		switch v := values[k].(type) {
		case string:
			return v
		case []any:
			// Assets fields can store a list.
			if len(v) > 0 {
				first, _ := v[0].(string)
				return first
			}
		}
		return ""
	}

	var sb strings.Builder
	switch setType {
	case "callout", "notice", "alert":
		tone := str("tone")
		cls := "border-indigo-500 bg-indigo-50 text-indigo-950"
		switch tone {
		case "warning":
			cls = "border-amber-500 bg-amber-50 text-amber-950"
		case "danger", "error":
			cls = "border-rose-500 bg-rose-50 text-rose-950"
		case "success":
			cls = "border-emerald-500 bg-emerald-50 text-emerald-950"
		}
		fmt.Fprintf(&sb, `<aside class="bard-set bard-set-callout my-6 rounded-lg border-l-4 p-4 %s">`, cls)
		if heading := str("heading"); heading != "" {
			fmt.Fprintf(&sb, `<p class="font-semibold mb-1">%s</p>`, html.EscapeString(heading))
		}
		if body := str("body"); body != "" {
			fmt.Fprintf(&sb, `<div class="text-sm leading-relaxed">%s</div>`, html.EscapeString(body))
		} else if text := str("text"); text != "" {
			fmt.Fprintf(&sb, `<div class="text-sm leading-relaxed">%s</div>`, html.EscapeString(text))
		}
		sb.WriteString("</aside>\n")

	case "image", "figure":
		src := str("image")
		if src == "" {
			src = str("src")
		}
		caption := str("caption")
		alt := str("alt")
		if alt == "" {
			alt = caption
		}
		if img := opt.image(src, "alt", alt, "class", "rounded-xl w-full h-auto object-cover"); img != "" {
			sb.WriteString(`<figure class="bard-set bard-set-image my-6">` + img)
			if caption != "" {
				fmt.Fprintf(&sb, `<figcaption class="mt-2 text-center text-sm text-gray-500">%s</figcaption>`, html.EscapeString(caption))
			}
			sb.WriteString("</figure>\n")
		}

	case "quote", "pull_quote":
		sb.WriteString(`<figure class="bard-set bard-set-quote my-8 border-l-4 border-gray-900 pl-5">`)
		fmt.Fprintf(&sb, `<blockquote class="text-xl italic text-gray-800">%s</blockquote>`, html.EscapeString(str("quote")))
		if author := str("author"); author != "" {
			fmt.Fprintf(&sb, `<figcaption class="mt-2 text-sm font-medium text-gray-500">— %s</figcaption>`, html.EscapeString(author))
		}
		sb.WriteString("</figure>\n")

	case "code", "code_snippet":
		lang := str("language")
		code := str("code")
		fmt.Fprintf(&sb, `<div class="bard-set bard-set-code my-6"><pre class="rounded-xl bg-gray-950 text-gray-100 p-4 overflow-x-auto text-sm"><code class="language-%s">%s</code></pre></div>`+"\n",
			html.EscapeString(lang), html.EscapeString(code))

	case "cta", "button":
		label := str("label")
		if label == "" {
			label = str("title")
		}
		href := str("url")
		if href == "" {
			href = str("link")
		}
		if safeURL(href) {
			sb.WriteString(`<div class="bard-set bard-set-cta my-6 rounded-xl bg-gray-50 border border-gray-200 p-6 flex flex-wrap items-center justify-between gap-4">`)
			if heading := str("heading"); heading != "" {
				fmt.Fprintf(&sb, `<div><p class="font-semibold text-gray-900">%s</p>`, html.EscapeString(heading))
				if text := str("text"); text != "" {
					fmt.Fprintf(&sb, `<p class="text-sm text-gray-600 mt-1">%s</p>`, html.EscapeString(text))
				}
				sb.WriteString(`</div>`)
			}
			fmt.Fprintf(&sb, `<a href="%s" class="inline-flex items-center rounded-lg bg-indigo-600 px-4 py-2 text-sm font-semibold text-white hover:bg-indigo-500">%s</a></div>`+"\n",
				html.EscapeString(href), html.EscapeString(label))
		}

	default:
		fmt.Fprintf(&sb, `<div class="bard-set bard-set-%s my-6 rounded-lg border border-gray-200 p-4">`, html.EscapeString(setType))
		for _, k := range slices.Sorted(maps.Keys(values)) {
			if k == "type" || k == "id" || k == "enabled" {
				continue
			}
			v := values[k]
			fmt.Fprintf(&sb, `<div class="text-sm"><span class="font-medium text-gray-500">%s:</span> %s</div>`,
				html.EscapeString(k), html.EscapeString(fmt.Sprint(v)))
		}
		sb.WriteString("</div>\n")
	}

	return template.HTML(sb.String())
}

func applyMark(inner string, m Mark) string {
	switch m.Type {
	case "bold", "strong":
		return "<strong>" + inner + "</strong>"
	case "italic", "em":
		return "<em>" + inner + "</em>"
	case "underline":
		return "<u>" + inner + "</u>"
	case "strike":
		return "<s>" + inner + "</s>"
	case "code":
		return "<code>" + inner + "</code>"
	case "superscript":
		return "<sup>" + inner + "</sup>"
	case "subscript":
		return "<sub>" + inner + "</sub>"
	case "small":
		return "<small>" + inner + "</small>"
	case "link":
		href := attrString(m.Attrs, "href")
		if !safeURL(href) {
			return inner
		}
		var sb strings.Builder
		fmt.Fprintf(&sb, `<a href="%s"`, html.EscapeString(href))
		if target := attrString(m.Attrs, "target"); target != "" {
			fmt.Fprintf(&sb, ` target="%s"`, html.EscapeString(target))
			if target == "_blank" {
				sb.WriteString(` rel="noopener noreferrer"`)
			}
		}
		if title := attrString(m.Attrs, "title"); title != "" {
			fmt.Fprintf(&sb, ` title="%s"`, html.EscapeString(title))
		}
		sb.WriteString(">")
		sb.WriteString(inner)
		sb.WriteString("</a>")
		return sb.String()
	default:
		return inner
	}
}

// alignStyle accepts only known values, because documents can come from the API.
func alignStyle(attrs map[string]any) string {
	switch align := attrString(attrs, "textAlign"); align {
	case "center", "right", "justify":
		return ` style="text-align:` + align + `"`
	}
	return ""
}

func spanAttrs(attrs map[string]any) string {
	var out string
	for _, name := range []string{"colspan", "rowspan"} {
		if n := attrInt(attrs, name, 1); n > 1 && n <= 1000 {
			out += fmt.Sprintf(` %s="%d"`, name, n)
		}
	}
	return out
}

func attrString(attrs map[string]any, key string) string {
	if attrs == nil {
		return ""
	}
	if v, ok := attrs[key].(string); ok {
		return v
	}
	return ""
}

func attrInt(attrs map[string]any, key string, fallback int) int {
	if attrs == nil {
		return fallback
	}
	switch v := attrs[key].(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	default:
		return fallback
	}
}

func safeURL(u string) bool {
	trimmed := strings.TrimSpace(strings.ToLower(u))
	if trimmed == "" {
		return false
	}
	if strings.HasPrefix(trimmed, "javascript:") || strings.HasPrefix(trimmed, "vbscript:") || strings.HasPrefix(trimmed, "data:text/html") {
		return false
	}
	return true
}

func stripTags(s string) string {
	var sb strings.Builder
	inTag := false
	for _, r := range s {
		if r == '<' {
			inTag = true
			continue
		}
		if r == '>' {
			inTag = false
			sb.WriteRune(' ')
			continue
		}
		if !inTag {
			sb.WriteRune(r)
		}
	}
	return strings.Join(strings.Fields(html.UnescapeString(sb.String())), " ")
}
