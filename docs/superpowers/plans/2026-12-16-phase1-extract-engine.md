# blogllermo phase 1: extract the engine from dev.grillermo.com — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use subagent-driven-development (recommended) or executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** dev.grillermo.com runs on a new Go library, blogllermo (~/c/blogllermo), with a theme folder in its own repo, and visitors get byte-identical pages.

**Architecture:** blogllermo is a Go module with packages `blocks` (HTML splitting, Markdown, TOC, reading time), `store` (SQLite with numbered migrations; posts with theme-defined fields as name/value rows), `theme` (theme.yml, templates, static files, validated at load), `web` (routes, pages, feed, sign-in, editing API), `assets` (blogllermo.js + bl-base.css served at /_bl/), and the root package's `Run`. dev_grillermo_com keeps only `main.go`, a one-off `migrate-to-blogllermo` command and its `theme/`.

**Tech Stack:** Go 1.27, html/template, modernc.org/sqlite, goldmark, golang.org/x/net/html, go.yaml.in/yaml/v3, vanilla JS.

**Spec:** `~/c/blogllermo/docs/superpowers/specs/2026-12-16-blogllermo-design.md` (phase 1 of 3). Phases 2 (categories, tags, uploads) and 3 (blog.grillermo.com) get their own plans.

---

## Before you start: what this plan settles that the spec left open

All of the code below was compiled and tested in a scratch copy on 2026-12-16 (including the byte comparison against the current dev binary). These choices came out of that:

