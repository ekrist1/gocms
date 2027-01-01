# Users and permissions

Create users on the **Users & tokens** page or with `cms:make-user`. Give them access with roles, which you set up on the **Roles** page. Groups are managed through the [API](rest-api.md).

A **super administrator** can do everything. Other users get permissions from their roles, and from the roles of their groups. Everyone who uses the control panel needs `access cp`.

## Permissions

| Area | Permissions |
| --- | --- |
| Control panel | `access cp` |
| Collections | `configure collections` |
| Entries | `create entries`, `edit entries`, `delete entries`, `reorder entries` |
| Taxonomies | `configure taxonomies`, `edit terms`, `delete terms` |
| Globals | `configure globals`, `edit globals` |
| Navigation | `configure navigation`, `edit navigation` |
| Blueprints, fieldsets and shared sets | `configure blueprints` |
| Assets | `upload assets`, `edit assets`, `delete assets`, `configure asset containers` |
| Users | `view users`, `create users`, `edit users`, `delete users`, `edit roles`, `edit groups` |
| SEO and redirects | `manage seo`, `manage redirects` |

`upload assets` also covers new folders, and `edit assets` covers moving and renaming. Permissions apply to all collections, not to single ones.

[Extensions](extending.md#routes-and-permissions) can add permissions of their own. They appear on the Roles page beside GoCMS's.

## Who can give access

Nobody can give others more access than they have. This holds in the control panel and the API:

- Roles can only contain permissions that you hold yourself.
- You can only create, change or delete accounts whose access is no wider than yours.
- Only an administrator can create or change another administrator.

Deleting a role takes it from everyone who has it.

## Create a role

Open **Roles**, name the role and tick what it allows. The same through the API:

```shell
curl -X POST https://example.com/api/cms/roles \
  -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  -d '{"handle":"writer","title":"Writer","permissions":["access cp","create entries","edit entries","upload assets"]}'
```
