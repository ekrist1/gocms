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
			DeniedFile: func(r *web.Request) *web.Response {
				return web.Fail(auth.ErrUnauthenticated)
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
| `Denied` | Answers when a page isn't allowed. Without it, or if it returns `nil`, visitors see a [page](#the-page-for-others) |
| `DeniedFile` | Answers when a [file](#protect-files) isn't allowed. Without it, or if it returns `nil`, visitors get status 403 |

## Add groups

Rules are for what is decided in code. If people should be able to add choices themselves, such as customer groups or subscription plans, let GoCMS read them from your application:

```go
cfg.AccessGroups = gocms.AccessGroups{
	// Every group, to choose from in the control panel
	List: func(ctx context.Context) ([]gocms.AccessGroup, error) {
		plans, err := model.Query[shop.Plan]().OrderBy("title").Get(ctx)
		var groups []gocms.AccessGroup
		for _, plan := range plans {
			groups = append(groups, gocms.AccessGroup{Handle: plan.Handle, Title: plan.Title})
		}
		return groups, err
	},
	// The handles of those that the visitor is in
	Visitor: func(ctx context.Context) ([]string, error) {
		user := auth.User[models.User](ctx)
		if user == nil {
			return nil, nil
		}
		return user.Plans(ctx)
	},
}
```

A new group can be chosen at once, without restarting. `Visitor` is asked at most once per request. `Denied` and `DeniedFile` work as in a rule.

A group is stored with the content as `group:` and its handle, such as `group:gold`. **Never change a handle, or use it again for another group.** The new group could then see what was for the old one. Give groups with names that people choose a random ending, as the example does.

GoCMS doesn't have pages for your users and groups, because it doesn't know what they are. Add your own to the control panel, as an [extension](extending.md).

## An example

The example site has a complete member area in [`example/members`](../example/members/members.go). It uses tables of its own, and has registration, sign-in, a protected file, and **Members** and **Groups** pages in the control panel. Groups are in [`groups.go`](../example/members/groups.go).

GoCMS's own [roles and groups](users-and-permissions.md) are something else: they decide what editors can do in the control panel.

## Protect something

With rules or groups in place, **Who can see it** appears in two places:

- **On a collection**, under **Configure**. It applies to all its entries.
- **On an entry**, beside its slug and date. It can follow the collection, have a choice of its own, or be open to everyone.

You can choose several rules and groups. A visitor who passes **one of them** gets in.

Translations follow their original, which has to be in the same collection. The choice isn't part of the revision history, so restoring an old version never opens an entry.

If a rule or group is removed, nobody can see what was only open to it. The control panel says so where it is chosen. If a rule returns an error, the page isn't shown either, unless another choice lets the visitor in.

## Protect files

An entry's access doesn't cover the files it uses. Put those in a container of their own and protect that:

1. Create an [asset container](assets.md#containers) on a **private disk**, such as `local`.
2. Choose one or more rules or groups under **Who can open the files**.
3. Upload the files there, and use them in your content as usual.

GoCMS then serves the files itself, at `/cms-files/...`, and checks each time. `{{.URL}}`, `cmsAsset` and `cmsAssetURL` give that address. It can be shared, but only works for people the rule allows.

- **A public disk can't be protected**, because its files have addresses that don't pass GoCMS. The disk of a container with files can't be changed, so files that are on a public disk have to be uploaded to a new container.
- **GoCMS can't see whether an S3 bucket is private.** Check that its files can't be opened directly.
- **Rules with `AllowEntry` can't protect files**, because a file doesn't belong to one entry. Leave the container open on a private disk instead. Its files then only have temporary addresses, so print them where `cmsAllowed "bought" .Entry` is true.
- **Images** that the visitor may not see are left out of rich text, and `.Picture` and `.ImageURL` are empty. [Sizes](assets.md#image-sizes) of those they may see have addresses that work for one to two hours, for anyone who has them.
- **Editors** can open the files in the control panel and in previews, also through temporary addresses. Don't send those to others.

Use `.Allowed` to show what a file is without the link:

```html
{{range .Fields.downloads}}
  {{if .Allowed}}<a href="{{.URL}}">{{.Title}}</a>{{else}}{{.Title}} (members only){{end}}
{{end}}
```

Files go through your application, which also answers requests for parts of them, so video can be skipped through. For very large files and many visitors, a private bucket with temporary addresses takes less of your server.

## Where it applies

| | What visitors without access get |
| --- | --- |
| The entry's page | The answer from the first `Denied` among the choices, or the page below |
| `cmsEntries`, `cmsPaginate`, `cmsCollection`, `cmsEntry`, `cmsTree` and related entries | The entry is left out |
| Menus | The link stays, so that it can lead to where they sign in |
| The sitemap and the [REST API](rest-api.md#what-is-public) | The entry is left out for everyone, whatever the rules say |
| Files in a [protected container](#protect-files) | The answer from `DeniedFile`, or status 403. In the REST API, the container is left out for everyone |
| Other files and images | **Not protected.** Anyone who has the address of a file can open it |

Previews in the control panel show everything.

When there are rules or groups, pages are sent with `Cache-Control: private`, because they can differ between visitors. This includes your application's own pages, unless they set the header themselves. Don't make a page public if its template uses `cmsAllowed` or lists protected content.

## In templates

Show part of a page to some with `cmsAllowed`:

```html
{{if cmsAllowed "premium"}}
  {{.Fields.video}}
{{else}}
  <a href="/subscribe">Subscribe to watch the video</a>
{{end}}
```

Name several with a comma, as `cmsAllowed "premium,group:gold"`. One of them is then enough. For a rule with `AllowEntry`, name the entry too: `cmsAllowed "bought" .Entry`.

To show locked entries in a list, ask for them with `"protected" true`, and check each one:

```html
{{range cmsEntries "courses" "protected" true}}
  <a href="{{.URI}}">{{.Title}}{{if not .Allowed}} (locked){{end}}</a>
{{end}}
```

Lists leave out entries that are only open to rules with `AllowEntry`, unless you ask for them like this.

## The page for others

Without `Denied`, visitors get a short message with status 403. Write your own as `cms/denied.html`, or `courses/denied.html` for the collection `courses`. It gets the whole `.Entry`, so it can show an introduction, and what it is open to in `.Rules`, each with a `.Handle` and `.Title`. `.Rule` is the first of them:

```html
<h1>{{.Title}}</h1>
<p>{{.Entry.Fields.intro}}</p>
<a href="/subscribe">Subscribe to read the rest</a>
```

## Keep editors and visitors apart

People who work in the control panel are GoCMS's users. They have a session of their own, so your application can have its own users, sign-in page and sessions in the same browser. Neither signs the other out. See [Signing in](users-and-permissions.md#signing-in).
