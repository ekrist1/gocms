package middleware

import (
	"fmt"
	"testing"

	"github.com/ekrist1/gocms/models"
)

func TestRedirectOrderAndScope(t *testing.T) {
	site := "fr"
	m := compile([]models.Redirect{
		{Source: "/news/*", MatchType: "wildcard", Site: &site, Destination: "/fr/$1"},
		{Source: "/news/item", Destination: "/exact"},
		{Source: "^/news/(.+)$", MatchType: "regex", Destination: "/last/$1"},
	})
	for name, want := range map[string]string{"fr": "/fr/item", "default": "/exact"} {
		if _, got, ok := m.match("/news/item", name); !ok || got != want {
			t.Fatal(name, got, ok)
		}
	}
}

func BenchmarkRedirectLookup(b *testing.B) {
	for _, n := range []int{100, 10000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			rows := make([]models.Redirect, n)
			for i := range rows {
				rows[i] = models.Redirect{Source: fmt.Sprintf("/page/%d", i), Destination: "/new"}
			}
			m := compile(rows)
			path := rows[n-1].Source
			b.ReportAllocs()
			for b.Loop() {
				if _, _, ok := m.match(path, "default"); !ok {
					b.Fatal("missing rule")
				}
			}
		})
	}
}
