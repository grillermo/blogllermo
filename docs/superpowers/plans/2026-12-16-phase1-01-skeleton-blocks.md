# blogllermo phase 1, part 01/7: Module skeleton and blocks package — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use subagent-driven-development (recommended) or executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Create the Go module `github.com/grillermo/blogllermo` in `~/c/blogllermo` with its pinned dependencies, and its first package, `blocks` (split post HTML into top-level blocks, parse editor input, table-of-contents entries, word count, reading time, Markdown rendering), tested and committed.

**Architecture:** blogllermo is a Go library that will hold the engine extracted from dev.grillermo.com. This piece lays down only the module (`go.mod`, `go.sum`, `.gitignore`) and the leaf package `blocks`, which depends on nothing else in the module (only `golang.org/x/net/html` and goldmark). Later parts add `store`, `assets`, `theme`, `web` and the root package's `Run`, all of which import `blocks`. The `blocks` code is moved from dev_grillermo_com's `blocks.go` and `markdown.go` with exported names.

**Tech Stack:** Go 1.27, golang.org/x/net/html, goldmark (GFM, auto heading ids, unsafe HTML). The module also pins modernc.org/sqlite and go.yaml.in/yaml/v3 for later parts.

**Spec:** `~/c/blogllermo/docs/superpowers/specs/2026-12-16-blogllermo-design.md` (phase 1 of 3).
**Master plan (source of this piece):** `~/c/blogllermo/docs/superpowers/plans/2026-12-16-phase1-extract-engine.md`, lines 64-454.
**Previous part:** none (this is the first).
**Next part:** `~/c/blogllermo/docs/superpowers/plans/2026-12-16-phase1-02-store.md` (Task 3, store package).

---

## Prerequisites

- `~/c/blogllermo` exists and is a git repository on branch `main` (it may have no commits yet; Task 1's commit can be the first). It must **not** already contain `go.mod` (Task 1 runs `go mod init`, which fails if one exists).
- Go 1.27 is installed (`go version` reports go1.27.x) and the module proxy is reachable (Task 1 runs `go get`).
- Nothing from other parts is needed: this is the first piece.

Verify:

```bash
cd ~/c/blogllermo && git rev-parse --is-inside-work-tree && test ! -e go.mod && go version
```

Expected: `true`, then a `go1.27` version line (the command exits non-zero if `go.mod` already exists; in that case Task 1 was already done, check that `go.mod` matches Task 1 Step 1 and go on with Task 2).

## Decisions that apply here

From the master plan's "Before you start" section:

> All of the code below was compiled and tested in a scratch copy on 2026-12-16 (including the byte comparison against the current dev binary). These choices came out of that:

5. **`go.work` lives in each blog repo, gitignored** (not in ~/c, where it would capture every Go project). While developing, dev's go.mod does not require blogllermo; the require is added once v0.1.0 is pushed (Task 15).

(Item 5 matters only in that this module is what later gets published as v0.1.0 and wired into dev_grillermo_com through a gitignored `go.work`; nothing in this piece creates a `go.work`.)

Relevant rows of the master plan's "File structure" (`~/c/blogllermo (new)`):

| File | Responsibility |
|---|---|
| `go.mod`, `.gitignore`, `README.md` | module, ignores, how a blog uses the engine |
| `blocks/blocks.go`, `blocks/markdown.go` | split HTML into blocks, parse edits, TOC entries, word count, reading time, Markdown |

## Interfaces this piece provides

Module path `github.com/grillermo/blogllermo`; `go.mod` declares `go 1.27.0` and requires `github.com/yuin/goldmark v1.8.8`, `golang.org/x/net v0.65.0`, `modernc.org/sqlite v1.64.0`, `go.yaml.in/yaml/v3 v3.0.6` (plus the indirect ones `go get` adds). `.gitignore` contains `/data/`, `*.db`, `*.db-*`.

Package `github.com/grillermo/blogllermo/blocks` exports:

| Identifier | Signature / behaviour | Used later by |
|---|---|---|
| `Split` | `func Split(src string) ([]string, error)`: top-level elements of an HTML fragment, each kept as its exact source text; errors on stray top-level text, unclosed or mismatched tags | store (Task 3) |
| `ParseEdit` | `func ParseEdit(src string) ([]string, error)`: editor input to blocks; blank input gives `nil, nil`; plain text or text starting with an inline tag becomes `<p>` paragraphs split on blank lines | store / web editing API |
| `WithAttr` | `func WithAttr(block, attr string) string`: inserts `attr` right after the tag name of the opening tag (`<p data-bl-block="3" class="a">`) | theme/web page rendering |
| `TocEntry` | `type TocEntry struct{ ID, Label string }` | theme page data (`.TOC`) |
| `TOC` | `func TOC(block string) (TocEntry, bool)`: only for an `<h2>` with an `id`; a `<span class="num">` becomes the prefix `"07 · Title"` | theme/web |
| `Text` | `func Text(fragment string) string`: text content, words separated by spaces | (internal to WordCount) |
| `WordCount` | `func WordCount(fragment string) int` | store reading-time upkeep |
| `ReadingMinutes` | `func ReadingMinutes(words int) int`: `max(1, round(words/250))` | store |
| `Markdown` | `func Markdown(src string) (string, error)`: GFM, auto heading ids, raw HTML allowed, trimmed output | store / web |

---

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



---

## Done when

- [ ] `cd ~/c/blogllermo && go mod verify` succeeds and `go.mod` lists the four direct requirements at the versions in Task 1 with `go 1.27.0`.
- [ ] `cd ~/c/blogllermo && go vet ./blocks/ && go test ./blocks/` prints `ok  github.com/grillermo/blogllermo/blocks` (all six tests: Split, ParseEdit, TOC, WithAttr, Markdown, ReadingMinutes).
- [ ] `cd ~/c/blogllermo && go build ./...` succeeds.
- [ ] `git -C ~/c/blogllermo log --oneline` shows the two commits "Start the blogllermo module" and "Add blocks: HTML blocks, Markdown, contents and reading time", and `git status --short` shows nothing from this piece left uncommitted.
- Self-review responsibility: this piece is the first slice of "Engine extracted, dev runs on it with no visible change" (master plan Tasks 2-10). Byte-identical output depends on `Split` keeping source text exactly and `ReadingMinutes` keeping 250 words per minute, both pinned by the tests above; do not change them.

## Notes for the coordinator

- `~/c/blogllermo` currently has no commits, and `docs/` (holding these plans) shows as neither tracked nor untracked in `git status`, so it is probably ignored by a global gitignore. Task 1's commit adds only `go.mod go.sum .gitignore`; the plan files stay uncommitted unless someone adds them on purpose.
- `go get` in Task 1 needs network access to the Go module proxy; the pinned versions (goldmark v1.8.8, x/net v0.65.0, sqlite v1.64.0, yaml v3.0.6) must resolve, since later parts' `go.sum` builds on them.
- Later parts import `blocks` (`blocks.Split`, `ParseEdit`, `WithAttr`, `TOC`, `TocEntry`, `WordCount`, `ReadingMinutes`, `Markdown`); none of them edit files created here, as far as the master plan shows.
- Part 06/07 delete dev_grillermo_com's own `blocks.go`/`markdown.go`; this piece does not touch dev_grillermo_com.
