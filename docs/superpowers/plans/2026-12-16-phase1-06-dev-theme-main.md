# blogllermo phase 1, part 06/7: dev.grillermo's theme folder and main.go — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use subagent-driven-development (recommended) or executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** In ~/c/dev_grillermo_com, on a new `blogllermo` branch, turn `static/` and `templates/` into a blogllermo theme folder (`theme/theme.yml`, templates rewritten against the theme API, `admin.css`/`admin.js` in place of `edit.css`/`edit.js`), wire a local `go.work` to ~/c/blogllermo, delete the Go code that moved into the engine, and replace `main.go` with a call to `blogllermo.Run`, plus a `theme_test.go`. This piece ends with the package building and its test passing; part 07 (Task 10) adds `migrate.go` and registers `migrate-to-blogllermo`.

**Architecture:** blogllermo (`github.com/grillermo/blogllermo`, built in parts 01–05) is a Go library: `theme.Load(fs.FS)` reads `theme.yml`, `templates/` and `static/`; pages render through `layout.html` with page data `*theme.Page` (`.Site`, `.Path`, `.Admin`, `.Post`, `.Posts`, `.Blocks`, `.TOC`), template functions `asset`, `editable`, `postAttrs`, `field`, `placeholder`, and overridable editor controls `bl/head`, `bl/scripts`, `bl/new-post`, `bl/admin-menu`, `bl/chip`, `bl/publish`, `bl/composer` that render nothing for visitors. The feed (`templates/feed.xml`) is a text/template getting `theme.Feed` (`.Site`, `.Updated`, `.Entries` of `theme.FeedEntry` = `*store.Post` + `.Content`) with an `x` (HTML-escape) function. The blog's `main` embeds `theme/` and calls `blogllermo.Run(blogllermo.Site{Theme, Commands})`. While developing, dev's `go.mod` does not require blogllermo; a gitignored `go.work` points at `../blogllermo`.

**Tech Stack:** Go 1.27, html/template, text/template (feed), embed, go workspaces, YAML (theme.yml), vanilla JS and CSS.

**Spec:** [`docs/superpowers/specs/2026-12-16-blogllermo-design.md`](../specs/2026-12-16-blogllermo-design.md) (~/c/blogllermo)
**Master plan (source of this part):** [`2026-12-16-phase1-extract-engine.md`](2026-12-16-phase1-extract-engine.md), lines 4253–4859
**Previous part:** [`2026-12-16-phase1-05-web-run.md`](2026-12-16-phase1-05-web-run.md) (Task 6 web package, Task 7 Run and README)
**Next part:** [`2026-12-16-phase1-07-migrate-compare-deploy.md`](2026-12-16-phase1-07-migrate-compare-deploy.md) (Task 10 migration command through Task 15 publish and deploy)

---

## Prerequisites

**~/c/blogllermo** (parts 01–05 done and committed), module `github.com/grillermo/blogllermo`, `go 1.27.0`:

- Root package `blogllermo` (`blogllermo.go`, Task 7): `type Command func(args []string) error`; `type Site struct { Theme fs.FS; Commands map[string]Command; Handlers map[string]http.Handler }`; `func Run(site Site)` (subcommand `serve [-dev]` plus `site.Commands`); `func DBPath() string`.
- `theme` package (Task 5): `func Load(fsys fs.FS) (*Theme, error)`; `Theme` with exported `Config Config` (with `Config.Site` of type `theme.Site`: `Title, BaseURL, Lang, Timezone, Feed, FeedType`), `Loc *time.Location`; `func (t *Theme) Render(w io.Writer, name string, p *Page) error`; `type Page struct { Site *Site; Path string; Admin bool; Post *store.Post; Posts []*store.Post; Blocks []template.HTML; TOC []blocks.TocEntry; Next, Error string }`; `FieldRef{Page, Name, Label, Value}`; `Feed{Site, Updated, Entries []FeedEntry}`, `FeedEntry{*store.Post; Content string}`; template funcs `asset`, `editable`, `postAttrs`, `field`, `placeholder` (and `x` in the feed); controls in `theme/controls.html` (`bl/head`, `bl/scripts`, `bl/new-post`, `bl/admin-menu`, `bl/chip`, `bl/publish`, `bl/composer`, emitting `data-bl-*` attributes and `/_bl/` asset URLs only for the admin); theme.yml keys `site.timezone`, `site.feed_type`, `editor: {css, js}`, `fields` (types `text`/`longtext`, roles `title`/`summary`, `label`), `routes.post`, `routes.lists`, `routes.redirects`.
- `store` package (Task 3): `type Post` with `ID`, `Slug`, `Draft`, `PublishedAt time.Time`, `UpdatedAt`, `ReadingMin`, `Fields map[string]string` and methods `Field(name) string`, `URL`.
- `assets` package (Task 4): `blogllermo.js`, `bl-base.css` served at `/_bl/`.

