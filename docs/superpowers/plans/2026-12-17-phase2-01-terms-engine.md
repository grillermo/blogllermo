# blogllermo phase 2, part 01/3: terms in the engine — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use subagent-driven-development (recommended) or executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** blogllermo stores categories and tags (terms), shows them on posts through a `bl/terms` control, serves a page per term, and lets the admin set a post's terms through `PUT /api/posts/{id}/terms/{taxonomy}` with autocomplete from `GET /api/terms/{taxonomy}`.

**Architecture:** A second store migration adds `terms` and `post_terms`. Posts load their terms with their fields (`Post.TermsBy`, read in templates as `.Post.Terms "tags"`). theme.yml gains the field type `taxonomy` and `routes.taxonomy` (`tags: /tags/{term}/`), rendered with `templates/term.html`. The API answers with the theme's own `bl/terms` markup, so the JS never builds the visible list.

**Tech Stack:** Go 1.27, modernc.org/sqlite, html/template, net/http (ServeMux patterns).

**Spec:** `docs/superpowers/specs/2026-12-16-blogllermo-design.md` ("Storage", "Editing API", "Themes", "Phases" 2).
**Index:** `docs/superpowers/plans/2026-12-17-phase2-00-index.md` (decisions D1–D12 apply here).
**Next part:** `2026-12-17-phase2-02-editor-images.md`.

---

## Prerequisites

~/c/blogllermo on `main` at or after `71762bb` (tag `v0.1.0`), clean, tests passing:

~~~bash
cd ~/c/blogllermo && git status --short && go vet ./... && go test ./...
~~~

Expected: no status lines, then `ok` for every package.

Work on a branch: `git switch -c phase2`. Every task commits on it. Part 03 merges it.

## Files

| File | Change |
|---|---|
| `theme/pattern.go` | a pattern's one variable is named by the caller (`{slug}` or `{term}`) |
| `store/store.go` | migration 2: `terms`, `post_terms` |
| `store/terms.go` (new) | `Term`, loading, `SetTerms`, `AllTerms`, `TermBySlug` |
| `store/posts.go` | `Post.TermsBy`, one list query for `Posts` and `PostsWithTerm` |
| `store/edit.go` | `Fold` split out of `Slugify`; `SavePost` saves terms |
| `theme/config.go`, `theme/theme.go`, `theme/page.go`, `theme/controls.html` | type `taxonomy`, `routes.taxonomy`, `term` template, `termURL`, `terms`, `bl/terms`, `bl/term-picker`, `RenderTerms` |
| `web/server.go` | term pages; new routes |
| `web/terms.go` (new) | the two terms endpoints |
| `web/api.go` | `putField` refuses taxonomy fields |
| `testdata/theme/…` | a `tags` taxonomy, `term.html`, tags on `post.html` |

---

### Task 1: Patterns with a named variable

`routes.taxonomy` needs `{term}` where posts use `{slug}`. `ParsePattern` takes the one variable name it allows.

**Files:**
- Modify: `theme/pattern.go` (whole file), `theme/theme.go` (`compileRoutes`), `web/server.go` (redirect loop in `site`)
- Test: `theme/theme_test.go` (`TestPattern`)

- [ ] **Step 1: Write the failing test.** Replace `TestPattern` in `theme/theme_test.go` with:

~~~go
func TestPattern(t *testing.T) {
	p, _ := ParsePattern("/blog/{slug}/", "slug")
	if s, ok := p.Match("/blog/hello/"); !ok || s != "hello" {
		t.Fatal(s, ok)
	}
	for _, miss := range []string{"/blog/hello", "/blog//", "/hello/", "/blog/a/b/"} {
		if _, ok := p.Match(miss); ok {
			t.Fatalf("matched %q", miss)
		}
	}
	if p.Expand("x") != "/blog/x/" || !p.HasVar() {
		t.Fatal(p.Expand("x"))
	}
	if _, err := ParsePattern("blog/{slug}", "slug"); err == nil {
		t.Fatal("pattern without leading slash")
	}
	tp, err := ParsePattern("/category/{term}/", "term")
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := tp.Match("/category/musica/"); !ok || v != "musica" || tp.Expand("x") != "/category/x/" {
		t.Fatal(v, ok, tp.Expand("x"))
	}
	if _, err := ParsePattern("/category/{slug}/", "term"); err == nil || !strings.Contains(err.Error(), "only variable is {term}") {
		t.Fatalf("{slug} where {term} belongs: %v", err)
	}
	if _, err := ParsePattern("/{slug}/{slug}/", "slug"); err == nil {
		t.Fatal("two variables")
	}
	plain, _ := ParsePattern("/index.html", "slug")
	if plain.HasVar() || plain.Expand("x") != "/index.html" {
		t.Fatal("a pattern without its variable")
	}
}
~~~

- [ ] **Step 2: Run it and see it fail**

Run: `go test ./theme/ -run TestPattern`
Expected: build failure, `too many arguments in call to ParsePattern`.

- [ ] **Step 3: Implement.** Replace `theme/pattern.go` with:

~~~go
package theme

import (
	"fmt"
	"strings"
)

// Pattern is a URL path from theme.yml such as /{slug}/ or /category/{term}/.
// Its one variable stands for one whole path segment. Paths are compared escaped.
type Pattern struct {
	raw   string
	parts []string
	name  string // the variable's name; "" when the path has none
}

// ParsePattern reads s, whose only variable may be {name}, at most once.
func ParsePattern(s, name string) (Pattern, error) {
	if !strings.HasPrefix(s, "/") {
		return Pattern{}, fmt.Errorf("%q must start with /", s)
	}
	p := Pattern{raw: s, parts: strings.Split(s, "/")}
	v := "{" + name + "}"
	for _, part := range p.parts {
		if !strings.ContainsAny(part, "{}") {
			continue
		}
		if part != v {
			return Pattern{}, fmt.Errorf("%q: the only variable is %s, as a whole segment", s, v)
		}
		if p.name != "" {
			return Pattern{}, fmt.Errorf("%q: %s can appear once", s, v)
		}
		p.name = name
	}
	return p, nil
}

// HasVar reports whether the path has its variable.
func (p Pattern) HasVar() bool { return p.name != "" }

func (p Pattern) String() string { return p.raw }

