package store

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func open(t *testing.T) *Store {
	t.Helper()
	st, err := Open(filepath.Join(t.TempDir(), "t.db"), time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func hello(t *testing.T, st *Store) *Post {
	t.Helper()
	p, err := st.SavePost(&Post{Slug: "hello", PublishedAt: time.Date(2026, 12, 10, 18, 0, 0, 0, time.UTC), Fields: map[string]string{"title": "Hello", "dek": "Dek"}},
		[]string{"<p>First.</p>", "<h2 id=\"two\">Two</h2>"})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func revisions(t *testing.T, st *Store) []string {
	t.Helper()
	rows, err := st.db.Query("SELECT target FROM revisions ORDER BY id")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		rows.Scan(&s)
		out = append(out, s)
	}
	return out
}

func TestOpenMigratesOnceAndReopens(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.db")
	for range 2 {
		st, err := Open(path, time.UTC)
		if err != nil {
			t.Fatal(err)
		}
		var v int
		st.db.QueryRow("PRAGMA user_version").Scan(&v)
		if v != len(migrations) {
			t.Fatalf("user_version %d, want %d", v, len(migrations))
		}
		st.Close()
	}
}

func TestOpenRefusesLegacySchema(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.db")
	db, _ := sql.Open("sqlite", "file:"+path)
	if _, err := db.Exec("CREATE TABLE posts (id INTEGER PRIMARY KEY, slug TEXT, title TEXT)"); err != nil {
		t.Fatal(err)
	}
	db.Close()
	if _, err := Open(path, time.UTC); !errors.Is(err, ErrLegacy) {
		t.Fatalf("got %v, want ErrLegacy", err)
	}
}

func TestSavePostAndRead(t *testing.T) {
	st := open(t)
	hello(t, st)
	p, err := st.PostBySlug("hello")
	if err != nil {
		t.Fatal(err)
	}
	if p.Field("title") != "Hello" || p.Field("dek") != "Dek" || p.Kind != "post" || p.Draft || p.ReadingMin != 1 {
		t.Fatalf("got %+v", p)
	}
	if !p.PublishedAt.Equal(time.Date(2026, 12, 10, 18, 0, 0, 0, time.UTC)) {
		t.Fatalf("published %v", p.PublishedAt)
	}
	bl, _ := st.Blocks(p.ID)
	if len(bl) != 2 || bl[1].HTML != "<h2 id=\"two\">Two</h2>" {
		t.Fatalf("blocks %+v", bl)
	}
	if _, err := st.PostBySlug("nope"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing post: %v", err)
	}
}

func TestTimesComeBackInTheThemeZone(t *testing.T) {
	mx, _ := time.LoadLocation("America/Mexico_City")
	st, err := Open(filepath.Join(t.TempDir(), "t.db"), mx)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	p := hello(t, st)
	if got := p.PublishedAt.Format(time.RFC3339); got != "2026-12-10T12:00:00-06:00" {
		t.Fatalf("got %s", got)
	}
}

func TestDraftLifecycle(t *testing.T) {
	st := open(t)
	hello(t, st)
	a, _ := st.CreateDraft("post", "title")
	b, _ := st.CreateDraft("post", "title")
	if a.Slug != "untitled" || b.Slug != "untitled-2" || !a.Draft || a.Field("title") != DraftTitle {
		t.Fatalf("drafts %+v %+v", a, b)
	}
	if p, _ := st.SetField(b.ID, "title", "Hello", true); p.Slug != "hello-2" {
		t.Fatalf("title clashing with a published post: %q", p.Slug)
	}
	if p, _ := st.SetField(a.ID, "title", "API", true); p.Slug != "api-2" {
		t.Fatalf("reserved slug: %q", p.Slug)
	}
	if p, _ := st.SetField(a.ID, "dek", "Summary", false); p.Slug != "api-2" || p.Field("dek") != "Summary" {
		t.Fatalf("non-title field moved the slug: %+v", p)
	}
	if posts, _ := st.Posts("post", false); len(posts) != 1 {
		t.Fatalf("visitors see %d posts", len(posts))
	}
	if posts, _ := st.Posts("post", true); len(posts) != 3 || !posts[0].Draft {
		t.Fatalf("admin list: %d, drafts first", len(posts))
	}
	p, err := st.Publish(a.ID)
	if err != nil || p.Draft {
		t.Fatalf("publish: %v %+v", err, p)
	}
	if p, _ := st.SetField(a.ID, "title", "Renamed", true); p.Slug != "api-2" {
		t.Fatalf("slug moved after publishing: %q", p.Slug)
	}
	if _, err := st.Publish(a.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second publish: %v", err)
	}
	want := []string{"field:title", "field:title", "field:dek", "publish", "field:title"}
	if got := revisions(t, st); !slices.Equal(got, want) {
		t.Fatalf("revisions %v, want %v", got, want)
	}
}

func TestBlockEdits(t *testing.T) {
	st := open(t)
	p := hello(t, st)
	bl, _ := st.Blocks(p.ID)
	out, err := st.ReplaceBlock(bl[0].ID, []string{"<p>A</p>", "<p>B</p>"})
	if err != nil || len(out) != 2 {
		t.Fatalf("split: %v %+v", err, out)
	}
	all, _ := st.Blocks(p.ID)
	if len(all) != 3 || all[1].HTML != "<p>B</p>" || all[2].HTML != "<h2 id=\"two\">Two</h2>" {
		t.Fatalf("after split: %+v", all)
	}
	if out, _ := st.ReplaceBlock(all[1].ID, nil); len(out) != 0 {
		t.Fatal("delete returned blocks")
	}
	md, err := st.AppendMarkdown(p.ID, "**x**", "<p><strong>x</strong></p>")
	if err != nil || md.Position != 2 {
		t.Fatalf("append: %v %+v", err, md)
	}
	if out, _ := st.ReplaceMarkdown(md.ID, "*y*", "<p><em>y</em></p>"); len(out) != 1 || *out[0].Markdown != "*y*" {
		t.Fatalf("replace markdown: %+v", out)
	}
	if out, _ := st.ReplaceMarkdown(md.ID, "", ""); len(out) != 0 {
		t.Fatal("empty markdown did not delete")
	}
	if _, err := st.Block(md.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("block still there: %v", err)
	}
	if _, err := st.AppendMarkdown(999, "x", "<p>x</p>"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("append to a missing post: %v", err)
	}
	if got := revisions(t, st); len(got) != 5 {
		t.Fatalf("revisions %v", got)
	}
}

func TestSlugify(t *testing.T) {
	for in, want := range map[string]string{
		"Cómo revisamos PRs de agentes!": "como-revisamos-prs-de-agentes",
		"  Specs -- before   code ":      "specs-before-code",
		"¿?":                             "untitled",
	} {
		if got := Slugify(in); got != want {
			t.Errorf("Slugify(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestIDsAreNeverReused(t *testing.T) {
	st := open(t)
	p := hello(t, st)
	bl, _ := st.Blocks(p.ID)
	last := bl[len(bl)-1].ID
	if _, err := st.ReplaceBlock(last, nil); err != nil {
		t.Fatal(err)
	}
	if nb, err := st.AppendMarkdown(p.ID, "x", "<p>x</p>"); err != nil || nb.ID <= last {
		t.Fatalf("block id reused: %v %d after %d", err, nb.ID, last)
	}
	if again := hello(t, st); again.ID <= p.ID {
		t.Fatalf("post id reused: %d after %d", again.ID, p.ID)
	}
	// A migration command may still carry old ids over.
	if _, err := st.db.Exec("INSERT INTO posts (id, slug, published_at, updated_at) VALUES (500, 'old', '', '')"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec("INSERT INTO blocks (id, post_id, position, html) VALUES (900, 500, 0, '<p>o</p>')"); err != nil {
		t.Fatal(err)
	}
}

func TestBadStoredTimeIsAnError(t *testing.T) {
	for _, col := range []string{"published_at", "updated_at"} {
		st := open(t)
		p := hello(t, st)
		if _, err := st.db.Exec("UPDATE posts SET "+col+" = 'yesterday' WHERE id = ?", p.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := st.PostByID(p.ID); err == nil {
			t.Errorf("%s: PostByID accepted a bad time", col)
		}
		if _, err := st.Posts("post", false); err == nil {
			t.Errorf("%s: Posts accepted a bad time", col)
		}
	}
}

func TestKindIsPostOrPage(t *testing.T) {
	st := open(t)
	if _, err := st.CreateDraft("page", "title"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateDraft("note", "title"); err == nil {
		t.Fatal("kind 'note' accepted")
	}
}

func TestWritesLockAtBegin(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.db")
	st, err := Open(path, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	tx, err := st.DB().Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	other, _ := sql.Open("sqlite", "file:"+path)
	defer other.Close()
	if _, err := other.Exec("BEGIN IMMEDIATE"); err == nil {
		t.Fatal("a second writer got the lock while a transaction was open")
	}
}

func TestConcurrentFirstOpen(t *testing.T) {
	for range 20 {
		path := filepath.Join(t.TempDir(), "t.db")
		var wg sync.WaitGroup
		for range 8 {
			wg.Go(func() {
				st, err := Open(path, time.UTC)
				if err != nil {
					t.Error(err)
					return
				}
				st.Close()
			})
		}
		wg.Wait()
		if t.Failed() {
			return
		}
	}
}

func TestOpenRefusesNewerSchema(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.db")
	st, err := Open(path, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec("PRAGMA user_version = 99"); err != nil {
		t.Fatal(err)
	}
	st.Close()
	if st, err := Open(path, time.UTC); err == nil {
		st.Close()
		t.Fatal("opened a schema newer than the code")
	}
}

func TestOpenPathWithURICharacters(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a#b%41 c?d", "t.db")
	st, err := Open(path, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	var mode string
	st.db.QueryRow("PRAGMA journal_mode").Scan(&mode)
	if mode != "wal" {
		t.Fatalf("pragmas lost: journal mode %q", mode)
	}
}

func TestWhitespaceMarkdown(t *testing.T) {
	st := open(t)
	p := hello(t, st)
	bl, _ := st.Blocks(p.ID)
	if _, err := st.AppendMarkdown(p.ID, " \n\t", ""); err == nil {
		t.Fatal("appended a blank block")
	}
	if out, err := st.ReplaceMarkdown(bl[0].ID, " \n\t", ""); err != nil || len(out) != 0 {
		t.Fatalf("blank source: %v %+v", err, out)
	}
	left, _ := st.Blocks(p.ID)
	if len(left) != 1 || left[0].ID != bl[1].ID || left[0].Position != 0 {
		t.Fatalf("after delete: %+v", left)
	}
}

func TestBlockEditRevisionAndReadingTime(t *testing.T) {
	st := open(t)
	p := hello(t, st)
	bl, _ := st.Blocks(p.ID)
	long := "<p>" + strings.Repeat("word ", 600) + "</p>"
	if _, err := st.ReplaceBlock(bl[0].ID, []string{long}); err != nil {
		t.Fatal(err)
	}
	var before, after string
	if err := st.db.QueryRow("SELECT before, after FROM revisions ORDER BY id DESC LIMIT 1").Scan(&before, &after); err != nil {
		t.Fatal(err)
	}
	if before != "<p>First.</p>" || after != long {
		t.Fatalf("revision %q -> %.20q", before, after)
	}
	if got, _ := st.PostByID(p.ID); got.ReadingMin != 2 {
		t.Fatalf("reading_min %d, want 2", got.ReadingMin)
	}
}

func TestSlugifyIgnoresCombiningMarks(t *testing.T) {
	if got := Slugify("Co\u0301mo an\u0303o"); got != "como-ano" {
		t.Fatalf("got %q", got)
	}
}
