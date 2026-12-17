# blogllermo phase 1, part 07/7: migration, byte comparison and deploy — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use subagent-driven-development (recommended) or executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Finish moving dev.grillermo.com onto blogllermo: add the one-off `migrate-to-blogllermo` command that converts the old database, prove with a byte comparison against a copy of the production database that visitors get identical pages, check the editor in a browser, update dev's docs, then publish blogllermo v0.1.0 and deploy dev.grillermo.com.

**Architecture:** blogllermo (`~/c/blogllermo`, module `github.com/grillermo/blogllermo`) is already built and committed, not yet tagged (parts 01–05). dev_grillermo_com (`~/c/dev_grillermo_com`, module `devgrillermo`), on branch `blogllermo`, already has its `theme/` folder and a `main.go` that calls `blogllermo.Run`, committed and building (part 06). This part adds `migrate.go` and registers it in `main.go` as the command `migrate-to-blogllermo` (old schema → blogllermo schema, with a `VACUUM INTO` backup), `scripts/compare-render.sh` (runs old and new binaries side by side and compares every public URL), then verifies and ships. Until Task 15, dev builds against the local engine through a gitignored `go.work`; Task 15 replaces that with a real `require github.com/grillermo/blogllermo v0.1.0`.

**Tech Stack:** Go 1.27, modernc.org/sqlite, database/sql, bash + curl + sqlite3 (comparison script), shellcheck, chrome-devtools CLI (editor check), ssh to the macmini (deploy).

**Spec:** `~/c/blogllermo/docs/superpowers/specs/2026-12-16-blogllermo-design.md` (phase 1 of 3).
**Master plan:** `~/c/blogllermo/docs/superpowers/plans/2026-12-16-phase1-extract-engine.md` (this part is its lines 4860–5370).
**Previous part:** `~/c/blogllermo/docs/superpowers/plans/2026-12-16-phase1-06-dev-theme-main.md` (Task 8: branch, workspace, theme folder; Task 9: main.go on blogllermo).
**Next part:** none — this is the last part of phase 1.

---

## Prerequisites

When this part starts, all of the following must already be true.

**~/c/blogllermo** (parts 01–05, all committed, no tag yet, nothing pushed):