1. **Helpers are plain template functions, controls are named templates.** Go templates cannot call `bl.Field`, so the theme API is: data via `.Post.Field "name"`, `.Post.URL`, `.Post.PublishedAt.Format "…"`, `.Blocks`, `.TOC`, `.Posts`; functions `asset`, `editable`, `postAttrs`, `field`, `placeholder`; controls `{{template "bl/head" .}}`, `bl/scripts`, `bl/new-post`, `bl/admin-menu`, `bl/chip`, `bl/publish`, `bl/composer`, overridable by defining the same name in `theme/templates/_*.html`.
2. **theme.yml gains** `site.timezone`, `site.feed_type` (atom|rss) and `editor: {css, js}` (the theme's admin-only files). Page templates set `<title>` etc. through `{{define "title"}}` blocks.
3. **Field types in phase 1 are `text` and `longtext`.** `image`, `date`, `taxonomy` arrive with phase 2/3 (validation names the supported ones).
4. **Redirects with `{slug}` only fire for a visible post.** The old app answered `/<anything>` with a 307 to `/<anything>/` (an accident of Go's ServeMux); now `/<post-slug>` gets a 301 and unknown paths a direct 404. Every page, the feed and every static file stay byte-identical.
5. **`go.work` lives in each blog repo, gitignored** (not in ~/c, where it would capture every Go project). While developing, dev's go.mod does not require blogllermo; the require is added once v0.1.0 is pushed (Task 15).
6. **The session cookie is renamed** `bl_session`; the admin signs in once more after the deploy.
7. **dev's `blog import` command (static pages → database) is dropped**: it was a one-off and lives in git history.
8. **Work on a branch in dev_grillermo_com.** It is a production service that git-sync deploys from `main`; nothing lands on `main` before Task 15.

## File structure

**~/c/blogllermo (new)**

| File | Responsibility |
|---|---|
| `go.mod`, `.gitignore`, `README.md` | module, ignores, how a blog uses the engine |
| `blogllermo.go` | `Site`, `Command`, `Run` (serve [-dev], blog commands), `DBPath`, .env loading |
| `blocks/blocks.go`, `blocks/markdown.go` | split HTML into blocks, parse edits, TOC entries, word count, reading time, Markdown |
| `store/store.go` | open, migrations (PRAGMA user_version), legacy detection, revisions |
| `store/posts.go` | `Post` (fields map), queries |
| `store/blocks.go` | `Block`, block edits, reading-time upkeep |
| `store/edit.go` | fields, drafts, publish, `SavePost`, slugs |
| `theme/config.go`, `theme/pattern.go` | theme.yml schema; URL patterns with {slug} |
| `theme/theme.go`, `theme/page.go`, `theme/controls.html` | load + validate a theme, template functions, page data, default editor controls |
| `web/server.go`, `web/signin.go`, `web/api.go`, `web/auth.go` | routes and pages; sign-in; editing API; session cookie |
| `assets/assets.go`, `assets/blogllermo.js`, `assets/bl-base.css` | the editor, served at /_bl/ |
| `testdata/theme/…` | the theme the engine's tests use |

**~/c/dev_grillermo_com (changed)**

| File | Change |
|---|---|
| `main.go` | replaced: embeds `theme/`, calls `blogllermo.Run` |
| `migrate.go`, `migrate_test.go` | new: one-off conversion of the old database |
| `theme_test.go` | new: the theme loads; visitors get no editor markup |
| `theme/theme.yml`, `theme/templates/*` | from `templates/`, rewritten against the theme API |
| `theme/static/*` | from `static/`; `edit.js`/`edit.css` replaced by `admin.js`/`admin.css` |
| `scripts/compare-render.sh` | new: byte comparison old vs new |
| `server.go store.go auth.go blocks.go markdown.go importer.go *_test.go` | deleted (now in blogllermo) |
| `.gitignore`, `README.md`, `.env.example`, `go.mod`, `go.sum` | updated |

---

## Part A — ~/c/blogllermo

### Task 1: Module skeleton

**Files:** Create: `~/c/blogllermo/go.mod`, `~/c/blogllermo/.gitignore`

- [ ] **Step 1: Create the module**

```bash
cd ~/c/blogllermo
go mod init github.com/grillermo/blogllermo
go mod edit -go=1.27.0
go get github.com/yuin/goldmark@v1.8.8 golang.org/x/net@v0.65.0 modernc.org/sqlite@v1.64.0 go.yaml.in/yaml/v3@v3.0.6
printf '/data/\n*.db\n*.db-*\n' > .gitignore
```

Expected: `go.mod` exists with those four requirements (the `go get` prints the indirect ones it adds).

- [ ] **Step 2: Commit**

```bash
cd ~/c/blogllermo
git add go.mod go.sum .gitignore
git commit -m "Start the blogllermo module

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>"
```

### Task 2: blocks package

Moved from dev_grillermo_com's `blocks.go` and `markdown.go` with exported names (`Split`, `ParseEdit`, `WithAttr`, `TOC`, `Text`, `WordCount`, `ReadingMinutes`, `Markdown`).

**Files:** Create: `~/c/blogllermo/blocks/blocks.go`, `~/c/blogllermo/blocks/markdown.go`; Test: `~/c/blogllermo/blocks/blocks_test.go`

- [ ] **Step 1: Write the tests**

`~/c/blogllermo/blocks/blocks_test.go`:

```go
package blocks

import (
	"reflect"
	"strings"
	"testing"
)

func TestSplitKeepsSourceText(t *testing.T) {
	src := "<p class=\"lede\">It's <em>cheap</em>.</p>\n\n<h2 id=\"a\"><span class=\"num\">00</span>A</h2>\n<hr>\n<ol>\n\t<li>one<br>two</li>\n</ol>"
	got, err := Split(src)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"<p class=\"lede\">It's <em>cheap</em>.</p>", "<h2 id=\"a\"><span class=\"num\">00</span>A</h2>", "<hr>", "<ol>\n\t<li>one<br>two</li>\n</ol>"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q", got)
	}
}

func TestParseEdit(t *testing.T) {
	cases := []struct {
		in   string
		want []string
		bad  bool
	}{
		{in: "  ", want: nil},
		{in: "Plain text", want: []string{"<p>Plain text</p>"}},
		{in: "<em>Hi</em> there\n\nSecond", want: []string{"<p><em>Hi</em> there</p>", "<p>Second</p>"}},
		{in: "<p>a</p><p>b</p>", want: []string{"<p>a</p>", "<p>b</p>"}},
		{in: "<p>unclosed <em>x</p>", bad: true},
		{in: "<p>a</p> stray", bad: true},
	}
	for _, c := range cases {
		got, err := ParseEdit(c.in)
		if c.bad {
			if err == nil {
				t.Errorf("%q: want an error, got %q", c.in, got)
			}
			continue
		}
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q: got %q, %v", c.in, got, err)
		}
	}
}

func TestTOC(t *testing.T) {
	e, ok := TOC("<h2 id=\"x\"><span class=\"num\">07</span>Trunk-based development</h2>")
	if !ok || e.ID != "x" || e.Label != "07 · Trunk-based development" {
		t.Fatalf("got %+v %v", e, ok)
	}
	if _, ok := TOC("<h2>No id</h2>"); ok {
		t.Fatal("a heading without id is not in the TOC")
	}
}

func TestWithAttr(t *testing.T) {
	if got := WithAttr("<p class=\"a\">x</p>", "data-bl-block=\"3\""); got != "<p data-bl-block=\"3\" class=\"a\">x</p>" {
		t.Fatal(got)
	}
	if got := WithAttr("<hr>", "data-bl-block=\"3\""); got != "<hr data-bl-block=\"3\">" {
		t.Fatal(got)
	}
}

func TestMarkdown(t *testing.T) {
	got, err := Markdown("## Why it matters\n\nAgents write **fast**.")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"<h2 id=\"why-it-matters\">", "<strong>fast</strong>"} {
		if !strings.Contains(got, want) {
			t.Fatalf("%q lacks %q", got, want)
		}
	}
}

func TestReadingMinutes(t *testing.T) {
	if ReadingMinutes(0) != 1 || ReadingMinutes(500) != 2 || ReadingMinutes(624) != 2 || ReadingMinutes(625) != 3 {
		t.Fatal("reading minutes changed")
	}
}
```

- [ ] **Step 2: Run them to see them fail**

Run: `cd ~/c/blogllermo && go test ./blocks/`
Expected: FAIL — `undefined: Split` (and the other functions).

- [ ] **Step 3: Write the package**

`~/c/blogllermo/blocks/blocks.go`:

```go
// Package blocks splits post HTML into editable top-level elements, renders
// Markdown, builds the table of contents and counts reading time.
package blocks

import (
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"strings"

	"golang.org/x/net/html"
)

var voidTags = map[string]bool{
	"area": true, "base": true, "br": true, "col": true, "embed": true, "hr": true, "img": true,
	"input": true, "link": true, "meta": true, "source": true, "track": true, "wbr": true,
}

// Split cuts an HTML fragment into its top-level elements, keeping each
// one's source text exactly as written (no re-serialisation).
func Split(src string) ([]string, error) {
	z := html.NewTokenizer(strings.NewReader(src))
	var out []string
	var cur strings.Builder
	var stack []string
	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			if errors.Is(z.Err(), io.EOF) {
				break
			}
			return nil, z.Err()
		}
		raw := string(z.Raw())
		switch tt {
		case html.StartTagToken:
			name, _ := z.TagName()
			if len(stack) == 0 {
				cur.Reset()
			}
			cur.WriteString(raw)
			if voidTags[string(name)] {
				if len(stack) == 0 {
					out = append(out, cur.String())
				}
				continue
			}
			stack = append(stack, string(name))
		case html.SelfClosingTagToken:
			if len(stack) == 0 {
				out = append(out, raw)
				continue
			}
			cur.WriteString(raw)
		case html.EndTagToken:
			name, _ := z.TagName()
			if voidTags[string(name)] {
				continue
			}
			if len(stack) == 0 {
				return nil, fmt.Errorf("closing tag %s has no opening tag", raw)
			}
			if top := stack[len(stack)-1]; top != string(name) {
				return nil, fmt.Errorf("<%s> is closed by %s", top, raw)
			}
			stack = stack[:len(stack)-1]
			cur.WriteString(raw)
			if len(stack) == 0 {
				out = append(out, cur.String())
			}
		case html.TextToken:
			if len(stack) == 0 {
				if strings.TrimSpace(raw) != "" {
					return nil, fmt.Errorf("text %q is outside any element; wrap it in <p>…</p>", strings.TrimSpace(raw))
				}
				continue
			}
			cur.WriteString(raw)
		default: // comments, doctype
			if len(stack) > 0 {
				cur.WriteString(raw)
			}
		}
	}
	if len(stack) > 0 {
		return nil, fmt.Errorf("<%s> is never closed", stack[len(stack)-1])
	}
	return out, nil
}

var inlineStart = regexp.MustCompile(`^<(a|abbr|b|br|code|em|i|img|kbd|mark|q|s|small|span|strong|sub|sup|time|u)[\s>/]`)

var blankLine = regexp.MustCompile(`\n\s*\n`)

// ParseEdit turns what was typed into the editor into blocks. Plain text, or
// text starting with an inline tag, becomes a paragraph; a blank line splits
// plain text into several paragraphs.
func ParseEdit(src string) ([]string, error) {
	src = strings.TrimSpace(src)
	if src == "" {
		return nil, nil
	}
	if !strings.HasPrefix(src, "<") || inlineStart.MatchString(src) {
		var paras []string
		for _, p := range blankLine.Split(src, -1) {
			if p = strings.TrimSpace(p); p != "" {
				paras = append(paras, "<p>"+p+"</p>")
			}
		}
		src = strings.Join(paras, "\n")
	}
	return Split(src)
}

// WithAttr adds attr to the opening tag of a block: "<p class=x>" -> "<p data-bl-block=\"7\" class=x>".
func WithAttr(block, attr string) string {
	i := strings.IndexAny(block, " \t\n/>")
	if !strings.HasPrefix(block, "<") || i < 0 {
		return block
	}
	return block[:i] + " " + attr + block[i:]
}

// TocEntry is one line of a post's table of contents, from an <h2 id>.
type TocEntry struct{ ID, Label string }

// TOC returns the contents entry for a block that is an <h2> with an id. A
// <span class="num"> inside the heading becomes a prefix: "07 · Title".
func TOC(block string) (TocEntry, bool) {
	if !strings.HasPrefix(block, "<h2") {
		return TocEntry{}, false
	}
	z := html.NewTokenizer(strings.NewReader(block))
	var e TocEntry
	var num, title strings.Builder
	inNum := 0
	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			break
		}
		t := z.Token()
		switch tt {
		case html.StartTagToken:
			if t.Data == "h2" {
				for _, a := range t.Attr {
					if a.Key == "id" {
						e.ID = a.Val
					}
				}
			}
			if inNum > 0 {
				inNum++
			} else if t.Data == "span" {
				for _, a := range t.Attr {
					if a.Key == "class" && strings.Contains(" "+a.Val+" ", " num ") {
						inNum = 1
					}
				}
			}
		case html.EndTagToken:
			if inNum > 0 {
				inNum--
			}
		case html.TextToken:
			if inNum > 0 {
				num.WriteString(t.Data)
			} else {
				title.WriteString(t.Data)
			}
		}
	}
	if e.ID == "" {
		return e, false
	}
	e.Label = strings.TrimSpace(title.String())
	if n := strings.TrimSpace(num.String()); n != "" {
		e.Label = n + " · " + e.Label
	}
	return e, true
}

// Text returns the text of an HTML fragment, words separated by spaces.
func Text(fragment string) string {
	z := html.NewTokenizer(strings.NewReader(fragment))
	var b strings.Builder
	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			return b.String()
		}
		if tt == html.TextToken {
			b.Write(z.Text())
			b.WriteByte(' ')
		}
	}
}

func WordCount(fragment string) int { return len(strings.Fields(Text(fragment))) }

// wordsPerMinute is calibrated so dev.grillermo's posts keep the reading times they were published with.
const wordsPerMinute = 250

func ReadingMinutes(words int) int {
	return max(1, int(math.Round(float64(words)/wordsPerMinute)))
}
```

`~/c/blogllermo/blocks/markdown.go`:

```go
package blocks

import (
	"bytes"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer/html"
)

// md renders blocks written in Markdown: GitHub-flavoured (tables, strikethrough,
// autolinks, task lists), with ids on headings so h2s land in the contents list.
// Raw HTML is let through because only the signed-in admin writes posts.
var md = goldmark.New(
	goldmark.WithExtensions(extension.GFM),
	goldmark.WithParserOptions(parser.WithAutoHeadingID()),
	goldmark.WithRendererOptions(html.WithUnsafe()),
)

// Markdown renders src to HTML.
func Markdown(src string) (string, error) {
	var b bytes.Buffer
	if err := md.Convert([]byte(src), &b); err != nil {
		return "", err
	}
	return strings.TrimSpace(b.String()), nil
}
```

- [ ] **Step 4: Run the tests**

Run: `cd ~/c/blogllermo && go test ./blocks/`
Expected: `ok  github.com/grillermo/blogllermo/blocks`

- [ ] **Step 5: Commit**

```bash
cd ~/c/blogllermo
git add blocks
git commit -m "Add blocks: HTML blocks, Markdown, contents and reading time

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>"
```

### Task 3: store package

The engine's SQLite store: bookkeeping columns on `posts`, theme fields as name/value rows in `fields`, `blocks` and `revisions` as in dev. Times are stored as RFC 3339 UTC and come back in the theme's time zone. A database with dev's old `posts` table and no `user_version` is refused with `ErrLegacy`.

**Files:** Create: `~/c/blogllermo/store/store.go`, `posts.go`, `blocks.go`, `edit.go`; Test: `~/c/blogllermo/store/store_test.go`

- [ ] **Step 1: Write the tests**

`~/c/blogllermo/store/store_test.go`:

```go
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
```

- [ ] **Step 2: Run them to see them fail**

Run: `cd ~/c/blogllermo && go test ./store/`
Expected: FAIL — `undefined: Open`, `undefined: Post`…

- [ ] **Step 3: Write the store**

`~/c/blogllermo/store/store.go`:

```go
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
```

`~/c/blogllermo/store/posts.go`:

```go
package store

import (
	"database/sql"
	"errors"
	"strings"
	"time"
)

// Post is one post or page. Fields holds the theme's fields by name.
type Post struct {
	ID          int64
	Kind        string // "post" or "page"
	Slug        string
	Draft       bool
	PublishedAt time.Time
	UpdatedAt   time.Time
	ReadingMin  int
	Fields      map[string]string
	URL         string // set by the web layer from the theme's routes
}

// Field returns the value of a theme field, "" when it is not set.
func (p *Post) Field(name string) string { return p.Fields[name] }

// DraftTitle is what a new post's title field holds until it gets a title.
const DraftTitle = "Untitled"

const postCols = "id, kind, slug, draft, published_at, updated_at, reading_min"

func (s *Store) scanPost(row interface{ Scan(...any) error }) (*Post, error) {
	p := &Post{Fields: map[string]string{}}
	var pub, upd string
	err := row.Scan(&p.ID, &p.Kind, &p.Slug, &p.Draft, &pub, &upd, &p.ReadingMin)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	p.PublishedAt = s.parseTime(pub)
	p.UpdatedAt = s.parseTime(upd)
	return p, nil
}

func (s *Store) loadFields(posts ...*Post) error {
	if len(posts) == 0 {
		return nil
	}
	byID := make(map[int64]*Post, len(posts))
	args := make([]any, 0, len(posts))
	marks := make([]string, 0, len(posts))
	for _, p := range posts {
		byID[p.ID] = p
		args = append(args, p.ID)
		marks = append(marks, "?")
	}
	rows, err := s.db.Query("SELECT post_id, name, value FROM fields WHERE post_id IN ("+strings.Join(marks, ",")+")", args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var name, value string
		if err := rows.Scan(&id, &name, &value); err != nil {
			return err
		}
		byID[id].Fields[name] = value
	}
	return rows.Err()
}

func (s *Store) onePost(query string, arg any) (*Post, error) {
	p, err := s.scanPost(s.db.QueryRow("SELECT "+postCols+" FROM posts WHERE "+query, arg))
	if err != nil {
		return nil, err
	}
	return p, s.loadFields(p)
}

func (s *Store) PostBySlug(slug string) (*Post, error) { return s.onePost("slug = ?", slug) }

func (s *Store) PostByID(id int64) (*Post, error) { return s.onePost("id = ?", id) }

// Posts lists the posts of one kind, newest first; with drafts, those come first.
func (s *Store) Posts(kind string, withDrafts bool) ([]*Post, error) {
	q := "SELECT " + postCols + " FROM posts WHERE kind = ?"
	if !withDrafts {
		q += " AND draft = 0"
	}
	rows, err := s.db.Query(q+" ORDER BY draft DESC, published_at DESC, id DESC", kind)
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
	return posts, s.loadFields(posts...)
}
```

`~/c/blogllermo/store/blocks.go`:

```go
package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/grillermo/blogllermo/blocks"
)

// Block is one top-level element of a post body (a Markdown block can render to several).
type Block struct {
	ID       int64
	PostID   int64
	Position int
	HTML     string  // what visitors get
	Markdown *string // the source, for blocks written in Markdown
}

const blockCols = "id, post_id, position, html, markdown"

func scanBlock(row interface{ Scan(...any) error }) (Block, error) {
	var b Block
	var src sql.NullString
	err := row.Scan(&b.ID, &b.PostID, &b.Position, &b.HTML, &src)
	if errors.Is(err, sql.ErrNoRows) {
		return b, ErrNotFound
	}
	if src.Valid {
		b.Markdown = &src.String
	}
	return b, err
}

func (s *Store) Blocks(postID int64) ([]Block, error) {
	rows, err := s.db.Query("SELECT "+blockCols+" FROM blocks WHERE post_id = ? ORDER BY position", postID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Block
	for rows.Next() {
		b, err := scanBlock(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (s *Store) Block(id int64) (Block, error) {
	return scanBlock(s.db.QueryRow("SELECT "+blockCols+" FROM blocks WHERE id = ?", id))
}

// ReplaceBlock swaps one block for zero or more new ones: an edit can delete a
// block (empty text) or split it in two (two paragraphs). It returns the new blocks.
func (s *Store) ReplaceBlock(id int64, htmls []string) ([]Block, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	old, err := scanBlock(tx.QueryRow("SELECT "+blockCols+" FROM blocks WHERE id = ?", id))
	if err != nil {
		return nil, err
	}

	var out []Block
	if shift := len(htmls) - 1; shift != 0 {
		if _, err := tx.Exec("UPDATE blocks SET position = position + ? WHERE post_id = ? AND position > ?", shift, old.PostID, old.Position); err != nil {
			return nil, err
		}
	}
	if len(htmls) == 0 {
		if _, err := tx.Exec("DELETE FROM blocks WHERE id = ?", id); err != nil {
			return nil, err
		}
	} else {
		if _, err := tx.Exec("UPDATE blocks SET html = ?, markdown = NULL WHERE id = ?", htmls[0], id); err != nil {
			return nil, err
		}
		out = append(out, Block{ID: id, PostID: old.PostID, Position: old.Position, HTML: htmls[0]})
		for i, h := range htmls[1:] {
			pos := old.Position + 1 + i
			res, err := tx.Exec("INSERT INTO blocks (post_id, position, html) VALUES (?, ?, ?)", old.PostID, pos, h)
			if err != nil {
				return nil, err
			}
			nid, _ := res.LastInsertId()
			out = append(out, Block{ID: nid, PostID: old.PostID, Position: pos, HTML: h})
		}
	}
	before := old.HTML
	if old.Markdown != nil {
		before = *old.Markdown
	}
	if err := addRevision(tx, old.PostID, fmt.Sprintf("block:%d", id), before, strings.Join(htmls, "\n")); err != nil {
		return nil, err
	}
	if err := touchPost(tx, old.PostID); err != nil {
		return nil, err
	}
	return out, tx.Commit()
}

// AppendMarkdown adds a block written in Markdown at the end of a post.
func (s *Store) AppendMarkdown(postID int64, src, html string) (Block, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return Block{}, err
	}
	defer tx.Rollback()
	var n int
	if err := tx.QueryRow("SELECT count(*) FROM posts WHERE id = ?", postID).Scan(&n); err != nil {
		return Block{}, err
	}
	if n == 0 {
		return Block{}, ErrNotFound
	}
	var pos int
	if err := tx.QueryRow("SELECT COALESCE(MAX(position) + 1, 0) FROM blocks WHERE post_id = ?", postID).Scan(&pos); err != nil {
		return Block{}, err
	}
	res, err := tx.Exec("INSERT INTO blocks (post_id, position, html, markdown) VALUES (?, ?, ?, ?)", postID, pos, html, src)
	if err != nil {
		return Block{}, err
	}
	id, _ := res.LastInsertId()
	if err := addRevision(tx, postID, fmt.Sprintf("block:%d", id), "", src); err != nil {
		return Block{}, err
	}
	if err := touchPost(tx, postID); err != nil {
		return Block{}, err
	}
	return Block{ID: id, PostID: postID, Position: pos, HTML: html, Markdown: &src}, tx.Commit()
}

// ReplaceMarkdown saves new source for a Markdown block; empty source deletes it.
func (s *Store) ReplaceMarkdown(id int64, src, html string) ([]Block, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	old, err := scanBlock(tx.QueryRow("SELECT "+blockCols+" FROM blocks WHERE id = ?", id))
	if err != nil {
		return nil, err
	}
	var out []Block
	if src == "" {
		if _, err := tx.Exec("DELETE FROM blocks WHERE id = ?", id); err != nil {
			return nil, err
		}
	} else {
		if _, err := tx.Exec("UPDATE blocks SET html = ?, markdown = ? WHERE id = ?", html, src, id); err != nil {
			return nil, err
		}
		out = append(out, Block{ID: id, PostID: old.PostID, Position: old.Position, HTML: html, Markdown: &src})
	}
	before := old.HTML
	if old.Markdown != nil {
		before = *old.Markdown
	}
	if err := addRevision(tx, old.PostID, fmt.Sprintf("block:%d", id), before, src); err != nil {
		return nil, err
	}
	if err := touchPost(tx, old.PostID); err != nil {
		return nil, err
	}
	return out, tx.Commit()
}

// touchPost bumps updated_at and recomputes the reading time.
func touchPost(tx *sql.Tx, postID int64) error {
	rows, err := tx.Query("SELECT html FROM blocks WHERE post_id = ?", postID)
	if err != nil {
		return err
	}
	words := 0
	for rows.Next() {
		var h string
		if err := rows.Scan(&h); err != nil {
			rows.Close()
			return err
		}
		words += blocks.WordCount(h)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	_, err = tx.Exec("UPDATE posts SET updated_at = ?, reading_min = ? WHERE id = ?", now(), blocks.ReadingMinutes(words), postID)
	return err
}
```

`~/c/blogllermo/store/edit.go`:

```go
package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/grillermo/blogllermo/blocks"
)

// SetField saves one theme field. When slugSource is true (the theme's title
// field) and the post is a draft, the slug follows the new value; once
// published a slug never changes, so links keep working.
func (s *Store) SetField(id int64, name, value string, slugSource bool) (*Post, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var draft bool
	var slug string
	err = tx.QueryRow("SELECT draft, slug FROM posts WHERE id = ?", id).Scan(&draft, &slug)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	var before string
	err = tx.QueryRow("SELECT value FROM fields WHERE post_id = ? AND name = ?", id, name).Scan(&before)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if slugSource && draft {
		if slug, err = uniqueSlug(tx, Slugify(value), id); err != nil {
			return nil, err
		}
	}
	if _, err := tx.Exec("INSERT INTO fields (post_id, name, value) VALUES (?, ?, ?) ON CONFLICT (post_id, name) DO UPDATE SET value = excluded.value", id, name, value); err != nil {
		return nil, err
	}
	if _, err := tx.Exec("UPDATE posts SET slug = ?, updated_at = ? WHERE id = ?", slug, now(), id); err != nil {
		return nil, err
	}
	if err := addRevision(tx, id, "field:"+name, before, value); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.PostByID(id)
}

// CreateDraft adds an empty, unpublished post whose titleField holds DraftTitle.
func (s *Store) CreateDraft(kind, titleField string) (*Post, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	slug, err := uniqueSlug(tx, Slugify(DraftTitle), 0)
	if err != nil {
		return nil, err
	}
	res, err := tx.Exec("INSERT INTO posts (kind, slug, draft, published_at, updated_at, reading_min) VALUES (?, ?, 1, ?, ?, 1)", kind, slug, now(), now())
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	if _, err := tx.Exec("INSERT INTO fields (post_id, name, value) VALUES (?, ?, ?)", id, titleField, DraftTitle); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.PostByID(id)
}

// Publish makes a draft public, dated now. A post that is not a draft is ErrNotFound.
func (s *Store) Publish(id int64) (*Post, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	res, err := tx.Exec("UPDATE posts SET draft = 0, published_at = ?, updated_at = ? WHERE id = ? AND draft = 1", now(), now(), id)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ErrNotFound
	}
	if err := addRevision(tx, id, "publish", "draft", now()); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.PostByID(id)
}

// SavePost inserts a post with its fields and HTML blocks, replacing any post
// with the same slug. Importers and tests use it. ReadingMin is computed when 0.
func (s *Store) SavePost(p *Post, htmls []string) (*Post, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := tx.Exec("DELETE FROM posts WHERE slug = ?", p.Slug); err != nil {
		return nil, err
	}
	kind := p.Kind
	if kind == "" {
		kind = "post"
	}
	reading := p.ReadingMin
	if reading == 0 {
		words := 0
		for _, h := range htmls {
			words += blocks.WordCount(h)
		}
		reading = blocks.ReadingMinutes(words)
	}
	updated := p.UpdatedAt
	if updated.IsZero() {
		updated = time.Now()
	}
	res, err := tx.Exec("INSERT INTO posts (kind, slug, draft, published_at, updated_at, reading_min) VALUES (?, ?, ?, ?, ?, ?)",
		kind, p.Slug, p.Draft, Stamp(p.PublishedAt), Stamp(updated), reading)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	for name, value := range p.Fields {
		if _, err := tx.Exec("INSERT INTO fields (post_id, name, value) VALUES (?, ?, ?)", id, name, value); err != nil {
			return nil, err
		}
	}
	for i, h := range htmls {
		if _, err := tx.Exec("INSERT INTO blocks (post_id, position, html) VALUES (?, ?, ?)", id, i, h); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.PostByID(id)
}

var slugFold = strings.NewReplacer(
	"á", "a", "à", "a", "ä", "a", "â", "a", "ã", "a", "é", "e", "è", "e", "ë", "e", "ê", "e",
	"í", "i", "ì", "i", "ï", "i", "î", "i", "ó", "o", "ò", "o", "ö", "o", "ô", "o", "õ", "o",
	"ú", "u", "ù", "u", "ü", "u", "û", "u", "ñ", "n", "ç", "c",
)

// Slugify turns a title into a URL path segment: "Cómo revisamos PRs" -> "como-revisamos-prs".
func Slugify(title string) string {
	var b strings.Builder
	dash := false
	for _, r := range slugFold.Replace(strings.ToLower(title)) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	s := strings.TrimRight(b.String(), "-")
	if len(s) > 80 {
		s = strings.TrimRight(s[:80], "-")
	}
	if s == "" {
		return "untitled"
	}
	return s
}

// reservedSlugs are paths the engine itself uses.
var reservedSlugs = map[string]bool{"api": true, "authz": true, "_bl": true, "uploads": true, "posts": true, "feed": true, "index": true}

// uniqueSlug returns base, or base-2, base-3... if another post (not selfID) has it.
func uniqueSlug(tx *sql.Tx, base string, selfID int64) (string, error) {
	for n := 1; ; n++ {
		cand := base
		if n > 1 {
			cand = fmt.Sprintf("%s-%d", base, n)
		}
		if reservedSlugs[cand] {
			continue
		}
		var id int64
		err := tx.QueryRow("SELECT id FROM posts WHERE slug = ?", cand).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) || err == nil && id == selfID {
			return cand, nil
		}
		if err != nil {
			return "", err
		}
	}
}
```

- [ ] **Step 4: Run the tests**

Run: `cd ~/c/blogllermo && go vet ./store/ && go test ./store/`
Expected: `ok  github.com/grillermo/blogllermo/store`

- [ ] **Step 5: Commit**

```bash
cd ~/c/blogllermo
git add store
git commit -m "Add store: posts with theme fields, blocks, revisions, migrations

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>"
```

### Task 4: Editor assets

`blogllermo.js` is dev's `edit.js` reworked for the theme contract: it finds `data-bl-*` attributes, addresses posts by id, uses `bl-*` classes, fires `bl:*` events instead of rebuilding dev's TOC or tab title itself, and adds "+ New" (`data-bl-new`). `bl-base.css` is dev's `edit.css` with every colour and font turned into a `--bl-*` variable (defaults at zero specificity, so the theme's `:root` wins).

**Files:** Create: `~/c/blogllermo/assets/assets.go`, `~/c/blogllermo/assets/blogllermo.js`, `~/c/blogllermo/assets/bl-base.css`

- [ ] **Step 1: Write the files**

`~/c/blogllermo/assets/assets.go`:

```go
// Package assets holds the editor files blogllermo serves at /_bl/ to the signed-in admin.
package assets

import "embed"

//go:embed blogllermo.js bl-base.css
var FS embed.FS
```

`~/c/blogllermo/assets/blogllermo.js`:

```js
// blogllermo editor, served only to the signed-in admin. It finds the parts of
// the page by their data-bl-* attributes and saves through /api. The theme
// draws everything and reacts to edits through bl:* events on document:
//   bl:block-saved, bl:block-added, bl:block-deleted  {id, html, post}
//   bl:field-saved     {name, value, post}
//   bl:post-published  {url, post}
//   bl:error           {message, target}
// where post is {id, slug, url, readingMin}.
(() => {
	const root = document.querySelector('[data-bl-post]');
	const postId = root ? root.dataset.blPost : null;
	let activeEl = null;
	let pending = Promise.resolve(); // the save in flight, so Publish can wait for it

	const emit = (name, detail) => document.dispatchEvent(new CustomEvent('bl:' + name, { detail }));

	const api = async (method, url, body) => {
		try {
			const res = await fetch(url, {
				method,
				headers: body === undefined ? {} : { 'Content-Type': 'application/json' },
				body: body === undefined ? undefined : JSON.stringify(body),
			});
			const isJSON = (res.headers.get('Content-Type') || '').includes('application/json');
			return { ok: res.ok, data: isJSON ? await res.json() : {} };
		} catch {
			return { ok: false, data: { error: 'Could not reach the server; your text is still here. Try again.' } };
		}
	};
	window.blogllermo = { api, postId };

	let toastEl = null, toastTimer = 0;
	const toast = (msg, isError = false) => {
		clearTimeout(toastTimer);
		if (!toastEl) {
			toastEl = document.createElement('div');
			toastEl.className = 'bl-toast';
			toastEl.setAttribute('role', 'status');
			document.body.append(toastEl);
		}
		toastEl.textContent = msg;
		toastEl.classList.toggle('bl-is-error', isError);
		toastEl.hidden = false;
		toastTimer = setTimeout(() => { toastEl.hidden = true; }, isError ? 4500 : 1600);
	};
	const fail = (message, target) => {
		toast(message, true);
		emit('error', { message, target });
	};

	// While a draft's title changes, its URL does too.
	const followPost = post => {
		if (post && post.url && post.url !== location.pathname) history.replaceState(null, '', post.url + location.hash);
	};

	const editableOf = node => node instanceof Element ? node.closest('[data-bl-block], [data-bl-field]') : null;

	// Caret position under the mouse, so the click lands where the user pointed.
	const caretRangeAt = (x, y) => {
		if (document.caretPositionFromPoint) {
			const pos = document.caretPositionFromPoint(x, y);
			if (!pos) return null;
			const r = document.createRange();
			r.setStart(pos.offsetNode, pos.offset);
			r.collapse(true);
			return r;
		}
		return document.caretRangeFromPoint ? document.caretRangeFromPoint(x, y) : null;
	};

	document.addEventListener('click', e => {
		if (e.button !== 0 || e.defaultPrevented) return;
		const el = editableOf(e.target);
		if (!el || el.hidden || el === activeEl || el.isContentEditable) return;
		if (e.target.closest('a, button, input, textarea, select, summary')) return;
		if (!getSelection()?.isCollapsed) return; // the user was selecting text, not clicking
		if (activeEl) activeEl.blur();
		if ('blMd' in el.dataset) editMarkdown(el.dataset.blBlock);
		else edit(el, caretRangeAt(e.clientX, e.clientY));
	});

	const insertBefore = (anchor, html) => {
		const tpl = document.createElement('template');
		tpl.innerHTML = html;
		anchor.before(tpl.content);
	};

	const autosize = ta => {
		ta.style.height = 'auto';
		ta.style.height = ta.scrollHeight + 'px';
	};

	const chipFor = field => document.querySelector('.bl-chip[data-bl-add="' + field + '"]');

	const hasContent = node =>
		node.textContent.trim() !== '' ||
		(node instanceof Element && Boolean(node.querySelector('img, svg, hr, video, audio, iframe')));

	// Enter inside a paragraph makes the browser nest <div>s or <p>s; turn them into sibling paragraphs.
	const splitParagraph = pClone => {
		const parts = [];
		let cur = document.createElement('p');
		for (const attr of pClone.attributes) cur.setAttribute(attr.name, attr.value);
		const flush = () => {
			if (hasContent(cur)) parts.push(cur.outerHTML);
			cur = document.createElement('p');
		};
		for (const child of [...pClone.childNodes]) {
			if (child instanceof Element && (child.tagName === 'DIV' || child.tagName === 'P')) {
				flush();
				const next = document.createElement('p');
				while (child.firstChild) next.append(child.firstChild);
				if (hasContent(next)) parts.push(next.outerHTML);
			} else {
				cur.append(child);
			}
		}
		flush();
		return parts.join('\n');
	};

	const serializeBlock = el => {
		const clone = el.cloneNode(true);
		clone.removeAttribute('data-bl-block');
		clone.removeAttribute('contenteditable');
		clone.removeAttribute('spellcheck');
		clone.classList.remove('bl-is-editing', 'bl-is-saving', 'bl-has-error');
		if (clone.getAttribute('class') === '') clone.removeAttribute('class');
		if (!hasContent(clone)) return '';
		if (clone.tagName === 'P' && clone.querySelector(':scope > div, :scope > p')) return splitParagraph(clone);
		return clone.outerHTML;
	};

	const placeCaretAtEnd = el => {
		const sel = getSelection();
		if (!sel) return;
		const range = document.createRange();
		range.selectNodeContents(el);
		range.collapse(false);
		sel.removeAllRanges();
		sel.addRange(range);
	};

	const setEditable = (el, plain) => {
		if (plain) {
			el.contentEditable = 'plaintext-only';
			if (el.contentEditable !== 'plaintext-only') el.contentEditable = 'true';
		} else {
			el.contentEditable = 'true';
		}
		el.spellcheck = true;
	};

	// HTML blocks and header fields: edit the live element in place.
	function edit(el, range) {
		activeEl = el;
		const isBlock = 'blBlock' in el.dataset;
		const field = el.dataset.blField;
		const blockId = isBlock ? Number(el.dataset.blBlock) : null;
		const url = isBlock ? '/api/blocks/' + blockId : '/api/posts/' + postId + '/fields/' + field;
		const originalInner = el.innerHTML;
		const originalValue = isBlock ? serializeBlock(el) : el.textContent;
		const wasPlaceholder = el.classList.contains('bl-placeholder');
		if (wasPlaceholder) {
			el.textContent = '';
			el.classList.remove('bl-placeholder');
		}

		setEditable(el, !isBlock);
		el.classList.add('bl-is-editing');
		el.focus({ preventScroll: true });
		if (range && el.contains(range.startContainer)) {
			const sel = getSelection();
			sel.removeAllRanges();
			sel.addRange(range);
		} else {
			placeCaretAtEnd(el);
		}

		let done = false, saving = false;

		const cleanup = () => {
			done = true;
			if (activeEl === el) activeEl = null;
			el.removeAttribute('contenteditable');
			el.removeAttribute('spellcheck');
			el.classList.remove('bl-is-editing', 'bl-is-saving', 'bl-has-error');
			el.removeEventListener('blur', onBlur);
			el.removeEventListener('keydown', onKeydown);
			el.removeEventListener('paste', onPaste);
			el.removeEventListener('click', onClick);
			// An emptied optional field goes back to its "+ add" chip.
			const chip = field && chipFor(field);
			if (chip && el.textContent.trim() === '') {
				el.hidden = true;
				chip.hidden = false;
			}
		};

		const finish = save => (pending = doFinish(save));
		const doFinish = async save => {
			if (done || saving) return;
			const nextValue = isBlock ? serializeBlock(el) : el.textContent;
			if (!save || (wasPlaceholder && nextValue.trim() === '')) {
				el.innerHTML = originalInner;
				if (wasPlaceholder) el.classList.add('bl-placeholder');
				cleanup();
				return;
			}
			if (nextValue === originalValue) {
				cleanup();
				return;
			}
			saving = true;
			el.classList.add('bl-is-saving');
			el.classList.remove('bl-has-error');
			const r = await api('PUT', url, isBlock ? { html: nextValue } : { value: nextValue });
			saving = false;
			el.classList.remove('bl-is-saving');
			if (!r.ok) {
				el.classList.add('bl-has-error');
				fail(r.data.error || 'Save failed.', el);
				return; // keep editing; blurring again retries
			}
			cleanup();
			if (isBlock) {
				const tpl = document.createElement('template');
				tpl.innerHTML = r.data.html;
				el.replaceWith(tpl.content); // zero, one or several blocks
				emit(r.data.html ? 'block-saved' : 'block-deleted', { id: blockId, html: r.data.html, post: r.data.post });
				toast(r.data.html ? 'Saved' : 'Deleted');
			} else {
				el.textContent = r.data.value;
				followPost(r.data.post);
				emit('field-saved', { name: field, value: r.data.value, post: r.data.post });
				toast('Saved');
			}
		};

		const onBlur = () => {
			if (!document.hasFocus()) return; // switched window or tab: keep editing
			finish(true);
		};

		const onKeydown = e => {
			if (e.key === 'Escape') {
				e.preventDefault();
				finish(false);
			} else if (e.key === 'Enter' && (e.metaKey || e.ctrlKey || !isBlock || /^H[1-6]$/.test(el.tagName))) {
				e.preventDefault();
				finish(true);
			} else if (e.key === 'Enter' && el.tagName === 'PRE') {
				e.preventDefault();
				document.execCommand('insertText', false, '\n');
			}
		};

		const onPaste = e => {
			e.preventDefault();
			let text = (e.clipboardData || window.clipboardData).getData('text/plain');
			if (!isBlock) text = text.replace(/\s+/g, ' ');
			document.execCommand('insertText', false, text);
		};

		const onClick = e => {
			if (e.target.closest('a')) e.preventDefault();
		};

		el.addEventListener('blur', onBlur);
		el.addEventListener('keydown', onKeydown);
		el.addEventListener('paste', onPaste);
		el.addEventListener('click', onClick);
	}

	// A Markdown block can be several elements on the page; they all swap for one
	// box holding the source, and back to the rendered HTML when you click outside.
	let opening = false;
	async function editMarkdown(id) {
		const parts = [...document.querySelectorAll('[data-bl-block="' + id + '"]')];
		if (!parts.length || opening) return;
		opening = true;
		const got = await api('GET', '/api/blocks/' + id);
		opening = false;
		if (!got.ok) {
			fail(got.data.error || 'Could not open that block.', parts[0]);
			return;
		}
		const source = got.data.markdown ?? got.data.html;
		const ta = document.createElement('textarea');
		ta.className = 'bl-md-editor';
		ta.value = source;
		ta.setAttribute('aria-label', 'Markdown');
		parts[0].before(ta);
		parts.forEach(p => { p.hidden = true; });
		autosize(ta);
		activeEl = ta;
		ta.focus({ preventScroll: true });
		ta.setSelectionRange(ta.value.length, ta.value.length);

		let done = false, saving = false;
		const cleanup = () => {
			done = true;
			if (activeEl === ta) activeEl = null;
			ta.remove();
		};
		const finish = save => (pending = doFinish(save));
		const doFinish = async save => {
			if (done || saving) return;
			if (!save || ta.value === source) {
				parts.forEach(p => { p.hidden = false; });
				cleanup();
				return;
			}
			saving = true;
			ta.classList.add('bl-is-saving');
			ta.classList.remove('bl-has-error');
			const r = await api('PUT', '/api/blocks/' + id, { markdown: ta.value });
			saving = false;
			ta.classList.remove('bl-is-saving');
			if (!r.ok) {
				ta.classList.add('bl-has-error');
				fail(r.data.error || 'Save failed.', ta);
				return; // keep editing; blurring again retries
			}
			insertBefore(ta, r.data.html); // nothing when the block was emptied (deleted)
			parts.forEach(p => p.remove());
			cleanup();
			emit(r.data.html ? 'block-saved' : 'block-deleted', { id: Number(id), html: r.data.html, post: r.data.post });
			toast(r.data.html ? 'Saved' : 'Deleted');
		};
		ta.addEventListener('input', () => autosize(ta));
		ta.addEventListener('blur', () => { if (document.hasFocus()) finish(true); });
		ta.addEventListener('keydown', e => {
			if (e.key === 'Escape') {
				e.preventDefault();
				finish(false);
			} else if (e.key === 'Enter' && (e.metaKey || e.ctrlKey)) {
				e.preventDefault();
				finish(true);
			}
		});
	}

	// The composer: Markdown in, new blocks out, appended before the composer.
	const composer = document.querySelector('[data-bl-composer]');
	if (composer && postId) {
		const ta = composer.querySelector('textarea');
		const submit = async () => {
			const markdown = ta.value;
			if (!markdown.trim() || composer.classList.contains('bl-is-saving')) return;
			composer.classList.add('bl-is-saving');
			const r = await api('POST', '/api/posts/' + postId + '/blocks', { markdown });
			composer.classList.remove('bl-is-saving');
			if (!r.ok) {
				fail(r.data.error || 'Could not add that.', composer);
				return;
			}
			insertBefore(composer, r.data.html);
			ta.value = '';
			ta.placeholder = ta.placeholder.replace('Start writing…', 'Add to the post…');
			autosize(ta);
			emit('block-added', { id: r.data.id, html: r.data.html, post: r.data.post });
			toast('Added');
		};
		composer.addEventListener('submit', e => { e.preventDefault(); submit(); });
		ta.addEventListener('input', () => autosize(ta));
		ta.addEventListener('keydown', e => {
			if (e.key === 'Enter' && (e.metaKey || e.ctrlKey)) {
				e.preventDefault();
				submit();
			}
		});
	}

	// "+ field" chips open their empty field for editing.
	document.addEventListener('click', e => {
		const chip = e.target.closest('.bl-chip[data-bl-add]');
		if (!chip) return;
		const el = document.querySelector('[data-bl-field="' + chip.dataset.blAdd + '"]');
		if (!el) return;
		if (activeEl) activeEl.blur();
		chip.hidden = true;
		el.hidden = false;
		edit(el, null);
	});

	document.querySelector('[data-bl-publish]')?.addEventListener('click', async e => {
		const btn = e.currentTarget;
		btn.disabled = true;
		if (activeEl) activeEl.blur();
		await pending; // a title edit may still be changing the URL
		if (document.querySelector('.bl-has-error')) {
			btn.disabled = false;
			fail('Fix the box marked in red first.', btn);
			return;
		}
		const r = await api('POST', '/api/posts/' + postId + '/publish');
		if (!r.ok) {
			btn.disabled = false;
			fail(r.data.error || 'Could not publish.', btn);
			return;
		}
		emit('post-published', { url: r.data.url, post: r.data.post });
		location.href = r.data.url;
	});

	// "+ New": create a draft and open it.
	document.addEventListener('click', async e => {
		const btn = e.target.closest('[data-bl-new]');
		if (!btn) return;
		btn.disabled = true;
		const r = await api('POST', '/api/posts', { kind: btn.dataset.blNew || 'post' });
		if (!r.ok) {
			btn.disabled = false;
			fail(r.data.error || 'Could not create a post.', btn);
			return;
		}
		location.href = r.data.url;
	});

	// Close the admin menu when clicking anywhere else.
	document.addEventListener('click', e => {
		for (const menu of document.querySelectorAll('.bl-admin-menu[open]')) {
			if (!menu.contains(e.target)) menu.open = false;
		}
	});

	// A brand-new post starts with the caret in its title.
	const placeholder = document.querySelector('[data-bl-field].bl-placeholder');
	if (placeholder) edit(placeholder, null);

	addEventListener('beforeunload', e => {
		if (document.querySelector('.bl-is-editing, .bl-md-editor') || composer?.querySelector('textarea').value.trim()) e.preventDefault();
	});
})();
```

`~/c/blogllermo/assets/bl-base.css`:

```css
/* blogllermo editor: loaded only for the signed-in admin, before the theme's
   editor CSS. Colours and fonts come from --bl-* variables, which the theme
   sets (the defaults below have zero specificity, so any theme rule wins). */
:where(html) {
	--bl-accent: #b3402a;
	--bl-accent-soft: rgb(179 64 42 / 0.12);
	--bl-on-accent: #fff;
	--bl-bg: #fff;
	--bl-fg: #1d1d1d;
	--bl-muted: #6b6b6b;
	--bl-rule: #c9c9c9;
	--bl-ok: #2e7d32;
	--bl-error: #c62828;
	--bl-radius: 4px;
	--bl-font-ui: system-ui, sans-serif;
	--bl-font-text: Georgia, serif;
	--bl-font-mono: ui-monospace, SFMono-Regular, Menlo, monospace;
}

[data-bl-block]:hover, [data-bl-field]:hover { cursor: text; outline: 1px dashed var(--bl-rule); outline-offset: 4px; border-radius: 2px; }
[data-bl-block].bl-is-editing, [data-bl-field].bl-is-editing {
	outline: 1px solid var(--bl-accent); outline-offset: 4px; border-radius: 2px;
	caret-color: var(--bl-accent);
}
[data-bl-block].bl-is-saving, [data-bl-field].bl-is-saving { opacity: 0.55; }
[data-bl-block].bl-has-error, [data-bl-field].bl-has-error { outline-color: var(--bl-error); }
[data-bl-field].bl-placeholder { color: var(--bl-muted); opacity: 0.55; }

.bl-toast {
	position: fixed; z-index: 60; top: 1rem; right: 1rem; max-width: 24rem; padding: 0.6rem 0.9rem;
	font: 500 0.85rem/1.3 var(--bl-font-ui); color: var(--bl-ok);
	background: var(--bl-bg); border: 1px solid var(--bl-rule); border-radius: var(--bl-radius);
}
.bl-toast.bl-is-error { color: var(--bl-error); border-color: var(--bl-error); }
.bl-toast[hidden] { display: none; }

.bl-new {
	font: inherit; letter-spacing: inherit; text-transform: inherit; cursor: pointer;
	color: var(--bl-on-accent); background: var(--bl-accent); border: 0; border-radius: 999px; padding: 0.4rem 0.75rem;
}
.bl-new:hover { filter: brightness(1.08); }
.bl-admin-menu { position: relative; }
.bl-admin-menu summary { list-style: none; cursor: pointer; padding: 0.1rem 0.3rem; font: 600 1.25rem/1 var(--bl-font-ui); letter-spacing: 0; color: var(--bl-muted); border-radius: 3px; }
.bl-admin-menu summary::-webkit-details-marker { display: none; }
.bl-admin-menu summary:hover, .bl-admin-menu[open] summary { color: var(--bl-accent); }
.bl-admin-menu-panel {
	position: absolute; right: 0; top: calc(100% + 0.6rem); z-index: 70; min-width: 9rem; margin: 0; padding: 0.3rem;
	background: var(--bl-bg); border: 1px solid var(--bl-rule); border-radius: var(--bl-radius); box-shadow: 0 8px 24px rgb(0 0 0 / 0.35);
}
.bl-admin-menu-panel button {
	width: 100%; text-align: left; cursor: pointer; padding: 0.5rem 0.6rem; border: 0; border-radius: 3px;
	font: 500 0.95rem/1.2 var(--bl-font-ui); letter-spacing: 0; text-transform: none; color: var(--bl-fg); background: none;
}
.bl-admin-menu-panel button:hover { color: var(--bl-accent); background: var(--bl-accent-soft); }

.bl-chip {
	cursor: pointer; padding: 0.35rem 0.75rem; font: 500 0.85rem/1 var(--bl-font-ui); color: var(--bl-muted);
	background: none; border: 1px dashed var(--bl-rule); border-radius: 999px;
}
.bl-chip:hover { color: var(--bl-accent); border-color: var(--bl-accent); }
.bl-chip[hidden] { display: none; }

.bl-publish {
	cursor: pointer; padding: 0.45rem 1rem; font: 600 0.9rem/1 var(--bl-font-ui); color: var(--bl-on-accent);
	background: var(--bl-accent); border: 0; border-radius: 999px;
}
.bl-publish:hover { filter: brightness(1.08); }
.bl-publish:disabled { opacity: 0.55; cursor: progress; }

.bl-md-editor, .bl-composer textarea {
	display: block; width: 100%; resize: none; overflow: hidden;
	font: 400 0.95rem/1.6 var(--bl-font-mono); color: var(--bl-fg); caret-color: var(--bl-accent);
}
.bl-md-editor { padding: 0.6rem 0.75rem; background: var(--bl-bg); border: 1px solid var(--bl-accent); border-radius: var(--bl-radius); outline: none; }
.bl-md-editor.bl-is-saving { opacity: 0.55; }
.bl-md-editor.bl-has-error { border-color: var(--bl-error); }
.bl-composer { margin-top: 2rem; padding: 0.9rem 1rem 0.75rem; border: 1px dashed var(--bl-muted); border-radius: 6px; }
.bl-composer:focus-within { border-color: var(--bl-accent); border-style: solid; }
.bl-composer.bl-is-saving { opacity: 0.55; }
.bl-composer textarea { min-height: 4.8rem; padding: 0; background: none; border: 0; outline: none; }
.bl-composer textarea::placeholder { color: var(--bl-muted); opacity: 0.7; font-family: var(--bl-font-text); font-style: italic; }
.bl-composer-foot { display: flex; align-items: center; justify-content: space-between; gap: 1rem; margin-top: 0.6rem; font: 500 0.8rem/1 var(--bl-font-mono); color: var(--bl-muted); }
.bl-composer-foot button {
	cursor: pointer; padding: 0.45rem 1.1rem; font: 600 0.9rem/1 var(--bl-font-ui); color: var(--bl-on-accent);
	background: var(--bl-accent); border: 0; border-radius: 999px;
}
.bl-composer-foot button:hover { filter: brightness(1.08); }
```

- [ ] **Step 2: Check them**

Run: `cd ~/c/blogllermo && node --check assets/blogllermo.js && go build ./assets/`
Expected: no output, exit 0. (Behaviour is tested through the web tests in Task 6 and in a browser in Task 13.)

- [ ] **Step 3: Commit**

```bash
cd ~/c/blogllermo
git add assets
git commit -m "Add the editor: blogllermo.js and bl-base.css

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>"
```

### Task 5: theme package and the test theme

**Files:** Create: `~/c/blogllermo/theme/config.go`, `pattern.go`, `page.go`, `controls.html`, `theme.go`, `~/c/blogllermo/testdata/theme/**`; Test: `~/c/blogllermo/theme/theme_test.go`

- [ ] **Step 1: Write the test theme**

`~/c/blogllermo/testdata/theme/theme.yml`:

```yaml
# The theme the engine's own tests run against.
site:
  title: Test blog
  base_url: https://example.com
  lang: en
  timezone: America/Mexico_City
  feed: /feed.xml
fields:
  title: { type: text, role: title }
  eyebrow: { type: text }
  dek: { type: text, role: summary, label: summary }
  secret: { type: text, hidden: true }
routes:
  post: /{slug}/
  lists:
    /: { template: home }
    /latest/: { template: home, limit: 1 }
  redirects:
    - { from: /index.html, to: / }
    - { from: "/{slug}/index.html", to: "/{slug}/" }
    - { from: "/{slug}", to: "/{slug}/" }
editor:
  css: admin.css
  js: admin.js
```

`~/c/blogllermo/testdata/theme/templates/layout.html`:

```html
{{define "layout"}}<!doctype html>
<html lang="{{.Site.Lang}}">
	<head>
		<title>{{block "title" .}}{{.Site.Title}}{{end}}</title>
		<link rel="stylesheet" href="{{asset "style.css"}}" />
		{{- template "bl/head" .}}
	</head>
	<body>
		<nav>
			<a href="/">Home</a>
			{{- template "bl/new-post" .}}
			{{- template "bl/admin-menu" .}}
		</nav>
{{template "main" .}}
		{{- template "bl/scripts" .}}
	</body>
</html>
{{end}}
```

`~/c/blogllermo/testdata/theme/templates/home.html`:

```html
{{define "main"}}		<main>
			<ol>
				{{- range .Posts}}
				<li><a href="{{.URL}}">{{.Field "title"}}</a>{{if .Draft}} <span class="draft">Draft</span>{{end}} <time datetime="{{.PublishedAt.Format "2006-01-02"}}">{{.PublishedAt.Format "January 2, 2006"}}</time></li>
				{{- end}}
			</ol>
		</main>
{{end}}
```

`~/c/blogllermo/testdata/theme/templates/post.html`:

```html
{{define "title"}}{{.Post.Field "title"}} · {{.Site.Title}}{{end}}
{{define "main"}}		<main>
			<article{{postAttrs .}}>
				{{- if .Admin}}
				<div class="chips">{{template "bl/chip" (field . "eyebrow")}}{{template "bl/chip" (field . "dek")}}</div>
				{{- end}}
				<h1{{editable . "title"}}{{if placeholder .}} class="bl-placeholder"{{end}}>{{.Post.Field "title"}}</h1>
				{{- with .Post.Field "dek"}}
				<p class="dek">{{.}}</p>
				{{- end}}
				{{- if .Post.Draft}}
				<p class="meta">Draft {{template "bl/publish" .}}</p>
				{{- end}}
				<ol class="toc">{{range .TOC}}<li><a href="#{{.ID}}">{{.Label}}</a></li>{{end}}</ol>
				<div class="prose">
{{range .Blocks}}
{{.}}
{{end}}
{{- template "bl/composer" .}}
				</div>
			</article>
		</main>
{{end}}
```

`~/c/blogllermo/testdata/theme/templates/authz.html`:

```html
{{define "title"}}Sign in · {{.Site.Title}}{{end}}
{{define "main"}}		<main>
			{{- if .Admin}}
			<p>Signed in.</p>
			{{- else}}
			<form method="post" action="/authz">
				<input type="hidden" name="next" value="{{.Next}}" />
				{{- with .Error}}<p role="alert">{{.}}</p>{{end}}
				<input type="email" name="email" />
				<input type="password" name="password" />
				<button type="submit">Sign in</button>
			</form>
			{{- end}}
		</main>
{{end}}
```

`~/c/blogllermo/testdata/theme/templates/404.html`:

```html
{{define "title"}}Not found · {{.Site.Title}}{{end}}
{{define "main"}}		<main><h1>Nothing here</h1></main>
{{end}}
```

`~/c/blogllermo/testdata/theme/templates/feed.xml`:

```xml
<?xml version="1.0" encoding="utf-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
	<title>{{x .Site.Title}}</title>
	<updated>{{.Updated}}</updated>
{{- range .Entries}}
	<entry>
		<title>{{x (.Field "title")}}</title>
		<link href="{{$.Site.BaseURL}}{{.URL}}" />
		<published>{{.PublishedAt.Format "2006-01-02T15:04:05Z07:00"}}</published>
		<content type="html">{{x .Content}}</content>
	</entry>
{{- end}}
</feed>
```

`~/c/blogllermo/testdata/theme/static/style.css`:

```css
body { font-family: serif; }
```

`~/c/blogllermo/testdata/theme/static/admin.css`:

```css
:root { --bl-accent: #0a5; }
```

`~/c/blogllermo/testdata/theme/static/admin.js`:

```js
document.addEventListener('bl:field-saved', e => { document.title = e.detail.value; });
```

`~/c/blogllermo/testdata/theme/static/robots.txt`:

```
User-agent: *
Allow: /
```

- [ ] **Step 2: Write the tests**

`~/c/blogllermo/theme/theme_test.go`:

```go
package theme

import (
	"bytes"
	"io/fs"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/grillermo/blogllermo/store"
)

// testTheme copies ../testdata/theme into memory, so a test can break one file.
func testTheme(t *testing.T) fstest.MapFS {
	t.Helper()
	m := fstest.MapFS{}
	src := os.DirFS("../testdata/theme")
	err := fs.WalkDir(src, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(src, p)
		m[p] = &fstest.MapFile{Data: b}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestLoadTestTheme(t *testing.T) {
	th, err := Load(testTheme(t))
	if err != nil {
		t.Fatal(err)
	}
	if th.TitleField != "title" || th.SummaryField != "dek" || th.Loc.String() != "America/Mexico_City" {
		t.Fatalf("got %+v", th)
	}
	if !strings.HasPrefix(th.Asset("style.css"), "/style.css?v=") || !strings.HasPrefix(th.Asset("_bl/blogllermo.js"), "/_bl/blogllermo.js?v=") {
		t.Fatal(th.Asset("style.css"), th.Asset("_bl/blogllermo.js"))
	}
	if _, ok := th.StaticFile("robots.txt"); !ok {
		t.Fatal("robots.txt missing")
	}
	for _, bad := range []string{"", "../theme.yml", "/robots.txt", "a//b"} {
		if _, ok := th.StaticFile(bad); ok {
			t.Fatalf("served %q", bad)
		}
	}
}

func TestBrokenThemesFailAtLoad(t *testing.T) {
	cases := map[string]struct {
		file, old, new string
		want           string
	}{
		"unknown type":     {"theme.yml", "dek: { type: text", "dek: { type: html", `field "dek": type "html"`},
		"no title":         {"theme.yml", "role: title", "role: summary", "role summary"},
		"unknown key":      {"theme.yml", "lang: en", "langu: en", "langu"},
		"bad pattern":      {"theme.yml", "post: /{slug}/", "post: /{id}/", "only variable is {slug}"},
		"post needs slug":  {"theme.yml", "post: /{slug}/", "post: /posts/", "needs {slug}"},
		"missing list tpl": {"theme.yml", "template: home, limit: 1", "template: archive", "templates/archive.html"},
		"missing editor":   {"theme.yml", "css: admin.css", "css: nope.css", `"nope.css" is not in static/`},
		"template syntax":  {"templates/post.html", "{{.Post.Field \"title\"}}</h1>", "{{.Post.Field \"title\"</h1>", "post.html"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			m := testTheme(t)
			src := string(m[c.file].Data)
			if !strings.Contains(src, c.old) {
				t.Fatalf("%s lacks %q", c.file, c.old)
			}
			m[c.file] = &fstest.MapFile{Data: []byte(strings.Replace(src, c.old, c.new, 1))}
			_, err := Load(m)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("got %v, want an error mentioning %q", err, c.want)
			}
		})
	}
}

func TestPattern(t *testing.T) {
	p, _ := ParsePattern("/blog/{slug}/")
	if s, ok := p.Match("/blog/hello/"); !ok || s != "hello" {
		t.Fatal(s, ok)
	}
	for _, miss := range []string{"/blog/hello", "/blog//", "/hello/", "/blog/a/b/"} {
		if _, ok := p.Match(miss); ok {
			t.Fatalf("matched %q", miss)
		}
	}
	if p.Expand("x") != "/blog/x/" {
		t.Fatal(p.Expand("x"))
	}
	if _, err := ParsePattern("blog/{slug}"); err == nil {
		t.Fatal("pattern without leading slash")
	}
}

func TestRenderEditorOnlyForAdmin(t *testing.T) {
	th, err := Load(testTheme(t))
	if err != nil {
		t.Fatal(err)
	}
	post := &store.Post{ID: 7, Slug: "untitled", Draft: true, PublishedAt: time.Now(), Fields: map[string]string{"title": store.DraftTitle}}
	render := func(admin bool) string {
		var b bytes.Buffer
		if err := th.Render(&b, "post", &Page{Site: &th.Config.Site, Path: "/untitled/", Admin: admin, Post: post}); err != nil {
			t.Fatal(err)
		}
		return b.String()
	}
	visitor := render(false)
	for _, leak := range []string{"data-bl-", "bl-", "_bl/", "admin.css", "admin.js"} {
		if strings.Contains(visitor, leak) {
			t.Fatalf("visitor page contains %q:\n%s", leak, visitor)
		}
	}
	admin := render(true)
	for _, want := range []string{`data-bl-post="7"`, `data-bl-field="title"`, `class="bl-placeholder"`, "data-bl-publish", "data-bl-composer", `data-bl-add="dek"`, "+ summary", "/_bl/blogllermo.js?v=", "/admin.js?v=", "/_bl/bl-base.css?v=", "/admin.css?v=", "bl-admin-menu", "data-bl-new"} {
		if !strings.Contains(admin, want) {
			t.Fatalf("admin page lacks %q:\n%s", want, admin)
		}
	}
}

func TestThemeOverridesAControl(t *testing.T) {
	m := testTheme(t)
	m["templates/_controls.html"] = &fstest.MapFile{Data: []byte(`{{define "bl/publish"}}{{if .Admin}}<button class="mine" data-bl-publish>Ship it</button>{{end}}{{end}}`)}
	th, err := Load(m)
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	post := &store.Post{ID: 1, Slug: "x", Draft: true, Fields: map[string]string{"title": "X"}}
	th.Render(&b, "post", &Page{Site: &th.Config.Site, Admin: true, Post: post})
	if !strings.Contains(b.String(), "Ship it") || strings.Contains(b.String(), `class="bl-publish"`) {
		t.Fatalf("override not used:\n%s", b.String())
	}
}
```

- [ ] **Step 3: Run them to see them fail**

Run: `cd ~/c/blogllermo && go test ./theme/`
Expected: FAIL — `undefined: Load`, `undefined: Page`…

- [ ] **Step 4: Write the package**

`~/c/blogllermo/theme/config.go`:

```go
package theme

import (
	"bytes"
	"fmt"

	"go.yaml.in/yaml/v3"
)

// Config is a theme's theme.yml.
type Config struct {
	Site   Site             `yaml:"site"`
	Fields map[string]Field `yaml:"fields"`
	Routes Routes           `yaml:"routes"`
	Editor Editor           `yaml:"editor"`
}

type Site struct {
	Title    string `yaml:"title"`
	BaseURL  string `yaml:"base_url"`  // no trailing slash
	Lang     string `yaml:"lang"`
	Timezone string `yaml:"timezone"`  // IANA name; dates render in it. Default UTC.
	Feed     string `yaml:"feed"`      // path of the feed, rendered from templates/feed.xml; empty: no feed
	FeedType string `yaml:"feed_type"` // atom (default) or rss
}

// Field is one content field. Its value is text; Type picks the editor control.
type Field struct {
	Type   string `yaml:"type"`   // text or longtext
	Role   string `yaml:"role"`   // title or summary: what the engine uses it for
	Label  string `yaml:"label"`  // shown on its "+ label" chip; default the field name
	Hidden bool   `yaml:"hidden"` // stored but never shown or edited
}

type Routes struct {
	Post      string          `yaml:"post"`      // e.g. /{slug}/
	Lists     map[string]List `yaml:"lists"`     // exact path -> list page
	Redirects []Redirect      `yaml:"redirects"` // tried, in order, after everything else
}

type List struct {
	Template string `yaml:"template"` // templates/<template>.html
	Limit    int    `yaml:"limit"`    // 0: every post
}

// Redirect is a permanent redirect. When From has {slug}, it only fires for a
// post the visitor can see.
type Redirect struct {
	From string `yaml:"from"`
	To   string `yaml:"to"`
}

// Editor names the theme's own editor files in static/, loaded only for the admin
// after blogllermo's: CSS that sets the --bl-* variables and styles the bl-* classes,
// JS that listens for bl:* events.
type Editor struct {
	CSS string `yaml:"css"`
	JS  string `yaml:"js"`
}

var fieldTypes = map[string]bool{"text": true, "longtext": true}

var fieldRoles = map[string]bool{"title": true, "summary": true}

func parseConfig(b []byte) (Config, error) {
	var c Config
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil {
		return c, fmt.Errorf("theme.yml: %w", err)
	}
	return c, nil
}
```

`~/c/blogllermo/theme/pattern.go`:

```go
package theme

import (
	"fmt"
	"strings"
)

// Pattern is a URL path from theme.yml such as /{slug}/ or /blog/{slug}/.
// {slug} stands for one whole path segment. Paths are compared escaped.
type Pattern struct {
	raw   string
	parts []string
}

func ParsePattern(s string) (Pattern, error) {
	if !strings.HasPrefix(s, "/") {
		return Pattern{}, fmt.Errorf("%q must start with /", s)
	}
	p := Pattern{raw: s, parts: strings.Split(s, "/")}
	vars := 0
	for _, part := range p.parts {
		if strings.ContainsAny(part, "{}") {
			if part != "{slug}" {
				return Pattern{}, fmt.Errorf("%q: the only variable is {slug}, as a whole segment", s)
			}
			vars++
		}
	}
	if vars > 1 {
		return Pattern{}, fmt.Errorf("%q: {slug} can appear once", s)
	}
	return p, nil
}

func (p Pattern) HasSlug() bool { return strings.Contains(p.raw, "{slug}") }

func (p Pattern) String() string { return p.raw }

// Match reports whether path fits the pattern and returns the {slug} segment.
func (p Pattern) Match(path string) (string, bool) {
	segs := strings.Split(path, "/")
	if len(segs) != len(p.parts) {
		return "", false
	}
	slug := ""
	for i, part := range p.parts {
		switch {
		case part == "{slug}":
			if segs[i] == "" {
				return "", false
			}
			slug = segs[i]
		case part != segs[i]:
			return "", false
		}
	}
	return slug, true
}

// Expand fills in {slug}.
func (p Pattern) Expand(slug string) string { return strings.Replace(p.raw, "{slug}", slug, 1) }
```

`~/c/blogllermo/theme/page.go`:

```go
package theme

import (
	"html/template"

	"github.com/grillermo/blogllermo/blocks"
	"github.com/grillermo/blogllermo/store"
)

// Page is what every page template gets as its data (the "." in layout.html).
type Page struct {
	Site   *Site
	Path   string // the request path, escaped
	Admin  bool   // the signed-in admin is looking
	Post   *store.Post
	Posts  []*store.Post     // list pages
	Blocks []template.HTML   // the post body; for the admin each element carries data-bl-block
	TOC    []blocks.TocEntry // h2 headings with an id
	Next   string            // sign-in page: where to go after
	Error  string            // sign-in page: what went wrong
}

// FieldRef is the data of the bl/chip control: one field of the page's post.
type FieldRef struct {
	Page  *Page
	Name  string
	Label string
	Value string
}

// Feed is what templates/feed.xml gets.
type Feed struct {
	Site    *Site
	Updated string // RFC 3339, the newest post's updated time
	Entries []FeedEntry
}

type FeedEntry struct {
	*store.Post
	Content string // the post body as HTML
}
```

`~/c/blogllermo/theme/controls.html`:

```html
{{/* Default editor controls. Each renders nothing for visitors. A theme
replaces one by defining a template with the same name in templates/_*.html,
keeping the data-bl-* attributes blogllermo.js looks for. */}}
{{define "bl/head"}}{{if .Admin}}
		<link rel="stylesheet" href="{{asset "_bl/bl-base.css"}}" />
		{{- with editorCSS}}
		<link rel="stylesheet" href="{{asset .}}" />
		{{- end}}{{end}}{{end}}
{{define "bl/scripts"}}{{if .Admin}}
		<script src="{{asset "_bl/blogllermo.js"}}" defer></script>
		{{- with editorJS}}
		<script src="{{asset .}}" defer></script>
		{{- end}}{{end}}{{end}}
{{define "bl/new-post"}}{{if .Admin}}
					<button type="button" class="bl-new" data-bl-new="post">+ New</button>{{end}}{{end}}
{{define "bl/admin-menu"}}{{if .Admin}}
					<details class="bl-admin-menu">
						<summary aria-label="Admin menu">⋯</summary>
						<form class="bl-admin-menu-panel" method="post" action="/authz/logout">
							<input type="hidden" name="next" value="{{if and .Post .Post.Draft}}/{{else}}{{.Path}}{{end}}" />
							<button type="submit">Sign out</button>
						</form>
					</details>{{end}}{{end}}
{{define "bl/chip"}}{{if .Page.Admin}}<button type="button" class="bl-chip" data-bl-add="{{.Name}}"{{if .Value}} hidden{{end}}>+ {{.Label}}</button>{{end}}{{end}}
{{define "bl/publish"}}{{if and .Admin .Post .Post.Draft}}<button type="button" class="bl-publish" data-bl-publish>Publish</button>{{end}}{{end}}
{{define "bl/composer"}}{{if and .Admin .Post}}
						<form class="bl-composer" data-bl-composer>
							<textarea rows="3" aria-label="Add to the post" placeholder="{{if .Blocks}}Add to the post…{{else}}Start writing…{{end}} Markdown works; a blank line starts a new paragraph."></textarea>
							<div class="bl-composer-foot"><span>⌘/Ctrl + Enter to add</span><button type="submit">Add</button></div>
						</form>{{end}}{{end}}
```

`~/c/blogllermo/theme/theme.go`:

```go
// Package theme loads a blog's theme: theme.yml, the page templates and the
// static files, validated up front so a broken theme stops the app at start.
package theme

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"path"
	"sort"
	"strings"
	texttemplate "text/template"
	"time"

	"github.com/grillermo/blogllermo/assets"
	"github.com/grillermo/blogllermo/store"
)

//go:embed controls.html
var controlsHTML string

// Theme is a loaded, validated theme.
type Theme struct {
	Config       Config
	Loc          *time.Location
	TitleField   string // the field with role title
	SummaryField string // the field with role summary, if any
	Post         Pattern
	Lists        map[string]List // exact path -> list page
	Redirects    []RedirectRule
	static       fs.FS
	feed         *texttemplate.Template
	pages        map[string]*template.Template
	versions     map[string]string // "style.css" or "_bl/blogllermo.js" -> short content hash
}

type RedirectRule struct{ From, To Pattern }

// Load reads a theme from fsys, which holds theme.yml, templates/ and static/.
func Load(fsys fs.FS) (*Theme, error) {
	b, err := fs.ReadFile(fsys, "theme.yml")
	if err != nil {
		return nil, fmt.Errorf("theme: %w", err)
	}
	cfg, err := parseConfig(b)
	if err != nil {
		return nil, err
	}
	t := &Theme{Config: cfg, Lists: map[string]List{}, pages: map[string]*template.Template{}, versions: map[string]string{}}
	if err := t.checkFields(); err != nil {
		return nil, err
	}
	if err := t.compileRoutes(); err != nil {
		return nil, err
	}
	t.Loc = time.UTC
	if tz := cfg.Site.Timezone; tz != "" {
		if t.Loc, err = time.LoadLocation(tz); err != nil {
			return nil, fmt.Errorf("theme.yml: site.timezone: %w", err)
		}
	}
	t.Config.Site.BaseURL = strings.TrimRight(cfg.Site.BaseURL, "/")
	if err := t.loadStatic(fsys); err != nil {
		return nil, err
	}
	names := []string{"post", "authz", "404"}
	for _, l := range cfg.Routes.Lists {
		names = append(names, l.Template)
	}
	for _, name := range names {
		if t.pages[name] != nil {
			continue
		}
		if t.pages[name], err = t.parsePage(fsys, name); err != nil {
			return nil, err
		}
	}
	if cfg.Site.Feed != "" {
		src, err := fs.ReadFile(fsys, "templates/feed.xml")
		if err != nil {
			return nil, fmt.Errorf("theme.yml: site.feed is set but templates/feed.xml: %w", err)
		}
		t.feed, err = texttemplate.New("feed.xml").Funcs(texttemplate.FuncMap{"x": template.HTMLEscapeString}).Parse(string(src))
		if err != nil {
			return nil, fmt.Errorf("templates/feed.xml: %w", err)
		}
	}
	return t, nil
}

func (t *Theme) checkFields() error {
	names := make([]string, 0, len(t.Config.Fields))
	for name := range t.Config.Fields {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		f := t.Config.Fields[name]
		if !fieldTypes[f.Type] {
			return fmt.Errorf("theme.yml: field %q: type %q is not one of text, longtext", name, f.Type)
		}
		if f.Role != "" && !fieldRoles[f.Role] {
			return fmt.Errorf("theme.yml: field %q: role %q is not one of title, summary", name, f.Role)
		}
		switch f.Role {
		case "title":
			if t.TitleField != "" {
				return fmt.Errorf("theme.yml: fields %q and %q both have role title", t.TitleField, name)
			}
			t.TitleField = name
		case "summary":
			if t.SummaryField != "" {
				return fmt.Errorf("theme.yml: fields %q and %q both have role summary", t.SummaryField, name)
			}
			t.SummaryField = name
		}
	}
	if t.TitleField == "" {
		return errors.New("theme.yml: no field has role title")
	}
	if t.Config.Fields[t.TitleField].Hidden {
		return fmt.Errorf("theme.yml: the title field %q cannot be hidden", t.TitleField)
	}
	return nil
}

func (t *Theme) compileRoutes() error {
	r := t.Config.Routes
	var err error
	if r.Post == "" {
		return errors.New("theme.yml: routes.post is required")
	}
	if t.Post, err = ParsePattern(r.Post); err != nil {
		return fmt.Errorf("theme.yml: routes.post: %w", err)
	}
	if !t.Post.HasSlug() {
		return fmt.Errorf("theme.yml: routes.post %q needs {slug}", r.Post)
	}
	for p, l := range r.Lists {
		if !strings.HasPrefix(p, "/") || strings.ContainsAny(p, "{}") {
			return fmt.Errorf("theme.yml: routes.lists: %q must be a plain path starting with /", p)
		}
		if l.Template == "" {
			return fmt.Errorf("theme.yml: routes.lists %q: template is required", p)
		}
		t.Lists[p] = l
	}
	for i, rd := range r.Redirects {
		from, err := ParsePattern(rd.From)
		if err != nil {
			return fmt.Errorf("theme.yml: routes.redirects[%d].from: %w", i, err)
		}
		to, err := ParsePattern(rd.To)
		if err != nil {
			return fmt.Errorf("theme.yml: routes.redirects[%d].to: %w", i, err)
		}
		if to.HasSlug() && !from.HasSlug() {
			return fmt.Errorf("theme.yml: routes.redirects[%d]: to has {slug} but from does not", i)
		}
		t.Redirects = append(t.Redirects, RedirectRule{From: from, To: to})
	}
	return nil
}

func (t *Theme) loadStatic(fsys fs.FS) error {
	static, err := fs.Sub(fsys, "static")
	if err != nil {
		return err
	}
	t.static = static
	hash := func(prefix string, fsys fs.FS) error {
		return fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
			if errors.Is(err, fs.ErrNotExist) && p == "." {
				return fs.SkipDir // a theme without static/
			}
			if err != nil || d.IsDir() {
				return err
			}
			b, err := fs.ReadFile(fsys, p)
			if err != nil {
				return err
			}
			sum := sha256.Sum256(b)
			t.versions[prefix+p] = hex.EncodeToString(sum[:4])
			return nil
		})
	}
	if err := hash("", static); err != nil {
		return err
	}
	if err := hash("_bl/", assets.FS); err != nil {
		return err
	}
	for _, f := range []string{t.Config.Editor.CSS, t.Config.Editor.JS} {
		if f != "" && t.versions[f] == "" {
			return fmt.Errorf("theme.yml: editor file %q is not in static/", f)
		}
	}
	return nil
}

func (t *Theme) parsePage(fsys fs.FS, name string) (*template.Template, error) {
	tpl := template.New(name).Funcs(t.funcs())
	if _, err := tpl.Parse(controlsHTML); err != nil {
		return nil, err
	}
	partials, _ := fs.Glob(fsys, "templates/_*.html")
	files := append([]string{"templates/layout.html", "templates/" + name + ".html"}, partials...)
	for _, f := range files {
		src, err := fs.ReadFile(fsys, f)
		if err != nil {
			return nil, fmt.Errorf("theme: %w", err)
		}
		if _, err := tpl.New(f).Parse(string(src)); err != nil {
			return nil, err
		}
	}
	if tpl.Lookup("layout") == nil {
		return nil, errors.New("templates/layout.html must {{define \"layout\"}}")
	}
	return tpl, nil
}

func (t *Theme) funcs() template.FuncMap {
	return template.FuncMap{
		"asset": t.Asset,
		// editable marks an element as the editor for a field: <h1{{editable . "title"}}>.
		"editable": func(p *Page, name string) template.HTMLAttr {
			if !p.Admin {
				return ""
			}
			return template.HTMLAttr(` data-bl-field="` + template.HTMLEscapeString(name) + `"`)
		},
		// postAttrs goes on the element around a post: <article{{postAttrs .}}>.
		"postAttrs": func(p *Page) template.HTMLAttr {
			if !p.Admin || p.Post == nil {
				return ""
			}
			return template.HTMLAttr(fmt.Sprintf(` data-bl-post="%d"`, p.Post.ID))
		},
		// field is the data for {{template "bl/chip" (field . "dek")}}.
		"field": func(p *Page, name string) FieldRef {
			label := t.Config.Fields[name].Label
			if label == "" {
				label = name
			}
			ref := FieldRef{Page: p, Name: name, Label: label}
			if p.Post != nil {
				ref.Value = p.Post.Field(name)
			}
			return ref
		},
		// placeholder reports an admin looking at a draft that still has no title.
		"placeholder": func(p *Page) bool {
			return p.Admin && p.Post != nil && p.Post.Draft && p.Post.Field(t.TitleField) == store.DraftTitle
		},
		"editorCSS": func() string { return t.Config.Editor.CSS },
		"editorJS":  func() string { return t.Config.Editor.JS },
	}
}

// Asset is the URL of a static file with its cache-busting version:
// "style.css" -> "/style.css?v=1a2b3c4d"; "_bl/blogllermo.js" for the engine's own.
func (t *Theme) Asset(name string) string {
	if v := t.versions[name]; v != "" {
		return "/" + name + "?v=" + v
	}
	return "/" + name
}

// Version is the content hash of a static file ("" when there is none).
func (t *Theme) Version(name string) string { return t.versions[name] }

// StaticFile reads a file from the theme's static/.
func (t *Theme) StaticFile(name string) ([]byte, bool) {
	if name == "" || !fs.ValidPath(name) || path.Clean(name) != name {
		return nil, false
	}
	b, err := fs.ReadFile(t.static, name)
	return b, err == nil
}

// HasPage reports whether name is a page template the theme loaded.
func (t *Theme) HasPage(name string) bool { return t.pages[name] != nil }

// Render executes the layout with page template name.
func (t *Theme) Render(w io.Writer, name string, p *Page) error {
	tpl := t.pages[name]
	if tpl == nil {
		return fmt.Errorf("theme has no %s template", name)
	}
	return tpl.ExecuteTemplate(w, "layout", p)
}

// HasFeed reports whether the theme has a feed.
func (t *Theme) HasFeed() bool { return t.feed != nil }

func (t *Theme) RenderFeed(w io.Writer, f Feed) error { return t.feed.Execute(w, f) }

// PostURL is the path of a post from routes.post.
func (t *Theme) PostURL(p *store.Post) string { return t.Post.Expand(p.Slug) }
```

- [ ] **Step 5: Run the tests**

Run: `cd ~/c/blogllermo && go mod tidy && go vet ./theme/ && go test ./theme/`
Expected: `ok  github.com/grillermo/blogllermo/theme`

- [ ] **Step 6: Commit**

```bash
cd ~/c/blogllermo
git add theme testdata go.mod go.sum
git commit -m "Add themes: theme.yml, templates, editor controls, static files

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>"
```

### Task 6: web package

Routes, pages, feed, static files, sign-in (dev's `auth.go` with the cookie renamed `bl_session`) and the editing API by post id.

**Files:** Create: `~/c/blogllermo/web/auth.go`, `server.go`, `signin.go`, `api.go`; Test: `~/c/blogllermo/web/web_test.go`

- [ ] **Step 1: Write the tests**

`~/c/blogllermo/web/web_test.go`:

```go
package web

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/grillermo/blogllermo/store"
	"github.com/grillermo/blogllermo/theme"
)

func testServer(t *testing.T) (*httptest.Server, *store.Store) {
	t.Helper()
	th, err := theme.Load(os.DirFS("../testdata/theme"))
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"), th.Loc)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	_, err = st.SavePost(&store.Post{Slug: "hello", PublishedAt: time.Date(2026, 12, 10, 18, 0, 0, 0, time.UTC), Fields: map[string]string{"title": "Hello", "dek": "Dek"}},
		[]string{"<p>First.</p>", "<h2 id=\"two\">Two</h2>"})
	if err != nil {
		t.Fatal(err)
	}
	a, _ := NewAuth("me@example.com", "s3cret", "")
	s := New(Options{Store: st, Auth: a, Theme: func() (*theme.Theme, error) { return th, nil }})
	ts := httptest.NewTLSServer(s.Handler())
	t.Cleanup(ts.Close)
	return ts, st
}

func client(ts *httptest.Server) *http.Client {
	c := *ts.Client() // a copy: each caller gets its own cookies
	c.Jar, _ = cookiejar.New(nil)
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &c
}

func signIn(t *testing.T, ts *httptest.Server) *http.Client {
	t.Helper()
	c := client(ts)
	res, err := c.PostForm(ts.URL+"/authz", url.Values{"email": {"me@example.com"}, "password": {"s3cret"}})
	if err != nil || res.StatusCode != http.StatusSeeOther {
		t.Fatalf("sign in: %v %v", err, res)
	}
	return c
}

// send makes a JSON request and decodes a JSON answer.
func send(t *testing.T, c *http.Client, method, u, body string) (int, map[string]any) {
	t.Helper()
	req, _ := http.NewRequest(method, u, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	res, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	out := map[string]any{}
	json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

func get(t *testing.T, c *http.Client, u string) (*http.Response, string) {
	t.Helper()
	res, err := c.Get(u)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res, string(b)
}

func post(out map[string]any) map[string]any {
	p, _ := out["post"].(map[string]any)
	return p
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func TestEditRequiresSignIn(t *testing.T) {
	ts, st := testServer(t)
	c := client(ts)
	if code, _ := send(t, c, "PUT", ts.URL+"/api/blocks/1", `{"html":"<p>Hacked</p>"}`); code != http.StatusUnauthorized {
		t.Fatalf("anonymous edit: %d", code)
	}
	res, _ := c.PostForm(ts.URL+"/authz", url.Values{"email": {"me@example.com"}, "password": {"wrong"}})
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("bad password: %d", res.StatusCode)
	}
	res, _ = c.PostForm(ts.URL+"/authz", url.Values{"email": {"ME@example.com"}, "password": {"s3cret"}, "next": {"//evil.com"}})
	if res.StatusCode != http.StatusSeeOther || res.Header.Get("Location") != "/" {
		t.Fatalf("login: %d %s", res.StatusCode, res.Header.Get("Location"))
	}
	if code, out := send(t, c, "PUT", ts.URL+"/api/blocks/1", `{"html":"<p>Edited.</p>"}`); code != http.StatusOK || post(out)["url"] != "/hello/" {
		t.Fatalf("signed-in edit: %d %v", code, out)
	}
	if b, _ := st.Block(1); b.HTML != "<p>Edited.</p>" {
		t.Fatalf("block is %q", b.HTML)
	}
	if code, _ := send(t, c, "PUT", ts.URL+"/api/posts/1/fields/title", `{"value":"New   title"}`); code != http.StatusOK {
		t.Fatalf("title edit: %d", code)
	}
	if p, _ := st.PostBySlug("hello"); p.Field("title") != "New title" {
		t.Fatalf("title is %q", p.Field("title"))
	}
}

func TestLoginIsRateLimited(t *testing.T) {
	ts, _ := testServer(t)
	c := client(ts)
	var last int
	for range maxFailures + 1 {
		res, _ := c.PostForm(ts.URL+"/authz", url.Values{"email": {"me@example.com"}, "password": {"nope"}})
		last = res.StatusCode
	}
	if last != http.StatusTooManyRequests {
		t.Fatalf("after %d failures got %d", maxFailures+1, last)
	}
}

func TestCrossSiteWriteRejected(t *testing.T) {
	ts, _ := testServer(t)
	c := signIn(t, ts)
	req, _ := http.NewRequest("PUT", ts.URL+"/api/blocks/1", strings.NewReader(`{"html":"<p>x</p>"}`))
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	res, _ := c.Do(req)
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("got %d", res.StatusCode)
	}
}

func TestFieldRules(t *testing.T) {
	ts, _ := testServer(t)
	c := signIn(t, ts)
	for _, tc := range []struct{ field, body string }{
		{"title", `{"value":"  "}`},
		{"secret", `{"value":"x"}`},
		{"nope", `{"value":"x"}`},
	} {
		if code, _ := send(t, c, "PUT", ts.URL+"/api/posts/1/fields/"+tc.field, tc.body); code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d", tc.field, code)
		}
	}
	if code, _ := send(t, c, "PUT", ts.URL+"/api/posts/99/fields/dek", `{"value":"x"}`); code != http.StatusNotFound {
		t.Errorf("missing post: %d", code)
	}
}

func TestNewPostFlow(t *testing.T) {
	ts, st := testServer(t)
	anon := client(ts)
	if code, _ := send(t, anon, "POST", ts.URL+"/api/posts", ""); code != http.StatusUnauthorized {
		t.Fatalf("anonymous new post: %d", code)
	}
	c := signIn(t, ts)
	code, out := send(t, c, "POST", ts.URL+"/api/posts", `{"kind":"post"}`)
	if code != 200 || out["url"] != "/untitled/" {
		t.Fatalf("new post: %d %v", code, out)
	}
	id := int64(out["id"].(float64))
	api := ts.URL + "/api/posts/" + itoa(id)

	// A draft is the admin's alone.
	if res, _ := get(t, anon, ts.URL+"/untitled/"); res.StatusCode != http.StatusNotFound {
		t.Fatalf("anonymous sees the draft: %d", res.StatusCode)
	}
	for _, u := range []string{"/", "/feed.xml"} {
		if _, body := get(t, anon, ts.URL+u); strings.Contains(body, "Untitled") {
			t.Fatalf("draft listed on %s", u)
		}
	}
	if _, body := get(t, c, ts.URL+"/"); !strings.Contains(body, "Untitled") || !strings.Contains(body, `class="draft"`) {
		t.Fatal("admin home page does not list the draft")
	}
	res, body := get(t, c, ts.URL+"/untitled/")
	if res.StatusCode != 200 || !strings.Contains(body, "data-bl-publish") || !strings.Contains(body, "data-bl-composer") || !strings.Contains(body, "bl-placeholder") {
		t.Fatalf("admin draft page: %d\n%s", res.StatusCode, body)
	}
	if res.Header.Get("Cache-Control") != "private, no-store" {
		t.Fatalf("admin page cache: %s", res.Header.Get("Cache-Control"))
	}

	// While a draft, the URL follows the title.
	code, out = send(t, c, "PUT", api+"/fields/title", `{"value":"Cómo revisamos PRs de agentes"}`)
	if code != 200 || post(out)["url"] != "/como-revisamos-prs-de-agentes/" {
		t.Fatalf("title: %d %v", code, out)
	}

	// The composer appends Markdown.
	code, out = send(t, c, "POST", api+"/blocks", `{"markdown":"## Why it matters\n\nAgents write **fast**.\n\n- one\n- two"}`)
	if code != 200 || out["id"] == nil {
		t.Fatalf("append: %d %v", code, out)
	}
	for _, want := range []string{"data-bl-md id=\"why-it-matters\"", "<strong>fast</strong>", "<li>two</li>"} {
		if !strings.Contains(out["html"].(string), want) {
			t.Fatalf("append html lacks %q:\n%s", want, out["html"])
		}
	}
	if code, _ = send(t, c, "POST", api+"/blocks", `{"markdown":"  "}`); code != http.StatusUnprocessableEntity {
		t.Fatalf("empty append: %d", code)
	}
	blockID := int64(out["id"].(float64))
	blockURL := ts.URL + "/api/blocks/" + itoa(blockID)

	// Opening a Markdown block gives its source back.
	if code, out = send(t, c, "GET", blockURL, ""); code != 200 || !strings.HasPrefix(out["markdown"].(string), "## Why it matters") {
		t.Fatalf("source: %d %v", code, out)
	}
	code, out = send(t, c, "PUT", blockURL, `{"markdown":"Changed *text*."}`)
	if code != 200 || !strings.Contains(out["html"].(string), "<em>text</em>") {
		t.Fatalf("edit markdown: %d %v", code, out)
	}
	if code, _ = send(t, c, "PUT", blockURL, `{"html":"<p>x</p>"}`); code != http.StatusUnprocessableEntity {
		t.Fatalf("html edit of a markdown block: %d", code)
	}

	// Publishing makes it public and fixes the URL.
	if code, out = send(t, c, "POST", api+"/publish", ""); code != 200 || out["url"] != "/como-revisamos-prs-de-agentes/" {
		t.Fatalf("publish: %d %v", code, out)
	}
	res, body = get(t, anon, ts.URL+"/como-revisamos-prs-de-agentes/")
	if res.StatusCode != 200 || !strings.Contains(body, "<em>text</em>") || strings.Contains(body, "data-bl") {
		t.Fatalf("public post: %d\n%s", res.StatusCode, body)
	}
	if _, body := get(t, anon, ts.URL+"/feed.xml"); !strings.Contains(body, "Cómo revisamos") {
		t.Fatal("published post missing from the feed")
	}
	if code, out = send(t, c, "PUT", api+"/fields/title", `{"value":"Another title"}`); code != 200 || post(out)["slug"] != "como-revisamos-prs-de-agentes" {
		t.Fatalf("title after publish: %d %v", code, out)
	}
	if code, _ = send(t, c, "POST", api+"/publish", ""); code != http.StatusNotFound {
		t.Fatalf("second publish: %d", code)
	}

	// Emptying a Markdown block deletes it; DELETE does too.
	if code, out = send(t, c, "PUT", blockURL, `{"markdown":""}`); code != 200 || out["html"] != "" {
		t.Fatalf("delete: %d %v", code, out)
	}
	if _, err := st.Block(blockID); err != store.ErrNotFound {
		t.Fatalf("block still there: %v", err)
	}
	if code, _ = send(t, c, "DELETE", ts.URL+"/api/blocks/1", ""); code != 200 {
		t.Fatalf("DELETE: %d", code)
	}
	if code, _ = send(t, c, "DELETE", ts.URL+"/api/blocks/1", ""); code != http.StatusNotFound {
		t.Fatalf("second DELETE: %d", code)
	}
}

func TestVisitorPages(t *testing.T) {
	ts, _ := testServer(t)
	anon := client(ts)
	res, body := get(t, anon, ts.URL+"/hello/")
	if res.StatusCode != 200 || res.Header.Get("Cache-Control") != "public, max-age=0, must-revalidate" || res.Header.Get("Vary") != "Cookie" {
		t.Fatalf("post: %d %v", res.StatusCode, res.Header)
	}
	for _, leak := range []string{"data-bl", "bl-", "_bl/", "admin.js", "admin.css"} {
		if strings.Contains(body, leak) {
			t.Fatalf("visitor page contains %q", leak)
		}
	}
	if !strings.Contains(body, `<a href="#two">Two</a>`) || !strings.Contains(body, "<title>Hello · Test blog</title>") {
		t.Fatalf("post page:\n%s", body)
	}
	if _, body := get(t, anon, ts.URL+"/"); !strings.Contains(body, `<a href="/hello/">Hello</a>`) || !strings.Contains(body, `datetime="2026-12-10"`) || !strings.Contains(body, "December 10, 2026") {
		t.Fatalf("home:\n%s", body)
	}
	res, body = get(t, anon, ts.URL+"/feed.xml")
	if res.Header.Get("Content-Type") != "application/atom+xml; charset=utf-8" || !strings.Contains(body, "<published>2026-12-10T12:00:00-06:00</published>") || !strings.Contains(body, "https://example.com/hello/") {
		t.Fatalf("feed: %s\n%s", res.Header.Get("Content-Type"), body)
	}
	for path, want := range map[string]string{"/index.html": "/", "/hello/index.html": "/hello/", "/hello": "/hello/"} {
		res, _ := get(t, anon, ts.URL+path)
		if res.StatusCode != http.StatusMovedPermanently || res.Header.Get("Location") != want {
			t.Errorf("%s: %d %s", path, res.StatusCode, res.Header.Get("Location"))
		}
	}
	for _, path := range []string{"/nope", "/nope/", "/nope/index.html", "/api/x", "/_bl/nope.js"} {
		if res, body := get(t, anon, ts.URL+path); res.StatusCode != http.StatusNotFound || !strings.Contains(body, "Nothing here") {
			t.Errorf("%s: %d", path, res.StatusCode)
		}
	}
	if res, _ := anon.Post(ts.URL+"/hello/", "text/plain", nil); res.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("POST to a page: %d", res.StatusCode)
	}
}

func TestStaticFiles(t *testing.T) {
	ts, _ := testServer(t)
	anon := client(ts)
	res, body := get(t, anon, ts.URL+"/robots.txt")
	if res.StatusCode != 200 || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/plain") || !strings.Contains(body, "User-agent") || res.Header.Get("Cache-Control") != "public, max-age=3600" {
		t.Fatalf("robots: %d %v", res.StatusCode, res.Header)
	}
	_, page := get(t, signIn(t, ts), ts.URL+"/hello/")
	i := strings.Index(page, "/_bl/blogllermo.js?v=")
	if i < 0 {
		t.Fatal("no editor script for the admin")
	}
	src := page[i : i+len("/_bl/blogllermo.js?v=")+8]
	res, body = get(t, anon, ts.URL+src)
	if res.StatusCode != 200 || res.Header.Get("Cache-Control") != "public, max-age=31536000, immutable" || !strings.Contains(body, "bl:block-saved") {
		t.Fatalf("%s: %d %v", src, res.StatusCode, res.Header)
	}
}
```

- [ ] **Step 2: Run them to see them fail**

Run: `cd ~/c/blogllermo && go test ./web/`
Expected: FAIL — `undefined: NewAuth`, `undefined: New`…

- [ ] **Step 3: Write the package**

`~/c/blogllermo/web/auth.go`:

```go
// Sign-in: one admin account whose email and password come from the
// environment, and a signed, stateless session cookie.
package web

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	sessionCookie = "bl_session"
	sessionTTL    = 30 * 24 * time.Hour
	maxFailures   = 5
	lockout       = 15 * time.Minute
)

// auth is a single admin account whose email and password come from the
// environment, and a signed, stateless session cookie.
type Auth struct {
	email, password string
	key             []byte

	mu    sync.Mutex
	fails map[string]*failures
}

type failures struct {
	n     int
	first time.Time
}

// NewAuth needs the admin email and password; secret may be empty.
func NewAuth(email, password, secret string) (*Auth, error) {
	if email == "" || password == "" {
		return nil, errors.New("ADMIN_EMAIL and ADMIN_PASSWORD must be set (in .env)")
	}
	if secret == "" {
		// Derived from the credentials, so changing the password signs everyone out.
		secret = "blogllermo session|" + email + "|" + password
	}
	k := sha256.Sum256([]byte(secret))
	return &Auth{email: strings.ToLower(strings.TrimSpace(email)), password: password, key: k[:], fails: map[string]*failures{}}, nil
}

func sameSecret(a, b string) bool {
	ha, hb := sha256.Sum256([]byte(a)), sha256.Sum256([]byte(b))
	return subtle.ConstantTimeCompare(ha[:], hb[:]) == 1
}

func (a *Auth) check(email, password string) bool {
	okEmail := sameSecret(strings.ToLower(strings.TrimSpace(email)), a.email)
	okPass := sameSecret(password, a.password)
	return okEmail && okPass
}

// allowed reports whether ip may try to sign in now.
func (a *Auth) allowed(ip string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	f := a.fails[ip]
	if f == nil {
		return true
	}
	if time.Since(f.first) > lockout {
		delete(a.fails, ip)
		return true
	}
	return f.n < maxFailures
}

func (a *Auth) recordFailure(ip string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	f := a.fails[ip]
	if f == nil || time.Since(f.first) > lockout {
		f = &failures{first: time.Now()}
		a.fails[ip] = f
	}
	f.n++
}

func (a *Auth) clearFailures(ip string) {
	a.mu.Lock()
	delete(a.fails, ip)
	a.mu.Unlock()
}

func (a *Auth) sign(exp int64) string {
	m := hmac.New(sha256.New, a.key)
	m.Write([]byte("admin|" + strconv.FormatInt(exp, 10)))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func (a *Auth) setSession(w http.ResponseWriter) {
	exp := time.Now().Add(sessionTTL).Unix()
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: strconv.FormatInt(exp, 10) + "." + a.sign(exp),
		Path: "/", MaxAge: int(sessionTTL.Seconds()),
		HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
	})
}

func clearSession(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode})
}

// IsAdmin reports whether the request carries a valid admin session.
func (a *Auth) IsAdmin(r *http.Request) bool {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return false
	}
	expStr, sig, ok := strings.Cut(c.Value, ".")
	if !ok {
		return false
	}
	exp, err := strconv.ParseInt(expStr, 10, 64)
	if err != nil || time.Now().Unix() > exp {
		return false
	}
	return hmac.Equal([]byte(sig), []byte(a.sign(exp)))
}

// clientIP prefers the address Cloudflare saw; the app only listens on localhost behind Caddy.
func clientIP(r *http.Request) string {
	if ip := r.Header.Get("CF-Connecting-IP"); ip != "" {
		return ip
	}
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		first, _, _ := strings.Cut(xff, ",")
		return strings.TrimSpace(first)
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
```

`~/c/blogllermo/web/server.go`:

```go
// Package web serves a blog: the theme's pages, its feed and static files,
// sign-in, and the editing API for the signed-in admin.
package web

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html/template"
	"log"
	"mime"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/grillermo/blogllermo/assets"
	"github.com/grillermo/blogllermo/blocks"
	"github.com/grillermo/blogllermo/store"
	"github.com/grillermo/blogllermo/theme"
)

type Options struct {
	Store *store.Store
	Auth  *Auth
	// Theme returns the theme for a request; in -dev mode it reloads it from disk.
	Theme func() (*theme.Theme, error)
	// BaseURL, when set, replaces the theme's site.base_url (for running locally).
	BaseURL string
	// Handlers are the blog's own routes (http.ServeMux patterns), tried before the theme's.
	Handlers map[string]http.Handler
}

type Server struct{ Options }

func New(o Options) *Server { return &Server{o} }

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /authz", s.authzPage)
	mux.HandleFunc("POST /authz", s.login)
	mux.HandleFunc("POST /authz/logout", s.logout)
	mux.HandleFunc("POST /api/posts", s.adminOnly(s.newPost))
	mux.HandleFunc("PUT /api/posts/{id}/fields/{name}", s.adminOnly(s.putField))
	mux.HandleFunc("POST /api/posts/{id}/blocks", s.adminOnly(s.appendBlock))
	mux.HandleFunc("POST /api/posts/{id}/publish", s.adminOnly(s.publish))
	mux.HandleFunc("GET /api/blocks/{id}", s.adminOnly(s.getBlock))
	mux.HandleFunc("PUT /api/blocks/{id}", s.adminOnly(s.putBlock))
	mux.HandleFunc("DELETE /api/blocks/{id}", s.adminOnly(s.deleteBlock))
	mux.HandleFunc("GET /_bl/{name}", s.engineAsset)
	for pattern, h := range s.Handlers {
		mux.Handle(pattern, h)
	}
	mux.HandleFunc("/", s.site)
	// Reject cross-site writes (CSRF) using Sec-Fetch-Site / Origin.
	return headers(http.NewCrossOriginProtection().Handler(mux))
}

// ListenAndServe runs the server on addr until ctx ends.
func (s *Server) ListenAndServe(ctx context.Context, addr string) error {
	srv := &http.Server{Addr: addr, Handler: s.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(sctx)
	}()
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func headers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) theme(w http.ResponseWriter) (*theme.Theme, bool) {
	th, err := s.Theme()
	if err != nil {
		log.Printf("theme: %v", err)
		http.Error(w, "Theme error: "+err.Error(), http.StatusInternalServerError)
		return nil, false
	}
	return th, true
}

func (s *Server) page(r *http.Request, th *theme.Theme) *theme.Page {
	site := th.Config.Site
	if s.BaseURL != "" {
		site.BaseURL = strings.TrimRight(s.BaseURL, "/")
	}
	return &theme.Page{Site: &site, Path: r.URL.EscapedPath(), Admin: s.Auth.IsAdmin(r)}
}

// render writes a page. Pages for the admin and the sign-in page are never cached.
func (s *Server) render(w http.ResponseWriter, th *theme.Theme, status int, name string, p *theme.Page) {
	var b bytes.Buffer
	if err := th.Render(&b, name, p); err != nil {
		s.fail(w, fmt.Errorf("render %s: %w", name, err))
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Vary", "Cookie")
	if p.Admin || name == "authz" {
		h.Set("Cache-Control", "private, no-store")
	} else {
		h.Set("Cache-Control", "public, max-age=0, must-revalidate")
	}
	w.WriteHeader(status)
	w.Write(b.Bytes())
}

func (s *Server) fail(w http.ResponseWriter, err error) {
	log.Printf("error: %v", err)
	http.Error(w, "Internal error", http.StatusInternalServerError)
}

// site serves everything that is not the engine's own: the feed, list pages,
// posts, the theme's static files and its redirects, in that order.
func (s *Server) site(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}
	th, ok := s.theme(w)
	if !ok {
		return
	}
	p := r.URL.EscapedPath()
	admin := s.Auth.IsAdmin(r)
	if th.HasFeed() && p == th.Config.Site.Feed {
		s.feed(w, r, th)
		return
	}
	if l, ok := th.Lists[p]; ok {
		s.list(w, r, th, l)
		return
	}
	if slug, ok := th.Post.Match(p); ok {
		post, err := s.visiblePost(slug, admin)
		if err == nil {
			s.post(w, r, th, post)
			return
		}
		if !errors.Is(err, store.ErrNotFound) {
			s.fail(w, err)
			return
		}
	}
	name := strings.TrimPrefix(p, "/")
	if b, ok := th.StaticFile(name); ok {
		serveFile(w, r, name, b, th.Version(name))
		return
	}
	for _, rd := range th.Redirects {
		slug, ok := rd.From.Match(p)
		if !ok {
			continue
		}
		if rd.From.HasSlug() {
			if _, err := s.visiblePost(slug, admin); err != nil {
				continue
			}
		}
		http.Redirect(w, r, rd.To.Expand(slug), http.StatusMovedPermanently)
		return
	}
	s.notFound(w, r, th)
}

// visiblePost is a post the visitor may see: published, or any post for the admin.
func (s *Server) visiblePost(slug string, admin bool) (*store.Post, error) {
	p, err := s.Store.PostBySlug(slug)
	if err != nil {
		return nil, err
	}
	if p.Kind != "post" || p.Draft && !admin {
		return nil, store.ErrNotFound
	}
	return p, nil
}

func (s *Server) post(w http.ResponseWriter, r *http.Request, th *theme.Theme, p *store.Post) {
	bl, err := s.Store.Blocks(p.ID)
	if err != nil {
		s.fail(w, err)
		return
	}
	p.URL = th.PostURL(p)
	pg := s.page(r, th)
	pg.Post = p
	pg.Blocks, pg.TOC = renderBlocks(bl, pg.Admin)
	s.render(w, th, http.StatusOK, "post", pg)
}

func (s *Server) list(w http.ResponseWriter, r *http.Request, th *theme.Theme, l theme.List) {
	pg := s.page(r, th)
	posts, err := s.Store.Posts("post", pg.Admin)
	if err != nil {
		s.fail(w, err)
		return
	}
	if l.Limit > 0 && len(posts) > l.Limit {
		posts = posts[:l.Limit]
	}
	for _, p := range posts {
		p.URL = th.PostURL(p)
	}
	pg.Posts = posts
	s.render(w, th, http.StatusOK, l.Template, pg)
}

func (s *Server) notFound(w http.ResponseWriter, r *http.Request, th *theme.Theme) {
	s.render(w, th, http.StatusNotFound, "404", s.page(r, th))
}

func (s *Server) feed(w http.ResponseWriter, r *http.Request, th *theme.Theme) {
	posts, err := s.Store.Posts("post", false)
	if err != nil {
		s.fail(w, err)
		return
	}
	f := theme.Feed{Site: s.page(r, th).Site}
	var updated time.Time
	for _, p := range posts {
		bl, err := s.Store.Blocks(p.ID)
		if err != nil {
			s.fail(w, err)
			return
		}
		var b strings.Builder
		for _, x := range bl {
			b.WriteString(x.HTML)
			b.WriteString("\n\n")
		}
		p.URL = th.PostURL(p)
		f.Entries = append(f.Entries, theme.FeedEntry{Post: p, Content: b.String()})
		if p.UpdatedAt.After(updated) {
			updated = p.UpdatedAt
		}
	}
	f.Updated = updated.Format(time.RFC3339)
	var b bytes.Buffer
	if err := th.RenderFeed(&b, f); err != nil {
		s.fail(w, fmt.Errorf("feed: %w", err))
		return
	}
	ct := "application/atom+xml; charset=utf-8"
	if th.Config.Site.FeedType == "rss" {
		ct = "application/rss+xml; charset=utf-8"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "public, max-age=300")
	w.Write(b.Bytes())
}

// engineAsset serves blogllermo's own editor files under /_bl/.
func (s *Server) engineAsset(w http.ResponseWriter, r *http.Request) {
	th, ok := s.theme(w)
	if !ok {
		return
	}
	name := r.PathValue("name")
	b, err := assets.FS.ReadFile(name)
	if err != nil {
		s.notFound(w, r, th)
		return
	}
	serveFile(w, r, name, b, th.Version("_bl/"+name))
}

// serveFile answers with a static file. A URL carrying the file's current
// version (?v=) may be cached for a year; anything else for an hour.
func serveFile(w http.ResponseWriter, r *http.Request, name string, b []byte, version string) {
	ct := mime.TypeByExtension(path.Ext(name))
	if ct == "" {
		ct = http.DetectContentType(b)
	}
	w.Header().Set("Content-Type", ct)
	if version != "" && r.URL.Query().Get("v") == version {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "public, max-age=3600")
	}
	w.Write(b)
}

// renderBlocks returns the body HTML, one top-level element at a time, and the
// table of contents. A Markdown block can render to several elements. For the
// admin, each element carries its block's id (and data-bl-md for Markdown
// blocks) so the editor can find it.
func renderBlocks(bl []store.Block, admin bool) ([]template.HTML, []blocks.TocEntry) {
	out := make([]template.HTML, 0, len(bl))
	var toc []blocks.TocEntry
	for _, b := range bl {
		parts, err := blocks.Split(b.HTML)
		if err != nil || len(parts) == 0 {
			parts = []string{b.HTML}
		}
		attr := fmt.Sprintf(`data-bl-block="%d"`, b.ID)
		if b.Markdown != nil {
			attr += " data-bl-md"
		}
		for _, h := range parts {
			if e, ok := blocks.TOC(h); ok {
				toc = append(toc, e)
			}
			if admin {
				h = blocks.WithAttr(h, attr)
			}
			out = append(out, template.HTML(h)) // trusted: only the admin writes blocks
		}
	}
	return out, toc
}
```

`~/c/blogllermo/web/signin.go`:

```go
package web

import (
	"log"
	"net/http"
	"strings"
	"time"
)

// safeNext keeps redirects on this site.
func safeNext(next string) string {
	if !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") || strings.HasPrefix(next, "/\\") {
		return "/"
	}
	return next
}

func (s *Server) authzPage(w http.ResponseWriter, r *http.Request) {
	th, ok := s.theme(w)
	if !ok {
		return
	}
	pg := s.page(r, th)
	pg.Next = safeNext(r.URL.Query().Get("next"))
	s.render(w, th, http.StatusOK, "authz", pg)
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	th, ok := s.theme(w)
	if !ok {
		return
	}
	ip := clientIP(r)
	pg := s.page(r, th)
	pg.Next = safeNext(r.FormValue("next"))
	if !s.Auth.allowed(ip) {
		pg.Error = "Too many attempts. Try again in a few minutes."
		s.render(w, th, http.StatusTooManyRequests, "authz", pg)
		return
	}
	if !s.Auth.check(r.FormValue("email"), r.FormValue("password")) {
		s.Auth.recordFailure(ip)
		log.Printf("failed sign-in from %s", ip)
		time.Sleep(500 * time.Millisecond)
		pg.Error = "That email and password don't match."
		s.render(w, th, http.StatusUnauthorized, "authz", pg)
		return
	}
	s.Auth.clearFailures(ip)
	s.Auth.setSession(w)
	http.Redirect(w, r, pg.Next, http.StatusSeeOther)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	clearSession(w)
	http.Redirect(w, r, safeNext(r.FormValue("next")), http.StatusSeeOther)
}
```

`~/c/blogllermo/web/api.go`:

```go
package web

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/grillermo/blogllermo/blocks"
	"github.com/grillermo/blogllermo/store"
	"github.com/grillermo/blogllermo/theme"
)

// The editing API. Every endpoint needs the admin session (401 otherwise);
// cross-site writes are refused (403) by the CSRF check in Handler.

func (s *Server) adminOnly(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		if !s.Auth.IsAdmin(r) {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "You are signed out. Sign in at /authz in another tab, then click outside the box again."})
			return
		}
		h(w, r)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func readJSON(r *http.Request, v any) error {
	return json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(v)
}

func unprocessable(w http.ResponseWriter, msg string) {
	writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": msg})
}

func badRequest(w http.ResponseWriter) {
	writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad request"})
}

func gone(w http.ResponseWriter, what string) {
	writeJSON(w, http.StatusNotFound, map[string]string{"error": "That " + what + " no longer exists; reload the page."})
}

func pathID(r *http.Request) int64 {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id
}

// postJSON is the post summary every API answer carries.
func postJSON(th *theme.Theme, p *store.Post) map[string]any {
	return map[string]any{"id": p.ID, "slug": p.Slug, "url": th.PostURL(p), "readingMin": p.ReadingMin}
}

// newPost creates an empty draft: {"kind": "post"} -> {"id", "url"}.
func (s *Server) newPost(w http.ResponseWriter, r *http.Request) {
	th, ok := s.theme(w)
	if !ok {
		return
	}
	var in struct {
		Kind string `json:"kind"`
	}
	if err := readJSON(r, &in); err != nil && !errors.Is(err, io.EOF) {
		badRequest(w)
		return
	}
	if in.Kind == "" {
		in.Kind = "post"
	}
	if in.Kind != "post" {
		unprocessable(w, fmt.Sprintf("kind %q is not supported", in.Kind))
		return
	}
	p, err := s.Store.CreateDraft(in.Kind, th.TitleField)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": p.ID, "url": th.PostURL(p)})
}

// putField saves one theme field: {"value": ...} -> {"value", "post"}.
func (s *Server) putField(w http.ResponseWriter, r *http.Request) {
	th, ok := s.theme(w)
	if !ok {
		return
	}
	var in struct {
		Value string `json:"value"`
	}
	if err := readJSON(r, &in); err != nil {
		badRequest(w)
		return
	}
	name := r.PathValue("name")
	f, ok := th.Config.Fields[name]
	if !ok || f.Hidden {
		unprocessable(w, fmt.Sprintf("field %q cannot be edited", name))
		return
	}
	value := strings.TrimSpace(in.Value)
	if f.Type == "text" {
		value = strings.Join(strings.Fields(value), " ")
	}
	if value == "" && name == th.TitleField {
		unprocessable(w, "A post needs a title.")
		return
	}
	p, err := s.Store.SetField(pathID(r), name, value, name == th.TitleField)
	if errors.Is(err, store.ErrNotFound) {
		gone(w, "post")
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"value": value, "post": postJSON(th, p)})
}

// publish makes a draft public: -> {"url", "post"}.
func (s *Server) publish(w http.ResponseWriter, r *http.Request) {
	th, ok := s.theme(w)
	if !ok {
		return
	}
	p, err := s.Store.Publish(pathID(r))
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "That post is already published, or gone; reload the page."})
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"url": th.PostURL(p), "post": postJSON(th, p)})
}

// getBlock answers {"html", "markdown"}; markdown is null for HTML blocks.
func (s *Server) getBlock(w http.ResponseWriter, r *http.Request) {
	b, err := s.Store.Block(pathID(r))
	if errors.Is(err, store.ErrNotFound) {
		gone(w, "block")
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"html": b.HTML, "markdown": b.Markdown})
}

// putBlock saves an edited block: {"markdown": ...} for Markdown blocks,
// {"html": ...} for HTML blocks. Empty deletes it. -> {"html", "post"}.
func (s *Server) putBlock(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	var in struct {
		HTML     string  `json:"html"`
		Markdown *string `json:"markdown"`
	}
	if err := readJSON(r, &in); err != nil {
		badRequest(w)
		return
	}
	old, err := s.Store.Block(id)
	if errors.Is(err, store.ErrNotFound) {
		gone(w, "block")
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	if (in.Markdown != nil) != (old.Markdown != nil) {
		unprocessable(w, "That block changed type; reload the page.")
		return
	}
	var changed []store.Block
	if in.Markdown != nil {
		src := strings.TrimSpace(*in.Markdown)
		h, ok := markdownHTML(w, src, true)
		if !ok {
			return
		}
		changed, err = s.Store.ReplaceMarkdown(id, src, h)
	} else {
		htmls, perr := blocks.ParseEdit(in.HTML)
		if perr != nil {
			unprocessable(w, perr.Error())
			return
		}
		changed, err = s.Store.ReplaceBlock(id, htmls)
	}
	if errors.Is(err, store.ErrNotFound) {
		gone(w, "block")
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	s.writeBlocks(w, old.PostID, changed, nil)
}

func (s *Server) deleteBlock(w http.ResponseWriter, r *http.Request) {
	old, err := s.Store.Block(pathID(r))
	if errors.Is(err, store.ErrNotFound) {
		gone(w, "block")
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	if _, err := s.Store.ReplaceBlock(old.ID, nil); err != nil {
		s.fail(w, err)
		return
	}
	s.writeBlocks(w, old.PostID, nil, nil)
}

// appendBlock adds Markdown at the end of a post: {"markdown"} -> {"id", "html", "post"}.
func (s *Server) appendBlock(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Markdown string `json:"markdown"`
	}
	if err := readJSON(r, &in); err != nil {
		badRequest(w)
		return
	}
	src := strings.TrimSpace(in.Markdown)
	h, ok := markdownHTML(w, src, false)
	if !ok {
		return
	}
	b, err := s.Store.AppendMarkdown(pathID(r), src, h)
	if errors.Is(err, store.ErrNotFound) {
		gone(w, "post")
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	s.writeBlocks(w, b.PostID, []store.Block{b}, map[string]any{"id": b.ID})
}

// markdownHTML renders src, answering 422 itself when there is nothing to show.
// Empty source is fine when it means deleting a block.
func markdownHTML(w http.ResponseWriter, src string, emptyOK bool) (string, bool) {
	if src == "" {
		if !emptyOK {
			unprocessable(w, "Write something first.")
		}
		return "", emptyOK
	}
	h, err := blocks.Markdown(src)
	if err != nil {
		unprocessable(w, err.Error())
		return "", false
	}
	if h == "" {
		unprocessable(w, "That Markdown shows nothing on the page.")
		return "", false
	}
	return h, true
}

// writeBlocks answers with the admin HTML of the changed blocks and the post summary.
func (s *Server) writeBlocks(w http.ResponseWriter, postID int64, changed []store.Block, extra map[string]any) {
	th, ok := s.theme(w)
	if !ok {
		return
	}
	p, err := s.Store.PostByID(postID)
	if err != nil {
		s.fail(w, err)
		return
	}
	rendered, _ := renderBlocks(changed, true)
	var out strings.Builder
	for _, h := range rendered {
		out.WriteString(string(h))
		out.WriteString("\n")
	}
	res := map[string]any{"html": out.String(), "post": postJSON(th, p)}
	for k, v := range extra {
		res[k] = v
	}
	writeJSON(w, http.StatusOK, res)
}
```

- [ ] **Step 4: Run the tests**

Run: `cd ~/c/blogllermo && go vet ./web/ && go test ./web/`
Expected: `ok  github.com/grillermo/blogllermo/web` (about 3 s: the rate-limit test sleeps on failed sign-ins).

- [ ] **Step 5: Commit**

```bash
cd ~/c/blogllermo
git add web
git commit -m "Add the web layer: pages, feed, sign-in and the editing API

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>"
```

### Task 7: Run and README

**Files:** Create: `~/c/blogllermo/blogllermo.go`, `~/c/blogllermo/README.md`

- [ ] **Step 1: Write `Run`**

`~/c/blogllermo/blogllermo.go`:

```go
// Package blogllermo runs a blog: posts in SQLite, pages drawn by the blog's
// own theme, and in-place editing for the signed-in admin.
//
// A blog's main.go embeds its theme folder and calls Run:
//
//	//go:embed theme
//	var themeFS embed.FS
//
//	func main() {
//		theme, _ := fs.Sub(themeFS, "theme")
//		blogllermo.Run(blogllermo.Site{Theme: theme})
//	}
package blogllermo

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"sort"
	"strings"
	"syscall"

	"github.com/grillermo/blogllermo/store"
	"github.com/grillermo/blogllermo/theme"
	"github.com/grillermo/blogllermo/web"
)

// Command is a blog's own subcommand, such as a one-off migration.
type Command func(args []string) error

type Site struct {
	// Theme holds theme.yml, templates/ and static/.
	Theme fs.FS
	// Commands are extra subcommands: "<binary> <name> args...".
	Commands map[string]Command
	// Handlers are extra routes (http.ServeMux patterns), tried before the theme's pages.
	Handlers map[string]http.Handler
}

// Run loads .env and runs the command named by the first argument:
//
//	serve [-dev]    run the site (the default); -dev reloads the theme from THEME_DIR (default ./theme) on every request
//	<name> args...  one of site.Commands
//
// Environment: ADDR (default 127.0.0.1:8080), DB_PATH (default data/blog.db),
// ADMIN_EMAIL, ADMIN_PASSWORD, SESSION_SECRET (optional), BASE_URL (optional,
// replaces the theme's base_url), THEME_DIR.
func Run(site Site) {
	loadDotEnv(".env")
	args := os.Args[1:]
	cmd := "serve"
	if len(args) > 0 {
		cmd, args = args[0], args[1:]
	}
	var err error
	switch {
	case cmd == "serve":
		err = serve(site, args)
	case site.Commands[cmd] != nil:
		err = site.Commands[cmd](args)
	default:
		names := []string{"serve"}
		for name := range site.Commands {
			names = append(names, name)
		}
		sort.Strings(names[1:])
		err = fmt.Errorf("unknown command %q (want one of: %s)", cmd, strings.Join(names, ", "))
	}
	if err != nil {
		log.Fatal(err)
	}
}

// DBPath is where the database lives: $DB_PATH, or data/blog.db.
func DBPath() string { return envOr("DB_PATH", "data/blog.db") }

func serve(site Site, args []string) error {
	fl := flag.NewFlagSet("serve", flag.ContinueOnError)
	dev := fl.Bool("dev", false, "reload the theme from THEME_DIR (default ./theme) on every request")
	if err := fl.Parse(args); err != nil {
		return err
	}
	themeFS := site.Theme
	if *dev {
		themeFS = os.DirFS(envOr("THEME_DIR", "theme"))
	}
	th, err := theme.Load(themeFS)
	if err != nil {
		return err
	}
	load := func() (*theme.Theme, error) { return th, nil }
	if *dev {
		load = func() (*theme.Theme, error) { return theme.Load(themeFS) }
	}
	auth, err := web.NewAuth(os.Getenv("ADMIN_EMAIL"), os.Getenv("ADMIN_PASSWORD"), os.Getenv("SESSION_SECRET"))
	if err != nil {
		return err
	}
	st, err := store.Open(DBPath(), th.Loc)
	if errors.Is(err, store.ErrLegacy) {
		return fmt.Errorf("%s: %w", DBPath(), err)
	}
	if err != nil {
		return err
	}
	defer st.Close()
	srv := web.New(web.Options{Store: st, Auth: auth, Theme: load, BaseURL: os.Getenv("BASE_URL"), Handlers: site.Handlers})
	addr := envOr("ADDR", "127.0.0.1:8080")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	log.Printf("listening on http://%s (db %s)", addr, DBPath())
	return srv.ListenAndServe(ctx, addr)
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// loadDotEnv sets KEY=VALUE pairs from path, without overriding variables
// that are already set. A missing file is not an error.
func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		if len(v) >= 2 && (v[0] == '"' && v[len(v)-1] == '"' || v[0] == '\'' && v[len(v)-1] == '\'') {
			v = v[1 : len(v)-1]
		}
		if _, set := os.LookupEnv(k); !set {
			os.Setenv(k, v)
		}
	}
}
```

- [ ] **Step 2: Write the README**

`~/c/blogllermo/README.md`:

```markdown
# blogllermo

A blog engine in Go: posts in SQLite, pages drawn by each blog's own theme, and
in-place editing for the signed-in admin. It runs dev.grillermo.com and (from
phase 3) blog.grillermo.com. The design is in
`docs/superpowers/specs/2026-12-16-blogllermo-design.md` (kept locally).

## Using it from a blog

```go
//go:embed theme
var themeFS embed.FS

func main() {
	theme, _ := fs.Sub(themeFS, "theme")
	blogllermo.Run(blogllermo.Site{Theme: theme})
}
```

`blog serve` runs the site; `blog serve -dev` reloads `./theme` from disk on
every request while you work on it. Environment: `ADDR`, `DB_PATH`
(default `data/blog.db`), `ADMIN_EMAIL`, `ADMIN_PASSWORD`, `SESSION_SECRET`,
`BASE_URL`, `THEME_DIR`.

## A theme

```
theme/theme.yml        site, fields, routes, editor files
theme/templates/       layout.html ({{define "layout"}}), post.html, authz.html,
                       404.html, one per list route, feed.xml when site.feed is set,
                       _*.html partials (and overrides of bl/* controls)
theme/static/          served at /<name>; asset "style.css" adds ?v=<hash>
```

Page data: `.Site`, `.Path`, `.Admin`, `.Post` (`.Field "name"`, `.URL`,
`.PublishedAt`, `.UpdatedAt`, `.ReadingMin`, `.Draft`), `.Posts`, `.Blocks`,
`.TOC`, `.Next`, `.Error`.

Functions: `asset`, `editable . "field"` (attributes making an element its
field's editor), `postAttrs .` (on the element around a post), `field . "name"`
(data for `bl/chip`), `placeholder .`.

Editor controls, each empty for visitors: `{{template "bl/head" .}}`,
`bl/scripts`, `bl/new-post`, `bl/admin-menu`, `bl/chip`, `bl/publish`,
`bl/composer`. Style them with the `bl-*` classes and `--bl-*` variables (see
`assets/bl-base.css`); react to edits in the theme's editor JS with the `bl:*`
events documented at the top of `assets/blogllermo.js`.

## Tests

```bash
go test ./...
```
```

- [ ] **Step 3: Build and test everything**

Run: `cd ~/c/blogllermo && go mod tidy && go vet ./... && go test ./...`
Expected: `ok` for blocks, store, theme, web; `[no test files]` for the root and assets.

- [ ] **Step 4: Commit**

```bash
cd ~/c/blogllermo
git add blogllermo.go README.md go.mod go.sum
git commit -m "Add Run: serve, -dev and a blog's own commands

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>"
```

Do not tag or push yet: Task 15 tags `v0.1.0` on the commit that passed Tasks 12–13 and pushes it, with the user's go-ahead.

## Part B — ~/c/dev_grillermo_com

### Task 8: Branch, workspace, theme folder

**Files:** Move: `static/` → `theme/static/`, `templates/` → `theme/templates/` (`notfound.html` → `404.html`); Delete: `theme/static/edit.js`, `theme/static/edit.css`; Create: `go.work` (ignored)

- [ ] **Step 1: Branch and move the files**

```bash
cd ~/c/dev_grillermo_com
git switch -c blogllermo
mkdir -p theme
git mv static theme/static
git mv templates theme/templates
git mv theme/templates/notfound.html theme/templates/404.html
git rm -q theme/static/edit.js theme/static/edit.css
printf 'go.work\ngo.work.sum\n' >> .gitignore
printf 'go 1.27.0\n\nuse (\n\t.\n\t../blogllermo\n)\n' > go.work
```

- [ ] **Step 2: Rewrite the templates and add theme.yml**

What changes against the old templates: `.Title`/`.Description`/`.OGType` become `{{block}}`s that page templates define; post fields are `.Post.Field "…"`; dates are `.PublishedAt.Format`; links are `.URL`; every `{{- if .Admin}}…{{- end}}` editor fragment becomes a `{{- template "bl/…" .}}` (same whitespace trimming, so visitor output is unchanged); editor attributes come from `editable`/`postAttrs`.

**`theme/templates/layout.html`** — apply these exact replacements (each old text occurs once; tabs are real tabs):

1. Replace

```html
<html lang="en">
```

   with

```html
<html lang="{{.Site.Lang}}">
```

2. Replace

```html
<title>{{.Title}}</title>
```

   with

```html
<title>{{block "title" .}}dev.grillermo · notes on building software with people and agents{{end}}</title>
```

3. Replace

```html
<meta name="description" content="{{.Description}}" />
```

   with

```html
<meta name="description" content="{{block "description" .}}Guillermo Siliceo Trueba writes about engineering teams, product engineering and working safely with coding agents.{{end}}" />
```

4. Replace

```html
<link rel="canonical" href="{{.BaseURL}}{{.Path}}" />
```

   with

```html
<link rel="canonical" href="{{.Site.BaseURL}}{{.Path}}" />
```

5. Replace

```html
<meta property="og:type" content="{{.OGType}}" />
```

   with

```html
<meta property="og:type" content="{{block "ogtype" .}}website{{end}}" />
```

6. Replace

```html
<meta property="og:title" content="{{.Title}}" />
```

   with

```html
<meta property="og:title" content="{{template "title" .}}" />
```

7. Replace

```html
<meta property="og:description" content="{{.Description}}" />
```

   with

```html
<meta property="og:description" content="{{template "description" .}}" />
```

8. Replace

```html
<meta property="og:url" content="{{.BaseURL}}{{.Path}}" />
```

   with

```html
<meta property="og:url" content="{{.Site.BaseURL}}{{.Path}}" />
```

9. Replace

```html
<link rel="stylesheet" href="/style.css?v={{.V "style.css"}}" />
```

   with

```html
<link rel="stylesheet" href="{{asset "style.css"}}" />
```

10. Replace

```html
<meta property="article:published_time" content="{{.Post.Published}}" />
```

   with

```html
<meta property="article:published_time" content="{{.Post.PublishedAt.Format "2006-01-02"}}" />
```

11. Replace

```html
		{{- if .Admin}}
		<link rel="stylesheet" href="/edit.css?v={{.V "edit.css"}}" />
		{{- end}}
```

   with

```html
		{{- template "bl/head" .}}
```

12. Replace

```html
					{{- if .Admin}}
					<form class="nav-new" method="post" action="/posts/new"><button type="submit">+ New</button></form>
					<details class="admin-menu">
						<summary aria-label="Admin menu">⋯</summary>
						<form class="admin-menu-panel" method="post" action="/authz/logout">
							<input type="hidden" name="next" value="{{if and .Post .Post.Draft}}/{{else}}{{.Path}}{{end}}" />
							<button type="submit">Sign out</button>
						</form>
					</details>
					{{- end}}
```

   with

```html
					{{- template "bl/new-post" .}}
					{{- template "bl/admin-menu" .}}
```

13. Replace

```html
		{{- if .Admin}}
		<script src="/edit.js?v={{.V "edit.js"}}" defer></script>
		{{- end}}
```

   with

```html
		{{- template "bl/scripts" .}}
```

**`theme/templates/post.html`** — first insert these three lines at the very top:

```html
{{define "title"}}{{.Post.Field "title"}} · dev.grillermo{{end}}
{{define "description"}}{{.Post.Field "dek"}}{{end}}
{{define "ogtype"}}article{{end}}
```

then apply these exact replacements:

1. Replace

```html
<article data-slug="{{.Post.Slug}}">
```

   with

```html
<article data-slug="{{.Post.Slug}}"{{postAttrs .}}>
```

2. Replace

```html
							<button type="button" class="add-field" data-add="eyebrow"{{if .Post.Eyebrow}} hidden{{end}}>+ eyebrow</button>
							<button type="button" class="add-field" data-add="dek"{{if .Post.Dek}} hidden{{end}}>+ summary</button>
```

   with

```html
							{{template "bl/chip" (field . "eyebrow")}}
							{{template "bl/chip" (field . "dek")}}
```

3. Replace

```html
<p class="eyebrow" data-field="eyebrow"{{if not .Post.Eyebrow}} hidden{{end}}>{{.Post.Eyebrow}}</p>
```

   with

```html
<p class="eyebrow"{{editable . "eyebrow"}}{{if not (.Post.Field "eyebrow")}} hidden{{end}}>{{.Post.Field "eyebrow"}}</p>
```

4. Replace

```html
<h1 data-field="title"{{if and .Post.Draft (eq .Post.Title "Untitled")}} class="is-placeholder"{{end}}>{{.Post.Title}}</h1>
```

   with

```html
<h1{{editable . "title"}}{{if placeholder .}} class="bl-placeholder"{{end}}>{{.Post.Field "title"}}</h1>
```

5. Replace

```html
<p class="dek" data-field="dek"{{if not .Post.Dek}} hidden{{end}}>{{.Post.Dek}}</p>
```

   with

```html
<p class="dek"{{editable . "dek"}}{{if not (.Post.Field "dek")}} hidden{{end}}>{{.Post.Field "dek"}}</p>
```

6. Replace

```html
{{- with .Post.Eyebrow}}
```

   with

```html
{{- with .Post.Field "eyebrow"}}
```

7. Replace

```html
<h1>{{.Post.Title}}</h1>
```

   with

```html
<h1>{{.Post.Field "title"}}</h1>
```

8. Replace

```html
{{- with .Post.Dek}}
```

   with

```html
{{- with .Post.Field "dek"}}
```

9. Replace

```html
<button type="button" class="publish-btn" data-publish>Publish</button>
```

   with

```html
{{template "bl/publish" .}}
```

10. Replace

```html
<time datetime="{{.Post.Published}}">{{.Post.PublishedHuman}}</time>
```

   with

```html
<time datetime="{{.Post.PublishedAt.Format "2006-01-02"}}">{{.Post.PublishedAt.Format "January 2, 2006"}}</time>
```

11. Replace

```html
{{- if .Admin}}
						<form class="composer" data-composer>
							<textarea rows="3" aria-label="Add to the post" placeholder="{{if .Blocks}}Add to the post…{{else}}Start writing…{{end}} Markdown works; a blank line starts a new paragraph."></textarea>
							<div class="composer-foot"><span>⌘/Ctrl + Enter to add</span><button type="submit">Add</button></div>
						</form>
{{- end}}
```

   with

```html
{{- template "bl/composer" .}}
```

**The other templates and theme.yml** — replace each file entirely:

`~/c/dev_grillermo_com/theme/theme.yml`:

```yaml
# dev.grillermo's theme for blogllermo. The templates reproduce the pages the
# site served before blogllermo byte for byte for visitors.
site:
  title: dev.grillermo
  base_url: https://dev.grillermo.com
  lang: en
  timezone: America/Mexico_City
  feed: /feed.xml
fields:
  title: { type: text, role: title }
  eyebrow: { type: text }
  dek: { type: text, role: summary, label: summary }
routes:
  post: /{slug}/
  lists:
    /: { template: home }
  redirects:
    - { from: /index.html, to: / }
    - { from: "/{slug}/index.html", to: "/{slug}/" }
    - { from: "/{slug}", to: "/{slug}/" }
editor:
  css: admin.css
  js: admin.js
```

`~/c/dev_grillermo_com/theme/templates/home.html`:

```html
{{define "title"}}dev.grillermo · notes on building software with people and agents{{end}}
{{define "main"}}		<main class="wrap">
			<section class="hero">
				<p class="eyebrow">The engineering notebook of Guillermo Siliceo</p>
				<h1>Building software with people and agents</h1>
				<p>Fourteen years as a CTO, engineering manager and hands-on engineer. Here I write down how I work now: specs, tests and guardrails that let a team move fast with AI without breaking what matters.</p>
			</section>
			<ol class="posts" reversed>
				{{- range .Posts}}
				<li class="post-card">
					<a href="{{.URL}}">
						<time datetime="{{.PublishedAt.Format "2006-01-02"}}">{{.PublishedAt.Format "January 2, 2006"}}</time>
						<div class="body">
							<h2>{{.Field "title"}}{{if .Draft}} <span class="draft-badge">Draft</span>{{end}}</h2>
							<p>{{.Field "dek"}}</p>
							<span class="meta">{{.ReadingMin}} min read</span>
						</div>
					</a>
				</li>
				{{- end}}
			</ol>
		</main>
{{end}}
```

`~/c/dev_grillermo_com/theme/templates/feed.xml`:

```xml
<?xml version="1.0" encoding="utf-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
	<title>dev.grillermo</title>
	<subtitle>Notes on building software with people and agents</subtitle>
	<link href="{{.Site.BaseURL}}/feed.xml" rel="self" />
	<link href="{{.Site.BaseURL}}/" />
	<id>{{.Site.BaseURL}}/</id>
	<updated>{{.Updated}}</updated>
	<author><name>Guillermo Siliceo Trueba</name><uri>https://grillermo.com</uri></author>
{{- range .Entries}}
	<entry>
		<title>{{x (.Field "title")}}</title>
		<link href="{{$.Site.BaseURL}}{{.URL}}" />
		<id>{{$.Site.BaseURL}}{{.URL}}</id>
		<published>{{.PublishedAt.Format "2006-01-02T15:04:05Z07:00"}}</published>
		<updated>{{.UpdatedAt.Format "2006-01-02T15:04:05Z07:00"}}</updated>
		<summary>{{x (.Field "dek")}}</summary>
		<content type="html">
{{x .Content}}</content>
	</entry>
{{- end}}
</feed>
```

`theme/templates/authz.html` and `theme/templates/404.html` keep their bodies; insert one first line in each:

```html
{{define "title"}}Sign in · dev.grillermo{{end}}
```

```html
{{define "title"}}Not found · dev.grillermo{{end}}
```

- [ ] **Step 3: Add the theme's editor files**

`admin.css` maps the `--bl-*` variables to dev's palette and keeps the admin-only styling of dev's own markup; `admin.js` rebuilds the contents list and the tab title on `bl:*` events (formerly inside `edit.js`).

`~/c/dev_grillermo_com/theme/static/admin.css`:

```css
/* dev.grillermo's editor look: blogllermo's controls in the site's colours and
   fonts, plus the admin-only bits of this theme's own markup. Loaded only for
   the signed-in admin, after blogllermo's bl-base.css. */
:root {
	--bl-accent: var(--accent);
	--bl-accent-soft: var(--accent-soft);
	--bl-on-accent: var(--paper);
	--bl-bg: var(--paper-2);
	--bl-fg: var(--ink);
	--bl-muted: var(--ink-soft);
	--bl-rule: var(--rule);
	--bl-ok: var(--ok);
	--bl-error: oklch(65% 0.2 25);
	--bl-font-ui: var(--font-ui);
	--bl-font-text: var(--font-text);
	--bl-font-mono: var(--font-mono);
}
.bl-toast.bl-is-error { color: oklch(72% 0.17 25); }

.topnav { align-items: center; }

/* Post header: the "+ eyebrow" / "+ summary" chips, the untitled placeholder, draft status. */
.add-fields { display: flex; flex-wrap: wrap; gap: 0.5rem; margin-bottom: 1rem; }
.add-fields:not(:has(.bl-chip:not([hidden]))) { display: none; }
h1[data-bl-field="title"]:empty::before { content: "Title"; color: var(--ink-soft); opacity: 0.45; }
.article-head .meta { align-items: center; }
.draft-badge {
	display: inline-block; vertical-align: middle; padding: 0.3rem 0.5rem; font: 700 0.72rem/1 var(--font-ui); letter-spacing: 0.12em;
	text-transform: uppercase; color: var(--accent); background: var(--accent-soft); border: 1px solid var(--accent); border-radius: 3px;
}
```

`~/c/dev_grillermo_com/theme/static/admin.js`:

```js
// dev.grillermo's reactions to blogllermo's editor (loaded only for the admin):
// keep the contents list and the tab title in step with edits.
(() => {
	const label = h => {
		const copy = h.cloneNode(true);
		const num = copy.querySelector('.num');
		const n = num ? num.textContent.trim() : '';
		if (num) num.remove();
		const title = copy.textContent.trim();
		return n ? n + ' · ' + title : title;
	};
	const rebuildToc = () => {
		const ol = document.querySelector('.toc ol');
		if (!ol) return;
		const heads = [...document.querySelectorAll('.prose h2[id]')];
		ol.replaceChildren(...heads.map(h => {
			const a = document.createElement('a');
			a.href = '#' + h.id;
			a.textContent = label(h);
			const li = document.createElement('li');
			li.append(a);
			return li;
		}));
		ol.closest('.toc').hidden = heads.length === 0;
	};
	for (const name of ['bl:block-saved', 'bl:block-added', 'bl:block-deleted']) document.addEventListener(name, rebuildToc);
	document.addEventListener('bl:field-saved', e => {
		if (e.detail.name === 'title') document.title = e.detail.value + ' · dev.grillermo';
	});
})();
```

Do not commit yet: the app does not build until Task 9 removes the old code. Task 9 commits.

### Task 9: main.go on blogllermo

**Files:** Modify: `~/c/dev_grillermo_com/main.go` (replace); Delete: `server.go store.go auth.go blocks.go markdown.go importer.go server_test.go posts_test.go blocks_test.go`; Test: `~/c/dev_grillermo_com/theme_test.go`

- [ ] **Step 1: Write the test**

`~/c/dev_grillermo_com/theme_test.go`:

```go
package main

import (
	"bytes"
	"io/fs"
	"strings"
	"testing"
	"time"

	"github.com/grillermo/blogllermo/store"
	"github.com/grillermo/blogllermo/theme"
)

// The theme must load, and a visitor's pages must carry nothing of the editor.
func TestThemeLoadsAndHidesTheEditor(t *testing.T) {
	sub, _ := fs.Sub(themeFS, "theme")
	th, err := theme.Load(sub)
	if err != nil {
		t.Fatal(err)
	}
	post := &store.Post{ID: 1, Slug: "hello", PublishedAt: time.Date(2026, 12, 10, 12, 0, 0, 0, th.Loc), Fields: map[string]string{"title": "Hello", "dek": "Dek"}}
	for _, admin := range []bool{false, true} {
		var b bytes.Buffer
		if err := th.Render(&b, "post", &theme.Page{Site: &th.Config.Site, Path: "/hello/", Admin: admin, Post: post}); err != nil {
			t.Fatal(err)
		}
		html := b.String()
		if !strings.Contains(html, "<title>Hello · dev.grillermo</title>") || !strings.Contains(html, `<time datetime="2026-12-10">December 10, 2026</time>`) {
			t.Fatalf("admin=%v:\n%s", admin, html)
		}
		if leaks := strings.Contains(html, "data-bl-") || strings.Contains(html, "_bl/"); leaks != admin {
			t.Fatalf("admin=%v but editor markup present=%v", admin, leaks)
		}
	}
}
```

- [ ] **Step 2: Remove the code that moved to blogllermo and replace main.go**

```bash
cd ~/c/dev_grillermo_com
git rm -q server.go store.go auth.go blocks.go markdown.go importer.go server_test.go posts_test.go blocks_test.go
```

`~/c/dev_grillermo_com/main.go`:

```go
// Command blog serves dev.grillermo.com with blogllermo: posts in SQLite,
// drawn by the theme in theme/, editable in place by the signed-in admin.
//
//	blog serve [-dev]              run the site (the default)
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
		Theme: theme,
	})
}
```

- [ ] **Step 3: Build and test (in the workspace)**

Run: `cd ~/c/dev_grillermo_com && go vet ./... && go test ./...`
Expected: `ok  devgrillermo`. (go.mod does not require blogllermo yet; `go.work` supplies it. Do not run `go mod tidy` here: it ignores go.work and would try to fetch the unpublished module.)

- [ ] **Step 4: Commit on the branch**

```bash
cd ~/c/dev_grillermo_com
git add .gitignore main.go theme_test.go theme
git commit -m "Run on blogllermo: theme folder

The pages, feed and static files move into theme/ and are drawn by
blogllermo's engine; server, store, auth and the editor now live there.

Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>"
```

The `git mv`/`git rm` changes from Tasks 8 and 9 are already staged and go in the same commit. (Committing on the branch is allowed: `main`, which deploys, is untouched until Task 15.)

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

## Self-review against the spec (phase 1 scope)

- Engine extracted, dev runs on it with no visible change: Tasks 2–10, verified byte for byte in Task 12 (the only differences are the redirect status codes listed at the top).
- Theme = folder in the blog repo, theme.yml, overridable controls, bl-* classes, --bl-* variables, bl:* events: Tasks 5, 8, 4.
- Storage with numbered migrations, fields as rows, dev database migration with backup: Tasks 3, 10.
- Editing API by id, server-rendered fragments, same-origin check: Task 6.
- `-dev` theme reloading: Task 7. Pinned version + local go.work: Tasks 8, 15.
- Out of phase 1 (later plans): categories/tags, image fields and uploads, sitemap, pages (`kind=page` exists in the schema but no route serves it yet), blog.grillermo.com.
