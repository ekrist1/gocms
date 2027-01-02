package migrations

import (
	"context"
	"fmt"

	"go.laravel.com/db"
)

func searchDocuments(ctx context.Context) error {
	var key string
	var statements []string
	switch db.From(ctx).Dialect() {
	case db.SQLite:
		key = "integer primary key"
		statements = []string{
			"CREATE VIRTUAL TABLE cms_search_fts USING fts5(heading, summary, body, content='cms_search_documents', content_rowid='id')",
			`CREATE TRIGGER cms_search_insert AFTER INSERT ON cms_search_documents BEGIN
 INSERT INTO cms_search_fts(rowid,heading,summary,body) VALUES(new.id,new.heading,new.summary,new.body); END`,
			`CREATE TRIGGER cms_search_delete AFTER DELETE ON cms_search_documents BEGIN
 INSERT INTO cms_search_fts(cms_search_fts,rowid,heading,summary,body) VALUES('delete',old.id,old.heading,old.summary,old.body); END`,
		}
	case db.Postgres:
		key = "bigserial primary key"
		statements = []string{
			`ALTER TABLE cms_search_documents ADD COLUMN terms tsvector GENERATED ALWAYS AS (
 setweight(to_tsvector('simple',heading),'A') || setweight(to_tsvector('simple',summary),'B') || setweight(to_tsvector('simple',body),'D')) STORED`,
			"CREATE INDEX cms_search_terms ON cms_search_documents USING gin(terms)",
		}
	default:
		return fmt.Errorf("CMS search requires SQLite with FTS5 or PostgreSQL")
	}
	create := `CREATE TABLE cms_search_documents (
 id ` + key + `, entry_id varchar(36) NOT NULL REFERENCES entries(id) ON DELETE CASCADE,
 handle varchar(128) NOT NULL, signature text NOT NULL,
 heading text NOT NULL, summary text NOT NULL, body text NOT NULL,
 UNIQUE(entry_id, handle))`
	for _, sql := range append([]string{"ALTER TABLE cms_entry_index DROP COLUMN search_text", create, "CREATE INDEX cms_search_handle ON cms_search_documents(handle)"}, statements...) {
		if _, err := db.Exec(ctx, sql); err != nil {
			return fmt.Errorf("creating search index (SQLite requires FTS5): %w", err)
		}
	}
	return nil
}
