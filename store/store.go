// Package store keeps a blog's posts in SQLite: the engine's bookkeeping
// (slug, kind, draft, dates, reading time), the theme's fields as name/value
// rows, the body as blocks, and a revision for every edit.
package store

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

var (
	ErrNotFound = errors.New("not found")
	// ErrLegacy means the file holds a posts table from before blogllermo;
	// the blog's own migration command has to convert it first.
	ErrLegacy = errors.New("this database has a schema from before blogllermo; run the blog's migration command first")
)

// migrations[i] takes the schema from version i to i+1, counted in PRAGMA user_version.
// Never edit one that has shipped; add a new one.
var migrations = []string{
	`CREATE TABLE posts (
	id           INTEGER PRIMARY KEY,
	kind         TEXT NOT NULL DEFAULT 'post',  -- 'post' or 'page'
	slug         TEXT NOT NULL UNIQUE,          -- the URL segment, exactly as served
	draft        INTEGER NOT NULL DEFAULT 0,    -- only the admin sees drafts
	published_at TEXT NOT NULL,                 -- RFC 3339, UTC
	updated_at   TEXT NOT NULL,                 -- RFC 3339, UTC
	reading_min  INTEGER NOT NULL DEFAULT 1
);
CREATE INDEX posts_by_date ON posts(kind, draft, published_at);
-- The theme's fields (title, summary, ...) as name/value rows.
CREATE TABLE fields (
	post_id INTEGER NOT NULL REFERENCES posts(id) ON DELETE CASCADE,
	name    TEXT NOT NULL,
	value   TEXT NOT NULL,
	PRIMARY KEY (post_id, name)
);
-- A post body is a list of top-level HTML elements, each editable on its own.
CREATE TABLE blocks (
	id       INTEGER PRIMARY KEY,
	post_id  INTEGER NOT NULL REFERENCES posts(id) ON DELETE CASCADE,
	position INTEGER NOT NULL,
	html     TEXT NOT NULL,
	markdown TEXT                -- source of blocks written in Markdown; NULL for HTML blocks
);
CREATE INDEX blocks_by_post ON blocks(post_id, position);
-- Every edit keeps what was there before, since the content is not in git.
CREATE TABLE revisions (
	id         INTEGER PRIMARY KEY,
	post_id    INTEGER NOT NULL,
	target     TEXT NOT NULL,     -- block:<id>, field:<name> or publish
	before     TEXT NOT NULL,
	after      TEXT NOT NULL,
	created_at TEXT NOT NULL
);`,
}

// Store is one blog's database. Times come back in loc, the theme's time zone.
type Store struct {
	db  *sql.DB
	loc *time.Location
}

// Open opens (creating if needed) the database at path and brings its schema up to date.
func Open(path string, loc *time.Location) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	dsn := "file:" + path + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // one writer; reads are fast enough for a blog
	if err := migrate(db); err != nil {
		db.Close()
		return nil, err
	}
	if loc == nil {
		loc = time.UTC
	}
	return &Store{db: db, loc: loc}, nil
}

func migrate(db *sql.DB) error {
	var version int
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version == 0 {
		var n int
		if err := db.QueryRow("SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'posts'").Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return ErrLegacy
		}
	}
	for v := version; v < len(migrations); v++ {
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(migrations[v]); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %d: %w", v+1, err)
		}
		if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", v+1)); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// DB is the underlying database, for a blog's own one-off migration commands.
func (s *Store) DB() *sql.DB { return s.db }

func (s *Store) Close() error { return s.db.Close() }

// Stamp formats t the way the database stores times: RFC 3339 in UTC.
func Stamp(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func now() string { return Stamp(time.Now()) }

func (s *Store) parseTime(v string) time.Time {
	t, _ := time.Parse(time.RFC3339, v)
	return t.In(s.loc)
}

func addRevision(tx *sql.Tx, postID int64, target, before, after string) error {
	_, err := tx.Exec("INSERT INTO revisions (post_id, target, before, after, created_at) VALUES (?, ?, ?, ?, ?)",
		postID, target, before, after, now())
	return err
}
