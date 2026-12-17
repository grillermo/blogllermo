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
	"strings"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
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
	id           INTEGER PRIMARY KEY AUTOINCREMENT, -- never reused: revisions refer to it
	kind         TEXT NOT NULL DEFAULT 'post' CHECK (kind IN ('post', 'page')),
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
	id       INTEGER PRIMARY KEY AUTOINCREMENT, -- never reused: stale editors and revisions refer to it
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
	// 2: terms (categories, tags, ...) and the posts they are on.
	`CREATE TABLE terms (
	id       INTEGER PRIMARY KEY AUTOINCREMENT, -- never reused: post_terms refers to it
	taxonomy TEXT NOT NULL,                     -- the theme field of type taxonomy, e.g. tags
	slug     TEXT NOT NULL,                     -- the URL segment, exactly as served
	name     TEXT NOT NULL,                     -- as shown
	UNIQUE (taxonomy, slug)
);
-- A term on no post stays here, keeping its name, but is listed nowhere.
CREATE TABLE post_terms (
	post_id  INTEGER NOT NULL REFERENCES posts(id) ON DELETE CASCADE,
	term_id  INTEGER NOT NULL REFERENCES terms(id),
	position INTEGER NOT NULL,                  -- the order they were given in
	PRIMARY KEY (post_id, term_id)
);
CREATE INDEX post_terms_by_term ON post_terms(term_id);`,
}

// Store is one blog's database. Times come back in loc, the theme's time zone.
type Store struct {
	db  *sql.DB
	loc *time.Location
}

// uriPath escapes the characters that mean something in a file: URI.
var uriPath = strings.NewReplacer("%", "%25", "?", "%3f", "#", "%23")

// Open opens (creating if needed) the database at path and brings its schema up to date.
func Open(path string, loc *time.Location) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	// _txlock=immediate takes the write lock at BEGIN, where busy_timeout can wait for it.
	dsn := "file:" + uriPath.Replace(path) + "?_txlock=immediate&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // one writer; reads are fast enough for a blog
	err = connect(db)
	if err == nil {
		err = migrate(db)
	}
	if err != nil {
		db.Close()
		return nil, err
	}
	if loc == nil {
		loc = time.UTC
	}
	return &Store{db: db, loc: loc}, nil
}

// connect makes the first connection, which runs the DSN's pragmas. Switching a
// new file to WAL fails at once with SQLITE_BUSY, without waiting for
// busy_timeout, when another process is doing the same, so retry here.
func connect(db *sql.DB) error {
	deadline := time.Now().Add(5 * time.Second)
	for {
		err := db.Ping()
		var se *sqlite.Error
		if !errors.As(err, &se) || se.Code()&0xff != sqlite3.SQLITE_BUSY || time.Now().After(deadline) {
			return err
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// migrate applies the pending migrations, one transaction each.
func migrate(db *sql.DB) error {
	for {
		done, err := migrateStep(db)
		if done || err != nil {
			return err
		}
	}
}

// migrateStep applies the next migration and reports whether none was left.
// It reads the version inside the transaction, which holds the write lock, so
// two processes cannot both apply the same one.
func migrateStep(db *sql.DB) (bool, error) {
	tx, err := db.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var version int
	if err := tx.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return false, err
	}
	if version > len(migrations) {
		return false, fmt.Errorf("database schema is version %d, newer than the %d this build knows", version, len(migrations))
	}
	if version == len(migrations) {
		return true, nil
	}
	if version == 0 {
		var n int
		if err := tx.QueryRow("SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'posts'").Scan(&n); err != nil {
			return false, err
		}
		if n > 0 {
			return false, ErrLegacy
		}
	}
	if _, err := tx.Exec(migrations[version]); err != nil {
		return false, fmt.Errorf("migration %d: %w", version+1, err)
	}
	if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", version+1)); err != nil {
		return false, err
	}
	return false, tx.Commit()
}

// DB is the underlying database, for a blog's own one-off migration commands.
func (s *Store) DB() *sql.DB { return s.db }

func (s *Store) Close() error { return s.db.Close() }

// Stamp formats t the way the database stores times: RFC 3339 in UTC.
func Stamp(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func now() string { return Stamp(time.Now()) }

func (s *Store) parseTime(v string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339, v)
	if err != nil {
		return time.Time{}, fmt.Errorf("stored time: %w", err)
	}
	return t.In(s.loc), nil
}

// target is block:<id>, field:<name>, terms:<taxonomy> or publish.
func addRevision(tx *sql.Tx, postID int64, target, before, after string) error {
	_, err := tx.Exec("INSERT INTO revisions (post_id, target, before, after, created_at) VALUES (?, ?, ?, ?, ?)",
		postID, target, before, after, now())
	return err
}
