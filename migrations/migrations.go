package migrations

import "go.laravel.com/db"

// All lists every database migration shipped by gocms in execution order.
// Register them via gocms.New() (which calls app.Migrations(migrations.All...)).
var All = []db.Migration{
	{Name: "2026_01_01_000001_create_cms_users_roles_groups_tables", Run: createCMSUsersRolesGroupsTables},
	{Name: "2026_01_01_000002_create_cms_collections_entries_trees_tables", Run: createCMSCollectionsEntriesTreesTables},
	{Name: "2026_01_01_000003_create_cms_taxonomies_terms_tables", Run: createCMSTaxonomiesTermsTables},
	{Name: "2026_01_01_000004_create_cms_globals_tables", Run: createCMSGlobalsTables},
	{Name: "2026_01_01_000005_create_cms_blueprints_fieldsets_tables", Run: createCMSBlueprintsFieldsetsTables},
	{Name: "2026_01_01_000006_create_cms_assets_tables", Run: createCMSAssetsTables},
	{Name: "2026_01_01_000007_create_cms_seo_redirects_tables", Run: createCMSSEORedirectsTables},
	{Name: "2027_01_01_000008_create_cms_entry_revisions", Run: createEntryRevisions},
	{Name: "2027_01_01_000009_create_asset_folders", Run: createAssetFolders},
	{Name: "2027_01_01_000010_create_shared_sets", Run: createSharedSets},
	{Name: "2027_01_01_000011_add_access_and_sign_in", Run: addAccessAndSignIn},
	{Name: "2027_01_02_000012_seo_reports", Run: seoReports},
	{Name: "2027_01_03_000013_content_services", Run: contentServices},
	{Name: "2027_01_03_000014_search", Run: searchDocuments},
}