**~/c/dev_grillermo_com**: on `main`, clean, with the pre-blogllermo app: `main.go server.go store.go auth.go blocks.go markdown.go importer.go server_test.go posts_test.go blocks_test.go`, `static/` (incl. `edit.js`, `edit.css`, `style.css`), `templates/` (`layout.html post.html home.html feed.xml authz.html notfound.html`), `go.mod` (`module devgrillermo`, `go 1.27.0`). No `blogllermo` branch yet.

Verify:

```bash
cd ~/c/blogllermo && go vet ./... && go test ./... && git status --short
```

```bash
cd ~/c/dev_grillermo_com && git status --short --branch && ls static/edit.js static/edit.css templates/notfound.html server.go importer.go && ! git rev-parse --verify -q blogllermo
```

Expected: blogllermo tests pass with a clean tree; dev is on `main`, clean, the listed files exist and no `blogllermo` branch exists.

## Decisions that apply here

(Numbers as in the master plan's "Before you start".)

1. **Helpers are plain template functions, controls are named templates.** Go templates cannot call `bl.Field`, so the theme API is: data via `.Post.Field "name"`, `.Post.URL`, `.Post.PublishedAt.Format "…"`, `.Blocks`, `.TOC`, `.Posts`; functions `asset`, `editable`, `postAttrs`, `field`, `placeholder`; controls `{{template "bl/head" .}}`, `bl/scripts`, `bl/new-post`, `bl/admin-menu`, `bl/chip`, `bl/publish`, `bl/composer`, overridable by defining the same name in `theme/templates/_*.html`.
2. **theme.yml gains** `site.timezone`, `site.feed_type` (atom|rss) and `editor: {css, js}` (the theme's admin-only files). Page templates set `<title>` etc. through `{{define "title"}}` blocks.
3. **Field types in phase 1 are `text` and `longtext`.** `image`, `date`, `taxonomy` arrive with phase 2/3 (validation names the supported ones).
4. **Redirects with `{slug}` only fire for a visible post.** The old app answered `/<anything>` with a 307 to `/<anything>/` (an accident of Go's ServeMux); now `/<post-slug>` gets a 301 and unknown paths a direct 404. Every page, the feed and every static file stay byte-identical.
5. **`go.work` lives in each blog repo, gitignored** (not in ~/c, where it would capture every Go project). While developing, dev's go.mod does not require blogllermo; the require is added once v0.1.0 is pushed (Task 15).
7. **dev's `blog import` command (static pages → database) is dropped**: it was a one-off and lives in git history.
8. **Work on a branch in dev_grillermo_com.** It is a production service that git-sync deploys from `main`; nothing lands on `main` before Task 15.

**File structure rows for this piece** (~/c/dev_grillermo_com):

| File | Change |
|---|---|
| `main.go` | replaced: embeds `theme/`, calls `blogllermo.Run` |
| `theme_test.go` | new: the theme loads; visitors get no editor markup |
| `theme/theme.yml`, `theme/templates/*` | from `templates/`, rewritten against the theme API |
| `theme/static/*` | from `static/`; `edit.js`/`edit.css` replaced by `admin.js`/`admin.css` |
| `server.go store.go auth.go blocks.go markdown.go importer.go *_test.go` | deleted (now in blogllermo) |
| `.gitignore`, `README.md`, `.env.example`, `go.mod`, `go.sum` | updated |

## Interfaces this piece provides

For part 07 (Tasks 10–15), on branch `blogllermo` of ~/c/dev_grillermo_com, committed as "Run on blogllermo: theme folder" (Task 9 Step 4):

- `main.go`: `package main`, `//go:embed theme` `var themeFS embed.FS`; `main()` calls `blogllermo.Run(blogllermo.Site{Theme: fs.Sub(themeFS, "theme")})`, with no commands yet. Task 10 (part 07) adds `migrate.go` and registers `migrate-to-blogllermo` in `main.go`.
- `theme_test.go`: `TestThemeLoadsAndHidesTheEditor` (uses `themeFS`, `theme.Load`, `th.Render`, `th.Loc`, `th.Config.Site`, `store.Post`).
- `theme/`: `theme.yml` (site dev.grillermo, `base_url https://dev.grillermo.com`, timezone `America/Mexico_City`, feed `/feed.xml`; fields `title` (role title), `eyebrow`, `dek` (role summary, label summary); post route `/{slug}/`, list `/` → `home`, redirects `/index.html`, `/{slug}/index.html`, `/{slug}`; editor `admin.css`/`admin.js`), `templates/{layout,post,home,feed.xml,authz,404}.html`, `static/` (old files minus `edit.js`/`edit.css`, plus `admin.css`, `admin.js`).
- `go.work` (`use . ../blogllermo`) and `.gitignore` entries `go.work`, `go.work.sum`.
- Deleted (with `git rm`): `server.go store.go auth.go blocks.go markdown.go importer.go server_test.go posts_test.go blocks_test.go`, `static/edit.js`, `static/edit.css`.
- The package builds and its tests pass at the end of this piece.

---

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


---

## Done when

- [ ] `cd ~/c/dev_grillermo_com && git branch --show-current` prints `blogllermo`; `main` is untouched.
- [ ] `ls theme/theme.yml theme/templates/{layout,post,home,authz,404}.html theme/templates/feed.xml theme/static/{admin.css,admin.js,style.css}` succeeds; `theme/static/edit.js`, `theme/static/edit.css`, `templates/`, `static/` and `theme/templates/notfound.html` do not exist.
- [ ] `cd ~/c/dev_grillermo_com && grep -nE '\{\{\.(Title|Description|OGType|BaseURL)|\.V "|if \.Admin|\.Post\.(Eyebrow|Dek|Title|Published)\b' theme/templates/*.html` finds nothing: every old page field, helper and admin fragment was replaced.
- [ ] `go.work` exists, is ignored (`git check-ignore go.work` prints it) and lists `.` and `../blogllermo`.
- [ ] `theme_test.go` exists, the old Go files are gone and `main.go` is replaced.
- [ ] `cd ~/c/dev_grillermo_com && go vet ./... && go test ./...` prints `ok  devgrillermo` (Task 9 Step 3).
- [ ] `git log --oneline -1` on `blogllermo` shows "Run on blogllermo: theme folder" and `git status --short` is empty (`go.work` is ignored).

Self-review items this piece is responsible for (from the master plan's "Self-review against the spec"):

- Theme = folder in the blog repo, theme.yml, overridable controls, `bl-*` classes, `--bl-*` variables, `bl:*` events: the dev side of it (Task 8: `theme/`, `admin.css` mapping `--bl-*`, `admin.js` on `bl:*` events).
- Pinned version + local go.work: the `go.work` half (Task 8); the pinned `require` is Task 15 (part 07).
- No visible change for visitors: the templates here are what Task 12 (part 07) byte-compares; `theme_test.go` already asserts visitors get no `data-bl-` or `_bl/` markup.

## Notes for the coordinator

- **Builds green.** Task 9 leaves `migrate-to-blogllermo` out of `main.go`, so the branch builds and is committed at the end of this piece. Task 10 (part 07) adds `migrate.go` and registers the command.
- **Commits on the `blogllermo` branch only.** dev_grillermo_com is a production service (git-sync deploys from `main`); the commit in Task 9 comes after its tests pass, and `main` is untouched until Task 15. `go.work` is never committed.
- **Depends on blogllermo's exact theme API from parts 04/05**: the control names and markup in `theme/controls.html`, the `field`/`placeholder`/`editable`/`postAttrs` funcs, `theme.Page`, `Theme.Loc`, `Theme.Config.Site`, the feed's `x` func and `FeedEntry.Content`, and `blogllermo.Site`/`Command`/`Run` from Task 7. Any rename there breaks this piece's templates and `main.go`.
- **Byte-identical output is only checked later** (Task 12, part 07). The whitespace in the layout.html replacements (real tabs, `{{-` trimming) and in `controls.html` (part 04) must match exactly; a mismatch shows up only in the byte comparison.
- **dev's go.mod** is not touched here (decision 5). In workspace mode blogllermo resolves through `go.work`; the deps that only the deleted files used (e.g. goldmark, x/net) stay in `go.mod` until a `go mod tidy` in part 07.
- **Class names change for the admin only** (`.nav-new`→`.bl-new`, `.composer`→`.bl-composer`, `.publish-btn`→`.bl-publish`, `.add-field`→`.bl-chip`, `is-placeholder`→`bl-placeholder`, `data-field`→`data-bl-field`); styling for them now comes from blogllermo's `bl-base.css` plus `admin.css`. Rules in `theme/static/style.css` for the old admin classes become dead; the visual check is Task 13 (part 07).
