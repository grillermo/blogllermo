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

// Saving the list a post already has changes nothing: no revision, same updated_at.
func TestSetTermsUnchanged(t *testing.T) {
	st := open(t)
	p := hello(t, st)
	st.SetTerms(p.ID, "tags", []string{"Go", "SQLite"})
	if _, err := st.db.Exec("UPDATE posts SET updated_at = '2026-12-01T00:00:00Z' WHERE id = ?", p.ID); err != nil {
		t.Fatal(err)
	}
	n := len(revisions(t, st))
	got, err := st.SetTerms(p.ID, "tags", []string{" Go", "SQLite "})
	if err != nil {
		t.Fatal(err)
	}
	if names := termNames(got.Terms("tags")); !slices.Equal(names, []string{"Go", "SQLite"}) {
		t.Fatalf("terms %v", names)
	}
	if r := revisions(t, st); len(r) != n {
		t.Fatalf("revisions %v", r)
	}
	var upd string
	st.db.QueryRow("SELECT updated_at FROM posts WHERE id = ?", p.ID).Scan(&upd)
	if upd != "2026-12-01T00:00:00Z" {
		t.Fatalf("updated_at %s", upd)
	}
	// Another order is a change.
	st.SetTerms(p.ID, "tags", []string{"SQLite", "Go"})
	if r := revisions(t, st); len(r) != n+1 {
		t.Fatalf("reorder: revisions %v", r)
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
