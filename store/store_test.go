package store

import (
	"database/sql"
	"errors"
	"path/filepath"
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
	if got := revisions(t, st); len(got) != len(want) {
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
