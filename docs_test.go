package gocms_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestDocs keeps links, settings, permissions and API paths in docs/ in step with the code.
func TestDocs(t *testing.T) {
	read := func(path string) string {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	files, err := filepath.Glob("docs/*.md")
	if err != nil || len(files) == 0 {
		t.Fatalf("no docs: %v", err)
	}
	all := ""
	link := regexp.MustCompile(`\]\(([^)#:]*)(?:#([^):]+))?\)`)
	code := regexp.MustCompile("(?s)```.*?```")
	heading := regexp.MustCompile(`(?m)^#+ (.+)$`)
	unsafe := regexp.MustCompile(`[^a-z0-9 -]`)
	for _, file := range append(files, "README.md") {
		text := read(file)
		all += text
		// Generic calls in Go, such as User[T](ctx), look like links.
		for _, m := range link.FindAllStringSubmatch(code.ReplaceAllString(text, ""), -1) {
			target := file
			if m[1] != "" {
				target = filepath.Join(filepath.Dir(file), m[1])
			}
			if _, err := os.Stat(target); err != nil {
				t.Errorf("%s links to missing %s", file, m[1])
				continue
			}
			found := m[2] == ""
			for _, h := range heading.FindAllStringSubmatch(read(target), -1) {
				found = found || strings.ReplaceAll(unsafe.ReplaceAllString(strings.ToLower(h[1]), ""), " ", "-") == m[2]
			}
			if !found {
				t.Errorf("%s links to missing heading %s#%s", file, m[1], m[2])
			}
		}
	}

	compare := func(name, source, docs string, re *regexp.Regexp) {
		inCode := map[string]bool{}
		for _, m := range re.FindAllStringSubmatch(source, -1) {
			inCode[m[1]] = true
		}
		for key := range inCode {
			if !strings.Contains(docs, "`"+key+"`") && !strings.Contains(docs, "`"+key+" ") && !strings.Contains(docs, " "+key+"`") {
				t.Errorf("%s %q is not documented", name, key)
			}
		}
		if len(inCode) == 0 {
			t.Errorf("no %s found in the code", name)
		}
	}
	routes := read("handlers/api/routes.go")
	compare("setting", read("config.go"), read("docs/configuration.md"), regexp.MustCompile(`env\.\w+\("(CMS_\w+)"`))
	compare("permission", routes+read("handlers/cp/routes.go"), read("docs/users-and-permissions.md"), regexp.MustCompile(`Permission: "([^"]+)"`))
	compare("API path", routes, read("docs/rest-api.md"), regexp.MustCompile(`\.(?:Get|Post|Put|Patch|Delete)\("([^"]+)"`))
	compare("template function", strings.ReplaceAll(read("handlers/frontend/frontend.go"), `"cmsUISDK"`, ""), read("docs/templates.md"), regexp.MustCompile(`"(cms[A-Z]\w+)": func`))

	for _, m := range regexp.MustCompile(`CMS_[A-Z_]+`).FindAllString(all, -1) {
		if !strings.Contains(read("config.go"), `"`+m+`"`) {
			t.Errorf("docs mention unknown setting %s", m)
		}
	}
}