// Match reports whether path fits the pattern and returns the variable's segment.
func (p Pattern) Match(path string) (string, bool) {
	segs := strings.Split(path, "/")
	if len(segs) != len(p.parts) {
		return "", false
	}
	val := ""
	for i, part := range p.parts {
		switch {
		case p.name != "" && part == "{"+p.name+"}":
			if segs[i] == "" {
				return "", false
			}
			val = segs[i]
		case part != segs[i]:
			return "", false
		}
	}
	return val, true
}

// Expand fills in the variable.
func (p Pattern) Expand(v string) string {
	if p.name == "" {
		return p.raw
	}
	return strings.Replace(p.raw, "{"+p.name+"}", v, 1)
}
~~~

In `theme/theme.go` `compileRoutes`, change the four uses:

~~~go
	if t.Post, err = ParsePattern(r.Post, "slug"); err != nil {
		return fmt.Errorf("theme.yml: routes.post: %w", err)
	}
	if !t.Post.HasVar() {
~~~

~~~go
		from, err := ParsePattern(rd.From, "slug")
~~~

~~~go
		to, err := ParsePattern(rd.To, "slug")
~~~

~~~go
		if to.HasVar() && !from.HasVar() {
~~~

In `web/server.go` `site`, the redirect loop: `if rd.From.HasSlug() {` becomes `if rd.From.HasVar() {`.

- [ ] **Step 4: Run the tests**

Run: `go vet ./... && go test ./...`
Expected: `ok` for every package (the "bad pattern" case of `TestBrokenThemesFailAtLoad` still finds "only variable is {slug}").

- [ ] **Step 5: Commit**

~~~bash
git add theme/pattern.go theme/theme.go theme/theme_test.go web/server.go
git commit -m "Name a pattern's variable, so taxonomy routes can use {term}

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>"
~~~

---

### Task 2: Terms in the store

**Files:**
- Modify: `store/store.go` (append to `migrations`), `store/posts.go`, `store/edit.go` (`Slugify`, `SavePost`)
- Create: `store/terms.go`
- Test: `store/terms_test.go` (new)

- [ ] **Step 1: Write the failing tests.** Create `store/terms_test.go`:

~~~go
package store

import (
	"database/sql"
	"errors"
	"maps"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func termNames(ts []Term) []string {
	out := []string{}
	for _, t := range ts {
		out = append(out, t.Name)
	}
	return out
}

func TestSetTerms(t *testing.T) {
	st := open(t)
	p := hello(t, st)
	got, err := st.SetTerms(p.ID, "tags", []string{"  Go ", "SQLite", "go", "", "Bases   de datos"})
	if err != nil {
		t.Fatal(err)
	}
	if names := termNames(got.Terms("tags")); !slices.Equal(names, []string{"Go", "SQLite", "Bases de datos"}) {
		t.Fatalf("terms %v", names)
	}
	if s := got.Terms("tags")[2].Slug; s != "bases-de-datos" {
		t.Fatalf("slug %q", s)
	}
	// A name that slugs like an existing term is that term, with its first name.
	got, _ = st.SetTerms(p.ID, "tags", []string{"sqlite", "GO"})
	if names := termNames(got.Terms("tags")); !slices.Equal(names, []string{"SQLite", "Go"}) {
		t.Fatalf("reordered %v", names)
	}
	if got, _ = st.SetTerms(p.ID, "tags", nil); len(got.Terms("tags")) != 0 {
		t.Fatal("not cleared")
	}
	var before, after string
	st.db.QueryRow("SELECT before, after FROM revisions WHERE target = 'terms:tags' ORDER BY id DESC LIMIT 1").Scan(&before, &after)
	if before != `["SQLite","Go"]` || after != `[]` {
		t.Fatalf("revision %s -> %s", before, after)
	}
	if _, err := st.SetTerms(99, "tags", []string{"x"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing post: %v", err)
	}
	// Each taxonomy has its own terms.
	st.SetTerms(p.ID, "categories", []string{"Go"})
	st.SetTerms(p.ID, "tags", []string{"Go"})
	got, _ = st.PostByID(p.ID)
	cats, tags := got.Terms("categories"), got.Terms("tags")
	if len(cats) != 1 || len(tags) != 1 || cats[0].ID == tags[0].ID || cats[0].Taxonomy != "categories" {
		t.Fatalf("categories %+v tags %+v", cats, tags)
	}
}

func TestTermListings(t *testing.T) {
	st := open(t)
	p := hello(t, st)
	d, _ := st.CreateDraft("post", "title")
	st.SetTerms(p.ID, "tags", []string{"Go", "Web"})
	st.SetTerms(d.ID, "tags", []string{"Go", "Drafty"})
	st.SetTerms(p.ID, "tags", []string{"Go"}) // Web is now on no post
	counts := func(ts []Term) map[string]int {
		m := map[string]int{}
		for _, t := range ts {
			m[t.Name] = t.Count
		}
		return m
	}
	if got, _ := st.AllTerms("tags", false); !maps.Equal(counts(got), map[string]int{"Go": 1}) {
		t.Fatalf("visitors: %+v", got)
	}
	if got, _ := st.AllTerms("tags", true); !maps.Equal(counts(got), map[string]int{"Drafty": 1, "Go": 2}) {
		t.Fatalf("admin: %+v", got)
	}
	term, err := st.TermBySlug("tags", "go")
	if err != nil || term.Name != "Go" || term.Taxonomy != "tags" {
		t.Fatal(term, err)
	}
	if _, err := st.TermBySlug("tags", "web"); err != nil {
		t.Fatal("a term on no post stays in the table:", err)
	}
	if _, err := st.TermBySlug("categories", "go"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if posts, _ := st.PostsWithTerm(term.ID, false); len(posts) != 1 || posts[0].ID != p.ID || posts[0].Terms("tags")[0].Name != "Go" {
		t.Fatalf("visitor posts %+v", posts)
	}
	if posts, _ := st.PostsWithTerm(term.ID, true); len(posts) != 2 || posts[0].ID != d.ID {
		t.Fatalf("admin posts %+v", posts)
	}
}

func TestSavePostWithTerms(t *testing.T) {
	st := open(t)
	p, err := st.SavePost(&Post{Slug: "imported", PublishedAt: time.Now(), Fields: map[string]string{"title": "Imported"},
		TermsBy: map[string][]Term{"categories": {{Name: "musica", Slug: "musica"}, {Name: "Vida Diaria"}}}}, []string{"<p>x</p>"})
	if err != nil {
		t.Fatal(err)
	}
	if got := p.Terms("categories"); len(got) != 2 || got[0].Slug != "musica" || got[1].Slug != "vida-diaria" {
		t.Fatalf("%+v", got)
	}
}

// A database written by v0.1.0 (schema version 1) gains the terms tables and keeps its posts.
func TestUpgradeFromVersion1(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{migrations[0], "PRAGMA user_version = 1",
		"INSERT INTO posts (slug, published_at, updated_at) VALUES ('old', '2026-12-01T00:00:00Z', '2026-12-01T00:00:00Z')"} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()
	st, err := Open(path, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	p, err := st.PostBySlug("old")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetTerms(p.ID, "tags", []string{"Go"}); err != nil {
		t.Fatal(err)
	}
}

func TestFold(t *testing.T) {
	for in, want := range map[string]string{"Cómo revisamos PRs": "como-revisamos-prs", "  ¿Qué?  ": "que", "!!!": "", "BASÉS": "bases"} {
		if got := Fold(in); got != want {
			t.Errorf("Fold(%q) = %q, want %q", in, got, want)
		}
	}
	if Slugify("!!!") != "untitled" {
		t.Error("Slugify keeps its fallback")
	}
}
~~~

- [ ] **Step 2: Run them and see them fail**

Run: `go test ./store/`
Expected: build failure: `st.SetTerms undefined`, `unknown field TermsBy`, `undefined: Fold`.

- [ ] **Step 3: Add the migration.** In `store/store.go`, add a second element to `migrations`, after the first one's closing backquote and comma:

~~~go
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
~~~

Migration 1 has shipped and is not edited. Above `func addRevision` add the comment line `// target is block:<id>, field:<name>, terms:<taxonomy> or publish.`

- [ ] **Step 4: Split `Fold` out of `Slugify`.** In `store/edit.go` replace `Slugify` with:

~~~go
// Fold lowercases s, drops accents and turns every run of other characters
// into one dash: "Cómo revisamos PRs" -> "como-revisamos-prs". It can be "".
func Fold(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range slugFold.Replace(strings.ToLower(s)) {
		if unicode.Is(unicode.Mn, r) {
			continue // the accent of a decomposed (NFD) letter
		}
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.TrimRight(b.String(), "-")
}

// Slugify turns a title into a URL path segment: Fold, at most 80 bytes,
// "untitled" when nothing is left.
func Slugify(title string) string {
	s := Fold(title)
	if len(s) > 80 {
		s = strings.TrimRight(s[:80], "-")
	}
	if s == "" {
		return "untitled"
	}
	return s
}
~~~

- [ ] **Step 5: Load terms with posts.** In `store/posts.go`:

Add to `Post`, after `Fields`:

~~~go
	TermsBy     map[string][]Term // the post's terms by taxonomy, in order
~~~

In `scanPost`, the first line becomes:

~~~go
	p := &Post{Fields: map[string]string{}, TermsBy: map[string][]Term{}}
~~~

Replace `loadFields`, `onePost` and `Posts` (keep `PostBySlug` and `PostByID`) with:

~~~go
// byID indexes posts and gives the "?,?,..." and arguments that select them.
func byID(posts []*Post) (map[int64]*Post, string, []any) {
	m := make(map[int64]*Post, len(posts))
	args := make([]any, 0, len(posts))
	marks := make([]string, 0, len(posts))
	for _, p := range posts {
		m[p.ID] = p
		args = append(args, p.ID)
		marks = append(marks, "?")
	}
	return m, strings.Join(marks, ","), args
}

// loadMeta fills in the posts' fields and terms.
func (s *Store) loadMeta(posts ...*Post) error {
	if len(posts) == 0 {
		return nil
	}
	m, marks, args := byID(posts)
	rows, err := s.db.Query("SELECT post_id, name, value FROM fields WHERE post_id IN ("+marks+")", args...)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id int64
		var name, value string
		if err := rows.Scan(&id, &name, &value); err != nil {
			rows.Close()
			return err
		}
		m[id].Fields[name] = value
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	return s.loadTerms(m, marks, args)
}

func (s *Store) onePost(query string, arg any) (*Post, error) {
	p, err := s.scanPost(s.db.QueryRow("SELECT "+postCols+" FROM posts WHERE "+query, arg))
	if err != nil {
		return nil, err
	}
	return p, s.loadMeta(p)
}

// Posts lists the posts of one kind, newest first; with drafts, those come first.
func (s *Store) Posts(kind string, withDrafts bool) ([]*Post, error) {
	return s.listPosts("kind = ?", withDrafts, kind)
}

// PostsWithTerm lists the posts carrying a term, in the order of Posts.
func (s *Store) PostsWithTerm(termID int64, withDrafts bool) ([]*Post, error) {
	return s.listPosts("kind = 'post' AND id IN (SELECT post_id FROM post_terms WHERE term_id = ?)", withDrafts, termID)
}

func (s *Store) listPosts(where string, withDrafts bool, args ...any) ([]*Post, error) {
	q := "SELECT " + postCols + " FROM posts WHERE " + where
	if !withDrafts {
		q += " AND draft = 0"
	}
	rows, err := s.db.Query(q+" ORDER BY draft DESC, published_at DESC, id DESC", args...)
	if err != nil {
		return nil, err
	}
	var posts []*Post
	for rows.Next() {
		p, err := s.scanPost(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		posts = append(posts, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return posts, s.loadMeta(posts...)
}
~~~

- [ ] **Step 6: Write `store/terms.go`**

~~~go
package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
)

// Term is one category, tag, ... of a taxonomy (a theme field of type taxonomy).
type Term struct {
	ID       int64
	Taxonomy string
	Slug     string // the URL segment, exactly as served
	Name     string
	Count    int // posts carrying it; set by AllTerms only
}

// Terms returns the post's terms of one taxonomy, in the order they were given.
func (p *Post) Terms(taxonomy string) []Term { return p.TermsBy[taxonomy] }

// TermName tidies a typed name: trimmed, inner runs of spaces made one.
func TermName(name string) string { return strings.Join(strings.Fields(name), " ") }

func (s *Store) loadTerms(m map[int64]*Post, marks string, args []any) error {
	rows, err := s.db.Query(`SELECT pt.post_id, t.id, t.taxonomy, t.slug, t.name
		FROM post_terms pt JOIN terms t ON t.id = pt.term_id
		WHERE pt.post_id IN (`+marks+`) ORDER BY pt.post_id, pt.position`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var t Term
		if err := rows.Scan(&id, &t.ID, &t.Taxonomy, &t.Slug, &t.Name); err != nil {
			return err
		}
		m[id].TermsBy[t.Taxonomy] = append(m[id].TermsBy[t.Taxonomy], t)
	}
	return rows.Err()
}

// setTerms makes the post's terms of taxonomy exactly want, in that order. A
// term is matched by slug (Slugify of its name when Slug is empty); a missing
// one is created, an existing one keeps its name. Blank names and repeated
// slugs are skipped. It returns the names before and the terms after.
func setTerms(tx *sql.Tx, postID int64, taxonomy string, want []Term) ([]string, []Term, error) {
	before := []string{}
	rows, err := tx.Query(`SELECT t.name FROM post_terms pt JOIN terms t ON t.id = pt.term_id
		WHERE pt.post_id = ? AND t.taxonomy = ? ORDER BY pt.position`, postID, taxonomy)
	if err != nil {
		return nil, nil, err
	}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			return nil, nil, err
		}
		before = append(before, name)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	if _, err := tx.Exec("DELETE FROM post_terms WHERE post_id = ? AND term_id IN (SELECT id FROM terms WHERE taxonomy = ?)", postID, taxonomy); err != nil {
		return nil, nil, err
	}
	after := []Term{}
	seen := map[string]bool{}
	for _, w := range want {
		if w.Name == "" {
			continue
		}
		t := Term{Taxonomy: taxonomy, Slug: w.Slug}
		if t.Slug == "" {
			t.Slug = Slugify(w.Name)
		}
		if seen[t.Slug] {
			continue
		}
		seen[t.Slug] = true
		err := tx.QueryRow("SELECT id, name FROM terms WHERE taxonomy = ? AND slug = ?", taxonomy, t.Slug).Scan(&t.ID, &t.Name)
		if errors.Is(err, sql.ErrNoRows) {
			t.Name = w.Name
			res, err := tx.Exec("INSERT INTO terms (taxonomy, slug, name) VALUES (?, ?, ?)", taxonomy, t.Slug, t.Name)
			if err != nil {
				return nil, nil, err
			}
			t.ID, _ = res.LastInsertId()
		} else if err != nil {
			return nil, nil, err
		}
		if _, err := tx.Exec("INSERT INTO post_terms (post_id, term_id, position) VALUES (?, ?, ?)", postID, t.ID, len(after)); err != nil {
			return nil, nil, err
		}
		after = append(after, t)
	}
	return before, after, nil
}

// SetTerms replaces a post's terms of one taxonomy with names, in that order,
// creating the missing ones. Names are tidied with TermName. The change is kept
// as a terms:<taxonomy> revision whose before and after are JSON lists of names.
func (s *Store) SetTerms(postID int64, taxonomy string, names []string) (*Post, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var n int
	if err := tx.QueryRow("SELECT count(*) FROM posts WHERE id = ?", postID).Scan(&n); err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, ErrNotFound
	}
	want := make([]Term, 0, len(names))
	for _, name := range names {
		want = append(want, Term{Name: TermName(name)})
	}
	before, after, err := setTerms(tx, postID, taxonomy, want)
	if err != nil {
		return nil, err
	}
	afterNames := make([]string, 0, len(after))
	for _, t := range after {
		afterNames = append(afterNames, t.Name)
	}
	b, _ := json.Marshal(before)
	a, _ := json.Marshal(afterNames)
	if err := addRevision(tx, postID, "terms:"+taxonomy, string(b), string(a)); err != nil {
		return nil, err
	}
	if _, err := tx.Exec("UPDATE posts SET updated_at = ? WHERE id = ?", now(), postID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.PostByID(postID)
}

// AllTerms lists the terms of a taxonomy that are on at least one post a
// visitor can see (withDrafts: on any post), by name, with Count set.
func (s *Store) AllTerms(taxonomy string, withDrafts bool) ([]Term, error) {
	q := `SELECT t.id, t.taxonomy, t.slug, t.name, count(*) FROM terms t
		JOIN post_terms pt ON pt.term_id = t.id JOIN posts p ON p.id = pt.post_id
		WHERE t.taxonomy = ? AND p.kind = 'post'`
	if !withDrafts {
		q += " AND p.draft = 0"
	}
	rows, err := s.db.Query(q+" GROUP BY t.id ORDER BY t.name COLLATE NOCASE, t.id", taxonomy)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Term
	for rows.Next() {
		var t Term
		if err := rows.Scan(&t.ID, &t.Taxonomy, &t.Slug, &t.Name, &t.Count); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// TermBySlug finds a term, whether or not any post carries it.
func (s *Store) TermBySlug(taxonomy, slug string) (Term, error) {
	t := Term{Taxonomy: taxonomy, Slug: slug}
	err := s.db.QueryRow("SELECT id, name FROM terms WHERE taxonomy = ? AND slug = ?", taxonomy, slug).Scan(&t.ID, &t.Name)
	if errors.Is(err, sql.ErrNoRows) {
		return t, ErrNotFound
	}
	return t, err
}
~~~

- [ ] **Step 7: Save terms in `SavePost`.** In `store/edit.go` `SavePost`, after the loop that inserts blocks and before `tx.Commit()`:

~~~go
	for taxonomy, terms := range p.TermsBy {
		if _, _, err := setTerms(tx, id, taxonomy, terms); err != nil {
			return nil, err
		}
	}
~~~

Its doc comment's first line becomes `// SavePost inserts a post with its fields, terms (TermsBy) and HTML blocks, replacing any post`.

- [ ] **Step 8: Run the tests**

Run: `go vet ./... && go test ./...`
Expected: `ok` for every package.

- [ ] **Step 9: Commit**

~~~bash
git add store/
git commit -m "Store terms: categories and tags on posts, with revisions

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>"
~~~

---

### Task 3: Taxonomies in the theme

**Files:**
- Modify: `theme/config.go`, `theme/theme.go`, `theme/page.go`, `theme/controls.html`
- Modify: `testdata/theme/theme.yml`, `testdata/theme/templates/post.html`
- Create: `testdata/theme/templates/term.html`
- Test: `theme/theme_test.go`

- [ ] **Step 1: Give the test theme a taxonomy.** In `testdata/theme/theme.yml`, under `fields:` after the `secret` line add `  tags: { type: taxonomy, label: tags }`, and under `routes:` after the `post` line add:

~~~yaml
  taxonomy:
    tags: /tags/{term}/
~~~

Create `testdata/theme/templates/term.html`:

~~~html
{{define "title"}}{{.Term.Name}} · {{.Site.Title}}{{end}}
{{define "main"}}		<main>
			<h1>Tagged {{.Term.Name}}</h1>
			<ol>
				{{- range .Posts}}
				<li><a href="{{.URL}}">{{.Field "title"}}</a>{{if .Draft}} <span class="draft">Draft</span>{{end}}</li>
				{{- end}}
			</ol>
		</main>
{{end}}
~~~

In `testdata/theme/templates/post.html`, after the `{{- with .Post.Field "dek"}}…{{- end}}` lines (before `{{- if .Post.Draft}}`), add:

~~~html
				{{- if .Admin}}
				<div class="tags">{{template "bl/terms" (terms . "tags")}}{{template "bl/term-picker" (terms . "tags")}}</div>
				{{- else if .Post.Terms "tags"}}
				<p class="tags">Tags: {{template "bl/terms" (terms . "tags")}}</p>
				{{- end}}
~~~

- [ ] **Step 2: Write the failing tests.** In `theme/theme_test.go`, add to the `cases` map of `TestBrokenThemesFailAtLoad`:

~~~go
		"taxonomy route on a text field": {"theme.yml", "tags: /tags/{term}/", "dek: /tags/{term}/", `"dek" is not a field of type taxonomy`},
		"taxonomy route without {term}":  {"theme.yml", "tags: /tags/{term}/", "tags: /tags/{slug}/", "only variable is {term}"},
		"role on a taxonomy":             {"theme.yml", "tags: { type: taxonomy", "tags: { type: taxonomy, role: title", "role title needs type text or longtext"},
~~~

and add these tests:

~~~go
func TestTaxonomyNeedsTermTemplate(t *testing.T) {
	m := testTheme(t)
	delete(m, "templates/term.html")
	if _, err := Load(m); err == nil || !strings.Contains(err.Error(), "templates/term.html") {
		t.Fatalf("got %v", err)
	}
}

func TestTermsControls(t *testing.T) {
	th, err := Load(testTheme(t))
	if err != nil {
		t.Fatal(err)
	}
	post := &store.Post{ID: 3, Slug: "hello", PublishedAt: time.Now(), Fields: map[string]string{"title": "Hello"},
		TermsBy: map[string][]store.Term{"tags": {{Taxonomy: "tags", Slug: "go", Name: "Go"}, {Taxonomy: "tags", Slug: "bases-de-datos", Name: "Bases de datos"}}}}
	render := func(admin bool) string {
		var b bytes.Buffer
		if err := th.Render(&b, "post", &Page{Site: &th.Config.Site, Path: "/hello/", Admin: admin, Post: post}); err != nil {
			t.Fatal(err)
		}
		return b.String()
	}
	visitor := render(false)
	if !strings.Contains(visitor, `<p class="tags">Tags: <span class="terms"><a href="/tags/go/" rel="tag">Go</a>, <a href="/tags/bases-de-datos/" rel="tag">Bases de datos</a></span></p>`) {
		t.Fatalf("visitor:\n%s", visitor)
	}
	admin := render(true)
	for _, want := range []string{`<span class="terms" data-bl-terms="tags">`, `data-bl-term-picker="tags"`, `data-bl-term="Bases de datos"`, `placeholder="+ tags"`, `<template><li class="bl-term-chip" data-bl-term="">`} {
		if !strings.Contains(admin, want) {
			t.Fatalf("admin page lacks %q:\n%s", want, admin)
		}
	}
	post.TermsBy = nil
	if strings.Contains(render(false), `class="tags"`) {
		t.Fatal("a post without tags shows the tags line")
	}
	var b bytes.Buffer
	if err := th.RenderTerms(&b, &Page{Site: &th.Config.Site, Admin: true, Post: post}, "tags"); err != nil || b.String() != `<span class="terms" data-bl-terms="tags"></span>` {
		t.Fatalf("%q %v", b.String(), err)
	}
	if err := th.RenderTerms(&b, &Page{Site: &th.Config.Site, Admin: true, Post: post}, "dek"); err == nil {
		t.Fatal("dek is not a taxonomy")
	}
	if th.TermURL(store.Term{Taxonomy: "tags", Slug: "go"}) != "/tags/go/" || th.TermURL(store.Term{Taxonomy: "other", Slug: "go"}) != "" {
		t.Fatal("TermURL")
	}
}
~~~

- [ ] **Step 3: Run them and see them fail**

Run: `go test ./theme/`
Expected: build failure (`th.RenderTerms undefined`, `th.TermURL undefined`).

- [ ] **Step 4: Config.** In `theme/config.go`:

Add to `Routes`, after `Lists`:

~~~go
	Taxonomy  map[string]string `yaml:"taxonomy"`  // taxonomy field -> its term page, e.g. /tags/{term}/
~~~

Change `Field.Type`'s comment to `// text, longtext or taxonomy`. Replace `var fieldTypes = …` with:

~~~go
// fieldTypes are the field types, in the order error messages list them.
var fieldTypes = []string{"text", "longtext", "taxonomy"}
~~~

- [ ] **Step 5: Theme.** In `theme/theme.go` (add `"slices"` to its imports):

Add to `Theme`, after `Lists`:

~~~go
	Taxonomies   map[string]Pattern // taxonomy field -> its term page
~~~

In `checkFields`, replace the type check and the role check with:

~~~go
		if !slices.Contains(fieldTypes, f.Type) {
			return fmt.Errorf("theme.yml: field %q: type %q is not one of %s", name, f.Type, strings.Join(fieldTypes, ", "))
		}
		if f.Role != "" && !fieldRoles[f.Role] {
			return fmt.Errorf("theme.yml: field %q: role %q is not one of title, summary", name, f.Role)
		}
		if f.Role != "" && f.Type != "text" && f.Type != "longtext" {
			return fmt.Errorf("theme.yml: field %q: role %s needs type text or longtext", name, f.Role)
		}
~~~

At the end of `compileRoutes`, before `return nil`:

~~~go
	t.Taxonomies = map[string]Pattern{}
	for name, route := range r.Taxonomy {
		if f, ok := t.Config.Fields[name]; !ok || f.Type != "taxonomy" {
			return fmt.Errorf("theme.yml: routes.taxonomy: %q is not a field of type taxonomy", name)
		}
		p, err := ParsePattern(route, "term")
		if err != nil {
			return fmt.Errorf("theme.yml: routes.taxonomy.%s: %w", name, err)
		}
		if !p.HasVar() {
			return fmt.Errorf("theme.yml: routes.taxonomy.%s %q needs {term}", name, route)
		}
		t.Taxonomies[name] = p
	}
~~~

In `Load`, after the loop that appends list templates to `names`:

~~~go
	if len(t.Taxonomies) > 0 {
		names = append(names, "term")
	}
~~~

In `funcs`, replace the `"field"` entry and add two entries:

~~~go
		// field is the data for {{template "bl/chip" (field . "dek")}}.
		"field": func(p *Page, name string) FieldRef {
			ref := FieldRef{Page: p, Name: name, Label: t.label(name)}
			if p.Post != nil {
				ref.Value = p.Post.Field(name)
			}
			return ref
		},
		// terms is the data for {{template "bl/terms" (terms . "tags")}} and bl/term-picker.
		"terms":   t.termsRef,
		"termURL": t.TermURL,
~~~

Add at the end of the file:

~~~go
// label is what the editor calls a field: its label, or its name.
func (t *Theme) label(name string) string {
	if l := t.Config.Fields[name].Label; l != "" {
		return l
	}
	return name
}

func (t *Theme) termsRef(p *Page, taxonomy string) (TermsRef, error) {
	if t.Config.Fields[taxonomy].Type != "taxonomy" {
		return TermsRef{}, fmt.Errorf("%q is not a field of type taxonomy", taxonomy)
	}
	ref := TermsRef{Page: p, Taxonomy: taxonomy, Label: t.label(taxonomy)}
	if p.Post != nil {
		ref.Terms = p.Post.Terms(taxonomy)
	}
	return ref, nil
}

// TermURL is the path of a term's page, "" when its taxonomy has no route.
func (t *Theme) TermURL(term store.Term) string {
	p, ok := t.Taxonomies[term.Taxonomy]
	if !ok {
		return ""
	}
	return p.Expand(term.Slug)
}

// RenderTerms writes the bl/terms control for one taxonomy of p.Post, the
// way the terms API answers it.
func (t *Theme) RenderTerms(w io.Writer, p *Page, taxonomy string) error {
	ref, err := t.termsRef(p, taxonomy)
	if err != nil {
		return err
	}
	return t.pages["post"].ExecuteTemplate(w, "bl/terms", ref)
}
~~~

- [ ] **Step 6: Page data.** In `theme/page.go`, add to `Page` after `Posts`:

~~~go
	Term   *store.Term       // term pages: the term listed
~~~

and after `FieldRef`:

~~~go
// TermsRef is the data of the bl/terms and bl/term-picker controls: one
// taxonomy of the page's post.
type TermsRef struct {
	Page     *Page
	Taxonomy string
	Label    string
	Terms    []store.Term
}
~~~

- [ ] **Step 7: Controls.** Append to `theme/controls.html`:

~~~html
{{/* bl/terms shows a post's terms to everyone; for the admin it carries
data-bl-terms, which blogllermo.js replaces with the terms API's answer. */}}
{{define "bl/terms"}}<span class="terms"{{if .Page.Admin}} data-bl-terms="{{.Taxonomy}}"{{end}}>{{range $i, $t := .Terms}}{{if $i}}, {{end}}{{with termURL $t}}<a href="{{.}}" rel="tag">{{$t.Name}}</a>{{else}}{{$t.Name}}{{end}}{{end}}</span>{{end}}
{{define "bl/term-picker"}}{{if .Page.Admin}}
<div class="bl-term-picker" data-bl-term-picker="{{.Taxonomy}}">
	<ul class="bl-term-chips" data-bl-term-chips>{{range .Terms}}{{template "bl/term-chip" .Name}}{{end}}</ul>
	<input type="text" list="bl-terms-{{.Taxonomy}}" placeholder="+ {{.Label}}" aria-label="Add {{.Label}}" autocomplete="off" />
	<datalist id="bl-terms-{{.Taxonomy}}"></datalist>
	<template>{{template "bl/term-chip" ""}}</template>
</div>{{end}}{{end}}
{{define "bl/term-chip"}}<li class="bl-term-chip" data-bl-term="{{.}}"><span data-bl-term-name>{{.}}</span><button type="button" data-bl-term-remove aria-label="Remove {{.}}">×</button></li>{{end}}
~~~

- [ ] **Step 8: Run the tests**

Run: `go vet ./... && go test ./...`
Expected: `ok` for every package. `TestRenderEditorOnlyForAdmin` still passes: its post has no tags, so the visitor page has no tags line.

- [ ] **Step 9: Commit**

~~~bash
git add theme/ testdata/theme/
git commit -m "Theme taxonomies: routes.taxonomy, term.html, bl/terms and bl/term-picker

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>"
~~~

---

### Task 4: Term pages

A term's page lists the posts carrying it. It is a 404 when the term does not exist or no post the visitor may see carries it (a term on drafts only is the admin's).

**Files:**
- Modify: `web/server.go` (`site`, new `termPage`)
- Test: `web/terms_test.go` (new)

- [ ] **Step 1: Write the failing test.** Create `web/terms_test.go`:

~~~go
package web

import (
	"net/http"
	"strings"
	"testing"
)

func TestTermPages(t *testing.T) {
	ts, st := testServer(t)
	hello, _ := st.PostBySlug("hello")
	st.SetTerms(hello.ID, "tags", []string{"Go"})
	d, _ := st.CreateDraft("post", "title")
	st.SetTerms(d.ID, "tags", []string{"Go", "Secret plans"})
	anon := client(ts)
	res, body := get(t, anon, ts.URL+"/tags/go/")
	if res.StatusCode != 200 || !strings.Contains(body, "<h1>Tagged Go</h1>") || !strings.Contains(body, `<a href="/hello/">Hello</a>`) ||
		!strings.Contains(body, "<title>Go · Test blog</title>") || strings.Contains(body, "Untitled") {
		t.Fatalf("term page: %d\n%s", res.StatusCode, body)
	}
	for _, path := range []string{"/tags/secret-plans/", "/tags/nope/", "/tags/go"} {
		if res, _ := get(t, anon, ts.URL+path); res.StatusCode != http.StatusNotFound {
			t.Errorf("%s: %d", path, res.StatusCode)
		}
	}
	if _, body := get(t, anon, ts.URL+"/hello/"); !strings.Contains(body, `<a href="/tags/go/" rel="tag">Go</a>`) {
		t.Fatalf("post page lacks its tag:\n%s", body)
	}
	c := signIn(t, ts)
	if res, body := get(t, c, ts.URL+"/tags/secret-plans/"); res.StatusCode != 200 || !strings.Contains(body, "Untitled") {
		t.Fatalf("admin term page: %d\n%s", res.StatusCode, body)
	}
}
~~~

- [ ] **Step 2: Run it and see it fail**

Run: `go test ./web/ -run TestTermPages`
Expected: FAIL, `term page: 404`.

- [ ] **Step 3: Implement.** In `web/server.go` `site`, right after the `if l, ok := th.Lists[p]; ok {…}` block:

~~~go
	for taxonomy, pat := range th.Taxonomies {
		if slug, ok := pat.Match(p); ok && s.termPage(w, r, th, taxonomy, slug) {
			return
		}
	}
~~~

and add after `list`:

~~~go
// termPage lists the posts carrying a term. It reports false, having written
// nothing, when there is no such term or no post the visitor may see has it.
func (s *Server) termPage(w http.ResponseWriter, r *http.Request, th *theme.Theme, taxonomy, slug string) bool {
	term, err := s.Store.TermBySlug(taxonomy, slug)
	if errors.Is(err, store.ErrNotFound) {
		return false
	}
	if err != nil {
		s.fail(w, err)
		return true
	}
	pg := s.page(r, th)
	posts, err := s.Store.PostsWithTerm(term.ID, pg.Admin)
	if err != nil {
		s.fail(w, err)
		return true
	}
	if len(posts) == 0 {
		return false
	}
	for _, p := range posts {
		p.URL = th.PostURL(p)
	}
	pg.Term, pg.Posts = &term, posts
	s.render(w, th, http.StatusOK, "term", pg)
	return true
}
~~~

- [ ] **Step 4: Run the tests**

Run: `go vet ./... && go test ./...`
Expected: `ok` for every package.

- [ ] **Step 5: Commit**

~~~bash
git add web/server.go web/terms_test.go
git commit -m "Serve a page per term, listing the posts that carry it

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>"
~~~

---

### Task 5: The terms API

~~~
PUT /api/posts/{id}/terms/{taxonomy}   {names: [...]}  -> {html, terms: [{name, slug, url}], post}
GET /api/terms/{taxonomy}?q=                            -> {terms: [{name, slug, url, count}]}
~~~

`html` is the theme's `bl/terms` for the admin. Suggestions match the name (case-insensitively) or its folded form (accents dropped), count drafts, put the most used first and stop at 10. At most 50 terms per post and taxonomy, 100 characters per name.

**Files:**
- Create: `web/terms.go`
- Modify: `web/server.go` (routes), `web/api.go` (`putField`)
- Test: `web/terms_test.go`

- [ ] **Step 1: Write the failing test.** Append to `web/terms_test.go` (and add `"encoding/json"` to its imports):

~~~go
func suggestions(out map[string]any) []string {
	var names []string
	for _, t := range out["terms"].([]any) {
		names = append(names, t.(map[string]any)["name"].(string))
	}
	return names
}

func TestTermsAPI(t *testing.T) {
	ts, st := testServer(t)
	anon := client(ts)
	if code, _ := send(t, anon, "PUT", ts.URL+"/api/posts/1/terms/tags", `{"names":["Go"]}`); code != http.StatusUnauthorized {
		t.Fatalf("anonymous PUT: %d", code)
	}
	if code, _ := send(t, anon, "GET", ts.URL+"/api/terms/tags?q=g", ""); code != http.StatusUnauthorized {
		t.Fatalf("anonymous GET: %d", code)
	}
	c := signIn(t, ts)
	code, out := send(t, c, "PUT", ts.URL+"/api/posts/1/terms/tags", `{"names":["Go","Bases de datos"," go "]}`)
	want := `<span class="terms" data-bl-terms="tags"><a href="/tags/go/" rel="tag">Go</a>, <a href="/tags/bases-de-datos/" rel="tag">Bases de datos</a></span>`
	if code != 200 || out["html"] != want || post(out)["url"] != "/hello/" {
		t.Fatalf("PUT: %d %v", code, out)
	}
	if terms := out["terms"].([]any); len(terms) != 2 || terms[1].(map[string]any)["url"] != "/tags/bases-de-datos/" {
		t.Fatalf("terms %v", out["terms"])
	}
	if p, _ := st.PostBySlug("hello"); len(p.Terms("tags")) != 2 {
		t.Fatalf("stored %v", p.Terms("tags"))
	}

	// Suggestions: the most used first; by name or folded name.
	d, _ := st.CreateDraft("post", "title")
	st.SetTerms(d.ID, "tags", []string{"Bases de datos"})
	if _, out := send(t, c, "GET", ts.URL+"/api/terms/tags?q=", ""); strings.Join(suggestions(out), "|") != "Bases de datos|Go" {
		t.Fatalf("all: %v", out)
	}
	if _, out := send(t, c, "GET", ts.URL+"/api/terms/tags?q=BAS%C3%89S", ""); strings.Join(suggestions(out), "|") != "Bases de datos" {
		t.Fatalf("folded: %v", out)
	}
	if _, out := send(t, c, "GET", ts.URL+"/api/terms/tags?q=zzz", ""); len(suggestions(out)) != 0 {
		t.Fatalf("no match: %v", out)
	}

	// What is refused.
	many, _ := json.Marshal(map[string]any{"names": strings.Split(strings.Repeat("x,", 51), ",")[:51]})
	long, _ := json.Marshal(map[string]any{"names": []string{strings.Repeat("a", 101)}})
	for _, tc := range []struct{ method, path, body string }{
		{"PUT", "/api/posts/1/terms/dek", `{"names":["x"]}`},
		{"PUT", "/api/posts/1/terms/nope", `{"names":["x"]}`},
		{"GET", "/api/terms/dek?q=x", ""},
		{"PUT", "/api/posts/1/fields/tags", `{"value":"x"}`},
		{"PUT", "/api/posts/1/terms/tags", string(many)},
		{"PUT", "/api/posts/1/terms/tags", string(long)},
	} {
		if code, _ := send(t, c, tc.method, ts.URL+tc.path, tc.body); code != http.StatusUnprocessableEntity {
			t.Errorf("%s %s: %d", tc.method, tc.path, code)
		}
	}
	if code, _ := send(t, c, "PUT", ts.URL+"/api/posts/99/terms/tags", `{"names":["x"]}`); code != http.StatusNotFound {
		t.Errorf("missing post: %d", code)
	}
}
~~~

- [ ] **Step 2: Run it and see it fail**

Run: `go test ./web/ -run TestTermsAPI`
Expected: FAIL; the PUT is answered by the site handler (405).

- [ ] **Step 3: Write `web/terms.go`**

~~~go
package web

import (
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/grillermo/blogllermo/store"
	"github.com/grillermo/blogllermo/theme"
)

const (
	maxTerms       = 50  // per post and taxonomy
	maxTermName    = 100 // characters
	maxSuggestions = 10
)

// editableTaxonomy reports whether name is a taxonomy field the admin may
// edit, answering 422 itself when it is not.
func editableTaxonomy(w http.ResponseWriter, th *theme.Theme, name string) bool {
	f, ok := th.Config.Fields[name]
	if !ok || f.Type != "taxonomy" || f.Hidden {
		unprocessable(w, fmt.Sprintf("%q is not a taxonomy you can edit", name))
		return false
	}
	return true
}

func termsJSON(th *theme.Theme, terms []store.Term) []map[string]any {
	out := make([]map[string]any, 0, len(terms))
	for _, t := range terms {
		out = append(out, map[string]any{"name": t.Name, "slug": t.Slug, "url": th.TermURL(t)})
	}
	return out
}

// putTerms sets a post's terms of one taxonomy:
// {"names": [...]} -> {"html", "terms", "post"}, html being the theme's bl/terms.
func (s *Server) putTerms(w http.ResponseWriter, r *http.Request) {
	th, ok := s.theme(w)
	if !ok {
		return
	}
	taxonomy := r.PathValue("taxonomy")
	if !editableTaxonomy(w, th, taxonomy) {
		return
	}
	var in struct {
		Names []string `json:"names"`
	}
	if err := readJSON(r, &in); err != nil {
		badRequest(w)
		return
	}
	if len(in.Names) > maxTerms {
		unprocessable(w, fmt.Sprintf("At most %d %s per post.", maxTerms, taxonomy))
		return
	}
	for _, n := range in.Names {
		if utf8.RuneCountInString(store.TermName(n)) > maxTermName {
			unprocessable(w, fmt.Sprintf("Keep each of the %s under %d characters.", taxonomy, maxTermName))
			return
		}
	}
	p, err := s.Store.SetTerms(pathID(r), taxonomy, in.Names)
	if errors.Is(err, store.ErrNotFound) {
		gone(w, "post")
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	pg := s.page(r, th)
	pg.Post = p
	var b strings.Builder
	if err := th.RenderTerms(&b, pg, taxonomy); err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"html": b.String(), "terms": termsJSON(th, p.Terms(taxonomy)), "post": postJSON(th, p)})
}

// findTerms suggests terms for the picker: ?q= -> {"terms": [{name, slug, url, count}]}.
func (s *Server) findTerms(w http.ResponseWriter, r *http.Request) {
	th, ok := s.theme(w)
	if !ok {
		return
	}
	taxonomy := r.PathValue("taxonomy")
	if !editableTaxonomy(w, th, taxonomy) {
		return
	}
	all, err := s.Store.AllTerms(taxonomy, true)
	if err != nil {
		s.fail(w, err)
		return
	}
	q := strings.ToLower(store.TermName(r.URL.Query().Get("q")))
	fq := store.Fold(q)
	var hits []store.Term
	for _, t := range all {
		if q == "" || strings.Contains(strings.ToLower(t.Name), q) || fq != "" && strings.Contains(store.Fold(t.Name), fq) {
			hits = append(hits, t)
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].Count > hits[j].Count })
	if len(hits) > maxSuggestions {
		hits = hits[:maxSuggestions]
	}
	out := termsJSON(th, hits)
	for i := range out {
		out[i]["count"] = hits[i].Count
	}
	writeJSON(w, http.StatusOK, map[string]any{"terms": out})
}
~~~

- [ ] **Step 4: Routes and the field endpoint.** In `web/server.go` `Handler`, after the `PUT /api/posts/{id}/fields/{name}` line:

~~~go
	mux.HandleFunc("PUT /api/posts/{id}/terms/{taxonomy}", s.adminOnly(s.putTerms))
	mux.HandleFunc("GET /api/terms/{taxonomy}", s.adminOnly(s.findTerms))
~~~

In `web/api.go` `putField`, right after the `if !ok || f.Hidden {…}` block:

~~~go
	if f.Type == "taxonomy" {
		unprocessable(w, fmt.Sprintf("%q is a taxonomy: save it through /api/posts/{id}/terms/%s", name, name))
		return
	}
~~~

- [ ] **Step 5: Run the tests**

Run: `go vet ./... && go test ./...`
Expected: `ok` for every package.

- [ ] **Step 6: Commit**

~~~bash
git add web/
git commit -m "Terms API: set a post's terms, suggest existing ones

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>"
~~~

---

## Done when

- [ ] `go vet ./... && go test ./...` passes on branch `phase2` with Tasks 1–5 committed.
- [ ] A visitor's post page shows `Tags: <span class="terms">…</span>` only when the post has tags, and still carries no `data-bl-` or `bl-` markup (`TestVisitorPages`, `TestTermsControls`).
- [ ] `/tags/<slug>/` lists the posts; unknown or draft-only terms are a 404 for visitors (`TestTermPages`).

## Interfaces this part provides (used by parts 02 and 03)

- `store.Term{ID, Taxonomy, Slug, Name, Count}`; `(*Post).Terms(taxonomy) []Term`; `Post.TermsBy`; `store.Fold`, `store.TermName`; `(*Store).SetTerms`, `AllTerms`, `TermBySlug`, `PostsWithTerm`.
- theme.yml: field type `taxonomy`; `routes.taxonomy: {<field>: /path/{term}/}`; template `term.html` gets `.Term` and `.Posts`. `fieldTypes` is an ordered slice (part 02 appends `image`).
- Template functions `terms . "<taxonomy>"` (a `TermsRef{Page, Taxonomy, Label, Terms}`) and `termURL <term>`; controls `bl/terms` (everyone; `data-bl-terms` for the admin), `bl/term-picker` and `bl/term-chip` (admin only). `Theme.label(name)` for control labels.
- DOM contract for part 02's JS: `[data-bl-term-picker=<taxonomy>]` holding `[data-bl-term-chips]` (chips `li[data-bl-term=<name>]` with `[data-bl-term-name]` and `[data-bl-term-remove]`), one `input`, one `datalist`, one `template` holding an empty chip; `[data-bl-terms=<taxonomy>]` wherever terms are shown.
- API: `PUT /api/posts/{id}/terms/{taxonomy}` → `{html, terms, post}`; `GET /api/terms/{taxonomy}?q=` → `{terms}`.