- Module `github.com/grillermo/blogllermo` with packages `blocks`, `store`, `theme`, `web`, `assets` and the root package; `go vet ./... && go test ./...` passes.
- Root package exports `type Command func(args []string) error`, `type Site struct{ Theme fs.FS; Commands map[string]Command; … }`, `func Run(site Site)` (subcommands `serve [-dev]` plus the blog's own `Commands`), `func DBPath() string` (`$DB_PATH`, default `data/blog.db`).
- Package `store` exports: `func Open(path string, loc *time.Location) (*Store, error)` (runs blogllermo's numbered migrations on a fresh/empty schema, sets `PRAGMA user_version`, and refuses a pre-blogllermo database with `ErrLegacy` = "this database has a schema from before blogllermo; run the blog's migration command first"); `(*Store).DB() *sql.DB`; `(*Store).Close() error`; `func Stamp(t time.Time) string` (UTC RFC3339); `(*Store).PostBySlug(slug string) (*Post, error)`; `(*Store).Blocks(postID int64) ([]Block, error)`; `type Post` with `ID int64`, `Slug`, `Draft bool`, `PublishedAt`, `UpdatedAt time.Time`, `ReadingMin int`, `Fields map[string]string` and `(*Post).Field(name) string`; `type Block` with `ID int64` and `Markdown *string`. Tables `posts (id, kind, slug, draft, published_at, updated_at, reading_min, …)`, `fields (post_id, name, value)`, `blocks (id, post_id, position, html, markdown)`, `revisions (id, post_id, target, before, after, created_at)`; revision targets are `field:<name>`, `block:<id>`, `publish`.
- Package `theme` exports `Load(fs.FS)`, `(*Theme).Render`, `Page` (used by dev's `theme_test.go`).
- A git remote named `github` pointing at the GitHub repo `grillermo/blogllermo` (needed only by Task 15, whose Step 1 checks it).

**~/c/dev_grillermo_com** (part 06, committed on branch `blogllermo` as "Run on blogllermo: theme folder"):

- Current branch is `blogllermo` (created in Task 8); `main` is untouched and still holds the pre-blogllermo app (Task 12 builds the "old" binary from it).
- `go.work` (gitignored via `.gitignore` lines `go.work`, `go.work.sum`) contains `use ( . ../blogllermo )`; `go.mod` (module `devgrillermo`) does **not** require blogllermo yet, and already requires `modernc.org/sqlite` (the old app used it).
- `theme/` (`theme.yml`, `templates/`, `static/` with `admin.js`/`admin.css`); old `server.go store.go auth.go blocks.go markdown.go importer.go server_test.go posts_test.go blocks_test.go` removed with `git rm`.
- `main.go` embeds `theme` as `themeFS` and calls `blogllermo.Run(blogllermo.Site{Theme: theme})`; Task 10 Step 2b adds the command.
- `theme_test.go` (`TestThemeLoadsAndHidesTheEditor`).
- `go vet ./... && go test ./...` prints `ok  devgrillermo`.

**Tools:** `go`, `sqlite3`, `curl`, `shellcheck`, ssh access to the macmini, the chrome-devtools CLI.

Quick check:

```bash
cd ~/c/blogllermo && go vet ./... && go test ./... && git remote -v
cd ~/c/dev_grillermo_com && git branch --show-current && cat go.work && ls main.go theme_test.go theme/theme.yml && go test ./... && echo "ready for Task 10"
```

Expected: blogllermo tests `ok`, a `github` remote listed; dev on `blogllermo`, `go.work` printed, the three files listed, then `ready for Task 10`.

## Decisions that apply here

From the master plan's "Before you start" (numbers kept):

4. **Redirects with `{slug}` only fire for a visible post.** The old app answered `/<anything>` with a 307 to `/<anything>/` (an accident of Go's ServeMux); now `/<post-slug>` gets a 301 and unknown paths a direct 404. Every page, the feed and every static file stay byte-identical.
5. **`go.work` lives in each blog repo, gitignored** (not in ~/c, where it would capture every Go project). While developing, dev's go.mod does not require blogllermo; the require is added once v0.1.0 is pushed (Task 15).
6. **The session cookie is renamed** `bl_session`; the admin signs in once more after the deploy.
7. **dev's `blog import` command (static pages → database) is dropped**: it was a one-off and lives in git history.
8. **Work on a branch in dev_grillermo_com.** It is a production service that git-sync deploys from `main`; nothing lands on `main` before Task 15.

From the master plan's "File structure" (the rows this part touches):

**~/c/dev_grillermo_com (changed)**

| File | Change |
|---|---|
| `migrate.go`, `migrate_test.go` | new: one-off conversion of the old database |
| `scripts/compare-render.sh` | new: byte comparison old vs new |
| `.gitignore`, `README.md`, `.env.example`, `go.mod`, `go.sum` | updated |

Also in this part (not in the table): `~/c/blogllermo` is pushed with its `v0.1.0` tag (Task 15).

## Interfaces this piece provides

This is the last part, so nothing later builds on it; these are what the finished phase 1 is checked against:

- `~/c/dev_grillermo_com/migrate.go` (package `main`): `func migrateToBlogllermo(args []string) error` (the `blogllermo.Command` wired in `main.go`; migrates `blogllermo.DBPath()`) and `func migrateLegacy(path string, at time.Time) (backup string, err error)`. Behaviour: refuses unless `PRAGMA user_version` is 0 and `posts` has an `eyebrow` column ("nothing to migrate…", so a second run fails); writes `<path>.bak-YYYYMMDD-HHMMSS` with `VACUUM INTO`; keeps post and block ids; `published` date → noon America/Mexico_City; `title` always copied to `fields`, `eyebrow`/`dek` only when non-empty; revision targets `title|eyebrow|dek` → `field:…`, `published` → `publish`; leaves no `legacy_*` tables.
- `~/c/dev_grillermo_com/migrate_test.go`: `TestMigrateLegacy`.
- `~/c/dev_grillermo_com/scripts/compare-render.sh OLD_BINARY OLD_DB NEW_BINARY NEW_DB`: exit 0 when every public URL (fixed list + every published slug as `/s/`, `/s`, `/s/index.html` + every draft slug) gives the same status, Content-Type, Cache-Control and body (redirects: same target only); prints `DIFFERS: <url>` with diffs otherwise.
- `./blog migrate-to-blogllermo` CLI, documented in dev's `README.md`; `.env.example` mentions `THEME_DIR`.
- `github.com/grillermo/blogllermo v0.1.0` published on GitHub; dev's `go.mod` requires it and builds with `GOWORK=off`.
- dev_grillermo_com `main` fast-forwarded to branch `blogllermo`; production on the macmini runs the new build on the migrated database.

---

### Task 10: The migration command

**Files:** Create: `~/c/dev_grillermo_com/migrate.go`; Test: `~/c/dev_grillermo_com/migrate_test.go`

- [ ] **Step 1: Write the test**

`~/c/dev_grillermo_com/migrate_test.go`:

```go
package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/grillermo/blogllermo/store"
)

// legacySchema is the schema dev.grillermo used before blogllermo.
const legacySchema = `
CREATE TABLE posts (id INTEGER PRIMARY KEY, slug TEXT NOT NULL UNIQUE, title TEXT NOT NULL, eyebrow TEXT NOT NULL DEFAULT '',
	dek TEXT NOT NULL DEFAULT '', published TEXT NOT NULL, reading_min INTEGER NOT NULL DEFAULT 1, updated_at TEXT NOT NULL, draft INTEGER NOT NULL DEFAULT 0);
CREATE TABLE blocks (id INTEGER PRIMARY KEY, post_id INTEGER NOT NULL REFERENCES posts(id) ON DELETE CASCADE, position INTEGER NOT NULL, html TEXT NOT NULL, markdown TEXT);
CREATE INDEX blocks_by_post ON blocks(post_id, position);
CREATE TABLE revisions (id INTEGER PRIMARY KEY, post_id INTEGER NOT NULL, target TEXT NOT NULL, before TEXT NOT NULL, after TEXT NOT NULL, created_at TEXT NOT NULL);
INSERT INTO posts VALUES (4, 'specs-first', 'Specs first', 'Process', 'Write the spec.', '2026-12-10', 3, '2026-12-11T09:30:00-06:00', 0);
INSERT INTO posts VALUES (5, 'untitled', 'Untitled', '', '', '2026-12-15', 1, '2026-12-15T10:00:00-06:00', 1);
INSERT INTO blocks VALUES (10, 4, 0, '<p>One.</p>', NULL);
INSERT INTO blocks VALUES (11, 4, 1, '<h2 id="x">X</h2>', '## X');
INSERT INTO revisions VALUES (1, 4, 'title', 'Spec', 'Specs first', '2026-12-10T10:00:00-06:00');
INSERT INTO revisions VALUES (2, 4, 'block:10', '<p>1</p>', '<p>One.</p>', '2026-12-10T10:01:00-06:00');
INSERT INTO revisions VALUES (3, 4, 'published', 'draft', '2026-12-10', '2026-12-10T10:02:00-06:00');
`

func TestMigrateLegacy(t *testing.T) {
	path := filepath.Join(t.TempDir(), "blog.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(legacySchema); err != nil {
		t.Fatal(err)
	}
	db.Close()

	backup, err := migrateLegacy(path, time.Date(2026, 12, 16, 13, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(backup); err != nil || filepath.Base(backup) != "blog.db.bak-20261216-130000" {
		t.Fatalf("backup %s: %v", backup, err)
	}
	if _, err := migrateLegacy(path, time.Now()); err == nil {
		t.Fatal("migrating twice should fail")
	}

	mx, _ := time.LoadLocation("America/Mexico_City")
	st, err := store.Open(path, mx)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	p, err := st.PostBySlug("specs-first")
	if err != nil {
		t.Fatal(err)
	}
	if p.ID != 4 || p.Field("title") != "Specs first" || p.Field("eyebrow") != "Process" || p.Field("dek") != "Write the spec." || p.ReadingMin != 3 || p.Draft {
		t.Fatalf("post %+v", p)
	}
	if got := p.PublishedAt.Format(time.RFC3339); got != "2026-12-10T12:00:00-06:00" {
		t.Fatalf("published %s", got)
	}
	if got := p.UpdatedAt.Format(time.RFC3339); got != "2026-12-11T09:30:00-06:00" {
		t.Fatalf("updated %s", got)
	}
	draft, _ := st.PostBySlug("untitled")
	if !draft.Draft || draft.Field("title") != "Untitled" {
		t.Fatalf("draft %+v", draft)
	}
	if _, ok := draft.Fields["eyebrow"]; ok {
		t.Fatal("empty eyebrow was copied")
	}
	bl, _ := st.Blocks(4)
	if len(bl) != 2 || bl[0].ID != 10 || bl[1].Markdown == nil || *bl[1].Markdown != "## X" {
		t.Fatalf("blocks %+v", bl)
	}
	var targets []string
	rows, _ := st.DB().Query("SELECT target FROM revisions ORDER BY id")
	for rows.Next() {
		var s string
		rows.Scan(&s)
		targets = append(targets, s)
	}
	rows.Close()
	if len(targets) != 3 || targets[0] != "field:title" || targets[1] != "block:10" || targets[2] != "publish" {
		t.Fatalf("revisions %v", targets)
	}
	var n int
	st.DB().QueryRow("SELECT count(*) FROM sqlite_master WHERE name LIKE 'legacy_%'").Scan(&n)
	if n != 0 {
		t.Fatalf("%d legacy tables left", n)
	}
}
```

- [ ] **Step 2: Write the command**

`~/c/dev_grillermo_com/migrate.go`:

```go
package main

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/grillermo/blogllermo"
	"github.com/grillermo/blogllermo/store"
	_ "modernc.org/sqlite"
)

// legacyRevisionTargets maps the revision targets of the pre-blogllermo schema to blogllermo's.
var legacyRevisionTargets = map[string]string{"title": "field:title", "eyebrow": "field:eyebrow", "dek": "field:dek", "published": "publish"}

// migrateToBlogllermo converts data/blog.db (or $DB_PATH) from the schema the
// site used before blogllermo, once. It first writes a consistent copy of the
// database next to it (blog.db.bak-<time>).
func migrateToBlogllermo(args []string) error {
	path := blogllermo.DBPath()
	backup, err := migrateLegacy(path, time.Now())
	if err != nil {
		return err
	}
	log.Printf("migrated %s (backup at %s)", path, backup)
	return nil
}

func migrateLegacy(path string, at time.Time) (string, error) {
	mx, err := time.LoadLocation("America/Mexico_City")
	if err != nil {
		return "", err
	}
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(5000)")
	if err != nil {
		return "", err
	}
	var version, legacy int
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		db.Close()
		return "", err
	}
	if err := db.QueryRow("SELECT count(*) FROM pragma_table_info('posts') WHERE name = 'eyebrow'").Scan(&legacy); err != nil {
		db.Close()
		return "", err
	}
	if version != 0 || legacy == 0 {
		db.Close()
		return "", errors.New("nothing to migrate: this is not a database from before blogllermo")
	}
	backup := path + ".bak-" + at.Format("20060102-150405")
	if _, err := db.Exec("VACUUM INTO ?", backup); err != nil {
		db.Close()
		return "", fmt.Errorf("backup: %w", err)
	}
	// Set the old tables aside so blogllermo can create its own.
	_, err = db.Exec(`ALTER TABLE posts RENAME TO legacy_posts;
ALTER TABLE blocks RENAME TO legacy_blocks;
ALTER TABLE revisions RENAME TO legacy_revisions;
DROP INDEX IF EXISTS blocks_by_post;`)
	db.Close()
	if err != nil {
		return "", fmt.Errorf("set aside the old tables: %w", err)
	}

	st, err := store.Open(path, mx)
	if err != nil {
		return "", err
	}
	defer st.Close()
	tx, err := st.DB().Begin()
	if err != nil {
		return "", err
	}
	defer tx.Rollback()

	rows, err := tx.Query("SELECT id, slug, title, eyebrow, dek, published, reading_min, updated_at, draft FROM legacy_posts")
	if err != nil {
		return "", err
	}
	type legacyPost struct {
		id                                       int64
		slug, title, eyebrow, dek, published, upd string
		reading                                  int
		draft                                    bool
	}
	var posts []legacyPost
	for rows.Next() {
		var p legacyPost
		if err := rows.Scan(&p.id, &p.slug, &p.title, &p.eyebrow, &p.dek, &p.published, &p.reading, &p.upd, &p.draft); err != nil {
			rows.Close()
			return "", err
		}
		posts = append(posts, p)
	}
	rows.Close()
	for _, p := range posts {
		// The old schema kept a date; the feed always said noon in Mexico City.
		day, err := time.ParseInLocation("2006-01-02", p.published, mx)
		if err != nil {
			return "", fmt.Errorf("post %s: published %q: %w", p.slug, p.published, err)
		}
		updated, err := time.Parse(time.RFC3339, p.upd)
		if err != nil {
			return "", fmt.Errorf("post %s: updated_at %q: %w", p.slug, p.upd, err)
		}
		if _, err := tx.Exec("INSERT INTO posts (id, kind, slug, draft, published_at, updated_at, reading_min) VALUES (?, 'post', ?, ?, ?, ?, ?)",
			p.id, p.slug, p.draft, store.Stamp(day.Add(12*time.Hour)), store.Stamp(updated), p.reading); err != nil {
			return "", err
		}
		for name, value := range map[string]string{"title": p.title, "eyebrow": p.eyebrow, "dek": p.dek} {
			if value == "" && name != "title" {
				continue
			}
			if _, err := tx.Exec("INSERT INTO fields (post_id, name, value) VALUES (?, ?, ?)", p.id, name, value); err != nil {
				return "", err
			}
		}
	}
	if _, err := tx.Exec("INSERT INTO blocks (id, post_id, position, html, markdown) SELECT id, post_id, position, html, markdown FROM legacy_blocks"); err != nil {
		return "", err
	}
	revs, err := tx.Query("SELECT id, post_id, target, before, after, created_at FROM legacy_revisions ORDER BY id")
	if err != nil {
		return "", err
	}
	type rev struct {
		id, post                         int64
		target, before, after, createdAt string
	}
	var all []rev
	for revs.Next() {
		var r rev
		if err := revs.Scan(&r.id, &r.post, &r.target, &r.before, &r.after, &r.createdAt); err != nil {
			revs.Close()
			return "", err
		}
		all = append(all, r)
	}
	revs.Close()
	for _, r := range all {
		if t, ok := legacyRevisionTargets[r.target]; ok {
			r.target = t
		}
		if _, err := tx.Exec("INSERT INTO revisions (id, post_id, target, before, after, created_at) VALUES (?, ?, ?, ?, ?, ?)", r.id, r.post, r.target, r.before, r.after, r.createdAt); err != nil {
			return "", err
		}
	}
	if _, err := tx.Exec("DROP TABLE legacy_revisions; DROP TABLE legacy_blocks; DROP TABLE legacy_posts;"); err != nil {
		return "", err
	}
	return backup, tx.Commit()
}
```

- [ ] **Step 2b: Register the command in main.go**

Task 9 left it out so the branch would build. Replace main.go with:

`~/c/dev_grillermo_com/main.go`:

```go
// Command blog serves dev.grillermo.com with blogllermo: posts in SQLite,
// drawn by the theme in theme/, editable in place by the signed-in admin.
//
//	blog serve [-dev]              run the site (the default)
//	blog migrate-to-blogllermo     convert a database from before blogllermo (once)
package main

import (
	"embed"
	"io/fs"
	"log"

	"github.com/grillermo/blogllermo"
)

//go:embed theme
var themeFS embed.FS

func main() {
	theme, err := fs.Sub(themeFS, "theme")
	if err != nil {
		log.Fatal(err)
	}
	blogllermo.Run(blogllermo.Site{
		Theme:    theme,
		Commands: map[string]blogllermo.Command{"migrate-to-blogllermo": migrateToBlogllermo},
	})
}
```

- [ ] **Step 3: Build and test (in the workspace)**

Run: `cd ~/c/dev_grillermo_com && go vet ./... && go test ./...`
Expected: `ok  devgrillermo`. (go.mod does not require blogllermo yet; `go.work` supplies it. Do not run `go mod tidy` here: it ignores go.work and would try to fetch the unpublished module.)

- [ ] **Step 4: Commit on the branch**

```bash
cd ~/c/dev_grillermo_com
git add main.go migrate.go migrate_test.go
git commit -m "Add migrate-to-blogllermo

It converts the database from before blogllermo once, keeping a
VACUUM INTO backup next to it.

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>"
```

(Committing on the branch is allowed: `main`, which deploys, is untouched until Task 15.)

### Task 11: Byte comparison script

**Files:** Create: `~/c/dev_grillermo_com/scripts/compare-render.sh`

- [ ] **Step 1: Write the script**

`~/c/dev_grillermo_com/scripts/compare-render.sh`:

```bash
#!/usr/bin/env bash
# Compare what visitors get from two builds of the blog: the one before
# blogllermo (on the old database) and the one after (on the migrated copy).
# Every public URL must answer with the same status, Content-Type,
# Cache-Control and body. Redirects only need the same target: the old app's
# /<slug> -> /<slug>/ was a 307 from Go's ServeMux, blogllermo's is a 301.
# Run from the repo root:
#   scripts/compare-render.sh OLD_BINARY OLD_DB NEW_BINARY NEW_DB
set -euo pipefail
old_bin=$1 old_db=$2 new_bin=$3 new_db=$4
work=$(mktemp -d)
pids=()
cleanup() { kill "${pids[@]}" 2>/dev/null || true; rm -rf "$work"; }
trap cleanup EXIT

start() { # binary db port
	ADDR=127.0.0.1:$3 DB_PATH=$2 ADMIN_EMAIL=compare@example.com ADMIN_PASSWORD=compare BASE_URL=https://dev.grillermo.com "$1" serve >"$work/$3.log" 2>&1 &
	pids+=($!)
	for _ in $(seq 50); do curl -fs -o /dev/null "http://127.0.0.1:$3/robots.txt" && return; sleep 0.1; done
	echo "server on $3 did not start:" >&2
	cat "$work/$3.log" >&2
	exit 1
}
start "$old_bin" "$old_db" 7391
start "$new_bin" "$new_db" 7392

urls=(/ /feed.xml /authz /robots.txt /style.css /favicon.ico /favicon.svg /apple-touch-icon.png /index.html /no-such-post/)
while IFS= read -r slug; do
	urls+=("/$slug/" "/$slug" "/$slug/index.html")
done < <(sqlite3 "$old_db" "SELECT slug FROM posts WHERE draft = 0 ORDER BY id")
# Drafts must stay hidden from visitors on both.
while IFS= read -r slug; do
	urls+=("/$slug/")
done < <(sqlite3 "$old_db" "SELECT slug FROM posts WHERE draft = 1 ORDER BY id")

fail=0
for u in "${urls[@]}"; do
	for port in 7391 7392; do
		read -r code location < <(curl -s -D "$work/h$port" -o "$work/b$port" -w '%{http_code} %{redirect_url}\n' "http://127.0.0.1:$port$u")
		if [[ $code == 3* ]]; then
			echo "redirect ${location#http://127.0.0.1:$port}" >"$work/k$port"
			: >"$work/b$port"
		else
			{ echo "$code"; grep -iE '^(content-type|cache-control):' "$work/h$port" | tr -d '\r' | sort; } >"$work/k$port"
		fi
	done
	if ! cmp -s "$work/k7391" "$work/k7392" || ! cmp -s "$work/b7391" "$work/b7392"; then
		echo "DIFFERS: $u"
		diff -u "$work/k7391" "$work/k7392" || true
		diff -u "$work/b7391" "$work/b7392" | head -40 || true
		fail=1
	fi
done
echo "${#urls[@]} URLs compared"
exit $fail
```

- [ ] **Step 2: Check it**

Run: `cd ~/c/dev_grillermo_com && chmod +x scripts/compare-render.sh && shellcheck -S warning scripts/compare-render.sh`
Expected: no output.

- [ ] **Step 3: Commit**

```bash
cd ~/c/dev_grillermo_com
git add scripts/compare-render.sh
git commit -m "Add a script comparing visitor pages before and after blogllermo

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>"
```

### Task 12: Compare against a copy of the production database

- [ ] **Step 1: Read the machine notes** — `~/c/agents-configs/reference/my-machines.md` (required before any SSH to the macmini).

- [ ] **Step 2: Copy the production database and build both binaries**

```bash
mkdir -p /tmp/bl-compare/old /tmp/bl-compare/new
command ssh macmini 'sqlite3 ~/c/dev_grillermo_com/data/blog.db ".backup /tmp/blog-prod.db"'
command scp macmini:/tmp/blog-prod.db /tmp/bl-compare/old/blog.db
cd ~/c/dev_grillermo_com
git worktree add /tmp/bl-compare/main-src main
(cd /tmp/bl-compare/main-src && go build -o /tmp/bl-compare/old-blog .)
git worktree remove /tmp/bl-compare/main-src
go build -o /tmp/bl-compare/new-blog .
sqlite3 /tmp/bl-compare/old/blog.db "VACUUM INTO '/tmp/bl-compare/new/blog.db'"
DB_PATH=/tmp/bl-compare/new/blog.db /tmp/bl-compare/new-blog migrate-to-blogllermo
```

Expected: the last line logs `migrated /tmp/bl-compare/new/blog.db (backup at …)`. (Adjust the ssh form to what my-machines.md says if it differs.)

- [ ] **Step 3: Compare**

Run: `cd ~/c/dev_grillermo_com && scripts/compare-render.sh /tmp/bl-compare/old-blog /tmp/bl-compare/old/blog.db /tmp/bl-compare/new-blog /tmp/bl-compare/new/blog.db`
Expected: `N URLs compared` and exit 0, with no `DIFFERS:` lines. Any difference is a bug in the theme templates or the engine: fix it, commit, rerun from Step 2's `go build`.

### Task 13: Check the editor in a browser

- [ ] **Step 1: Read the chrome-devtools CLI instructions** (the chrome-devtools rule: the newest `skills/chrome-devtools-cli/SKILL.md` under the chrome-devtools-mcp plugin cache).

- [ ] **Step 2: Run the new build on the migrated copy**

```bash
cd ~/c/dev_grillermo_com
ADDR=127.0.0.1:7393 DB_PATH=/tmp/bl-compare/new/blog.db ADMIN_EMAIL=me@example.com ADMIN_PASSWORD=check BASE_URL=http://127.0.0.1:7393 ./blog serve -dev
```

(Build it first with `go build -o blog .`. Start it from the REPL with a short `.timeout()` so it moves to the background.) The session cookie is `Secure`; Chrome accepts it on 127.0.0.1.

- [ ] **Step 3: Walk through every editor feature and screenshot each**

At http://127.0.0.1:7393/authz sign in, then check, with a screenshot after each:
1. The home page shows **+ New** and the ⋯ menu in dev's colours (accent pill, not the bl-base defaults).
2. **+ New** opens `/untitled/` with the caret in the title (placeholder styling); typing a title and pressing Enter changes the URL to the new slug and the tab title to "<title> · dev.grillermo".
3. "+ eyebrow" and "+ summary" chips open their fields; clearing a field brings the chip back.
4. The composer adds `## Heading\n\ntext`; the contents list gains the heading.
5. Clicking that Markdown block shows its source; editing and clicking outside re-renders; Esc cancels.
6. On an existing post, click a paragraph, edit it in place, click outside: "Saved" toast; reload shows the edit.
7. Stop the server, try an edit: the box turns red and the toast says the server is unreachable; restart, click outside again: it saves.
8. **Publish** on the draft goes to its public URL; signed out (⋯ → Sign out), the page shows no editor.

Expected: every step behaves as described. Fix anything that does not (commit on the branch), then stop the server.

### Task 14: README and .env.example

**Files:** Modify: `~/c/dev_grillermo_com/README.md`, `~/c/dev_grillermo_com/.env.example`

- [ ] **Step 1: Update the docs**

In `README.md`:
- First paragraph: "Guillermo's engineering blog, run by [blogllermo](https://github.com/grillermo/blogllermo): posts in a SQLite database, drawn by the theme in `theme/`, editable in place by the signed-in admin."
- "Run it locally": add `go run . serve -dev   # reloads theme/ on every request` and a note that a checkout of blogllermo at `../blogllermo` plus the gitignored `go.work` (`go 1.27.0\n\nuse (\n\t.\n\t../blogllermo\n)`) builds against the local engine.
- "Data": replace the `./blog import` paragraph with: "`./blog migrate-to-blogllermo` converts a database from before blogllermo once (it writes `blog.db.bak-<time>` first)."
- "Layout": replace the file list with: "`main.go` hands the embedded `theme/` to blogllermo; `migrate.go` is the one-off migration. `theme/theme.yml` declares the fields (title, eyebrow, dek) and routes; `theme/templates/` are the pages; `theme/static/` the stylesheet, icons and the theme's editor files (`admin.css`, `admin.js`). `scripts/compare-render.sh` compares visitor pages between two builds."
- In "Editing", note: "Sign-in uses the `bl_session` cookie."

In `.env.example`, after the `# BASE_URL=…` line add `# THEME_DIR=theme   # only for serve -dev`.

- [ ] **Step 2: Commit**

```bash
cd ~/c/dev_grillermo_com
git add README.md .env.example
git commit -m "Document running on blogllermo

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>"
```

### Task 15: Publish blogllermo v0.1.0 and deploy dev.grillermo.com

This changes production. **Ask the user before Step 1**, and agree on a moment: the site answers 502 for about a minute between Steps 4 and 5.

- [ ] **Step 1: Push blogllermo** (with the user's go-ahead)

```bash
cd ~/c/blogllermo
git remote get-url github
gh repo view grillermo/blogllermo --json visibility
git tag v0.1.0
git push -u github main
git push github v0.1.0
```

The first two commands check that the `github` remote exists and that the GitHub repo exists and is public (`go get` in Step 2 fetches it through the module proxy). If either fails, stop and ask the user. The tag goes on the commit that passed Tasks 12–13, so any engine fix made during those tasks is included.

- [ ] **Step 2: Require the published version in dev**

```bash
cd ~/c/dev_grillermo_com
GOWORK=off go get github.com/grillermo/blogllermo@v0.1.0
GOWORK=off go mod tidy
GOWORK=off go vet ./... && GOWORK=off go test ./...
```

Expected: `ok  devgrillermo` built against the published module (no go.work).

- [ ] **Step 3: Commit and merge into main**

```bash
cd ~/c/dev_grillermo_com
git add go.mod go.sum
git commit -m "Require blogllermo v0.1.0

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>"
git switch main
git merge --ff-only blogllermo
```

- [ ] **Step 4: Let it land on the macmini**

Whatever normally carries dev_grillermo_com's `main` to the macmini (git-sync; check my-machines.md) brings the commit; `./activate` rebuilds through `./serve`. The new binary stops at start with "this database has a schema from before blogllermo" — expected.

- [ ] **Step 5: Migrate and restart on the macmini**

```bash
command ssh macmini 'cd ~/c/dev_grillermo_com && ./blog migrate-to-blogllermo && ./serve'
```

Expected: `migrated data/blog.db (backup at data/blog.db.bak-…)`, then the tmux session `dev_grillermo_com` running the new build.

- [ ] **Step 6: Verify production**

```bash
for u in / /feed.xml /robots.txt /authz; do curl -s -o /dev/null -w "%{http_code} $u\n" https://dev.grillermo.com$u; done
sqlite3 /tmp/bl-compare/old/blog.db "SELECT slug FROM posts WHERE draft = 0" | while read -r s; do curl -s -o /dev/null -w "%{http_code} /$s/\n" "https://dev.grillermo.com/$s/"; done
```

Expected: every line `200`. Then sign in at https://dev.grillermo.com/authz (the old cookie no longer works) and edit and revert one paragraph.

Rollback, if anything is wrong: on the macmini `cp data/blog.db.bak-<time> data/blog.db`, `git revert` the merge in dev_grillermo_com, let it land, `./serve`.

---


---

## Done when

- [ ] `cd ~/c/dev_grillermo_com && go vet ./... && go test ./...` prints `ok  devgrillermo` (with `go.work`; Task 10), and Task 10's commit is on branch `blogllermo`.
- [ ] `shellcheck -S warning scripts/compare-render.sh` prints nothing and the script is executable (Task 11).
- [ ] `scripts/compare-render.sh /tmp/bl-compare/old-blog /tmp/bl-compare/old/blog.db /tmp/bl-compare/new-blog /tmp/bl-compare/new/blog.db` prints `N URLs compared`, no `DIFFERS:` lines, exit 0, on a migrated copy of the production database (Task 12). This is the master plan's self-review check "Engine extracted, dev runs on it with no visible change … verified byte for byte in Task 12 (the only differences are the redirect status codes)".
- [ ] All eight editor checks of Task 13 pass in a browser, with a screenshot each.
- [ ] README.md and .env.example updated and committed (Task 14).
- [ ] blogllermo `main` and tag `v0.1.0` are on GitHub; in dev, `GOWORK=off go vet ./... && GOWORK=off go test ./...` prints `ok  devgrillermo` against the published module (Task 15 Step 2). Self-review: "Pinned version + local go.work: Tasks 8, 15".
- [ ] dev `main` == branch `blogllermo` (ff-only merge); on the macmini `./blog migrate-to-blogllermo` logged `migrated data/blog.db (backup at data/blog.db.bak-…)` and the tmux session `dev_grillermo_com` runs the new build. Self-review: "dev database migration with backup: Tasks 3, 10".
- [ ] Task 15 Step 6: every `curl` line is `200` for `/`, `/feed.xml`, `/robots.txt`, `/authz` and each published `/<slug>/`; sign-in at https://dev.grillermo.com/authz works (new `bl_session` cookie) and a paragraph edit saves and reverts.

## Notes for the coordinator

- **Part 06 is already committed.** Task 10 Step 4 stages only `main.go migrate.go migrate_test.go`.
- **The `github` remote and GitHub repo are checked in Task 15 Step 1** before pushing; if either is missing, stop and ask the user.
- **`v0.1.0` is tagged in Task 15 Step 1**, after Tasks 12–13, so any engine fix they lead to is in the tagged commit.
- **Production service.** dev_grillermo_com is deployed from `main` by git-sync (decision 8). Every commit in Tasks 10–14 stays on branch `blogllermo`; only Task 15 Step 3 touches `main`, and only after the user agrees. Tasks 12, 13 and 15 need ssh to the macmini; read `~/c/agents-configs/reference/my-machines.md` first.
- **Task 13's `./blog` binary** is built in the repo root (`go build -o blog .`). dev's `.gitignore` already lists `/blog` and `/data/`, so it will not be staged.
- **No `go mod tidy` before Task 15.** `go mod tidy` ignores `go.work` and tries to fetch the unpublished module (Task 10 Step 3 says the same). Task 15 is the first place it runs, with `GOWORK=off`.
