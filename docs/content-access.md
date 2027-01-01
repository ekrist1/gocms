# Protected content

Everything that is published is public, unless you protect it. Your application decides who may see protected content, because it knows its own users. GoCMS asks it, and doesn't need to know if they are members, customers or something else.

## Add rules

A rule is a name and a function. Add them when you register the package:

```go
gocms.New(func(cfg *gocms.Config) {
	cfg.Access = gocms.AccessRules{
		{
			Handle: "members",
			Title:  "Members only",
			Allow: func(ctx context.Context) (bool, error) {
				return auth.User[models.User](ctx) != nil, nil
			},
			Denied: func(r *web.Request, entry cms.Entry) *web.Response {
				return web.Fail(auth.ErrUnauthenticated) // to your sign-in page, and back
			},
		},
		{
			Handle: "premium",
			Allow:  shop.HasSubscription,
		},
	}
})
```

`models.User` is your application's user here, signed in with Laravel Go's `auth.Session[models.User]{}`, and `cms` is `github.com/ekrist1/gocms/models`. A rule can look at anything else too, such as a role, a purchase or a password kept in the session.

| Field | Meaning |
| --- | --- |
| `Handle` | The name that is stored with the content. Don't change it later |
| `Title` | What people see in the control panel. Without it, they see the handle |
| `Allow` | Decides for the visitor. It's asked at most once per request |
| `AllowEntry` | Decides for one entry at a time, such as a course that was bought. Use this or `Allow` |
| `Denied` | Answers when a page isn't allowed. Without it, visitors see a [page](#the-page-for-others) |

## Protect something

With rules in place, **Who can see it** appears in two places:

- **On a collection**, under **Configure**. It applies to all its entries.
- **On an entry**, beside its slug and date. It can follow the collection, choose another rule, or be open to everyone.

Translations follow their original, which has to be in the same collection. The choice isn't part of the revision history, so restoring an old version never opens an entry.

If you remove a rule from the code, nobody can see what it protected. The control panel says so where the rule is chosen. If a rule returns an error, the page isn't shown either.

## Where it applies

| | What visitors without access get |
| --- | --- |
| The entry's page | The answer from `Denied`, or the page below |
| `cmsEntries`, `cmsPaginate`, `cmsCollection`, `cmsEntry`, `cmsTree` and related entries | The entry is left out |
| Menus | The link stays, so that it can lead to where they sign in |
| The sitemap and the [REST API](rest-api.md#what-is-public) | The entry is left out for everyone, whatever the rules say |
| Files and images | **Not protected.** Anyone who has the address of a file can open it |

Previews in the control panel show everything.

When there are rules, pages are sent with `Cache-Control: private`, because they can differ between visitors. This includes your application's own pages, unless they set the header themselves. Don't make a page public if its template uses `cmsAllowed` or lists protected content.

## In templates

Show part of a page to some with `cmsAllowed`:

```html
{{if cmsAllowed "premium"}}
  {{.Fields.video}}
{{else}}
  <a href="/subscribe">Subscribe to watch the video</a>
{{end}}
```

For a rule with `AllowEntry`, name the entry too: `cmsAllowed "bought" .Entry`.

To show locked entries in a list, ask for them with `"protected" true`, and check each one:

```html
{{range cmsEntries "courses" "protected" true}}
  <a href="{{.URI}}">{{.Title}}{{if not .Allowed}} (locked){{end}}</a>
{{end}}
```

Lists leave out entries whose rule has `AllowEntry`, unless you ask for them like this.

## The page for others

Without `Denied`, visitors get a short message with status 403. Write your own as `cms/denied.html`, or `courses/denied.html` for the collection `courses`. It gets the whole `.Entry`, so it can show an introduction, and the `.Rule`:

```html
<h1>{{.Title}}</h1>
<p>{{.Entry.Fields.intro}}</p>
<a href="/subscribe">Subscribe to read the rest</a>
```

## Keep editors and visitors apart

People who work in the control panel are GoCMS's users. They have a session of their own, so your application can have its own users, sign-in page and sessions in the same browser. Neither signs the other out. See [Signing in](users-and-permissions.md#signing-in).
