# blogllermo: a shared blog engine with on-page editing and themes

Date: 2026-12-16
Repos: ~/c/blogllermo (engine, github.com/grillermo/blogllermo), ~/c/dev_grillermo_com
(dev.grillermo.com), ~/c/blog_grillermo_com (blog.grillermo.com)

## Goal

One Go engine, blogllermo, runs both blogs. It provides what dev.grillermo.com has today (sign-in,
on-page editing of posts, Markdown composer, drafts, publish, revisions) plus categories, tags and
image upload. Each blog keeps its own HTML, markup and CSS by implementing a theme: blogllermo provides
routes, endpoints, JavaScript and template helpers; the theme provides templates and styling.

blog.grillermo.com moves off Astro and Node to this engine; its 872 WordPress-era Markdown posts move
into SQLite and every live URL keeps working.

## Current state (2026-12-16)

- dev.grillermo.com: Go app (~2,000 lines: store.go, server.go, auth.go, blocks.go, markdown.go,
  importer.go), SQLite at data/blog.db, templates and static/edit.js + edit.css embedded. Caddy :7080
  proxies to 127.0.0.1:7081; git-sync runs ./activate, which rebuilds via ./serve.
- blog.grillermo.com: Astro 6 static build in astro/, served by astro/server.cjs (serve-handler, IP
  banning, GeoIP logging) on :4321. The Cloudflare tunnel (~/c/server/routes.yml) points at
  localhost:4321 directly, not through Caddy.
- Posts: 872 files in astro/src/content/blog/, frontmatter title, pubDate, wpId, categories (297 posts),
  updatedDate (32), heroImage (2), no description, no tags. Bodies: 710 HTML with <br /> breaks,
  84 with <p> paragraphs, 152 plain text with blank-line paragraphs. Dated 2005–2026.
- Live URLs (checked 2026-12-16): 200 for /, /blog/, /blog/<slug>/, /category/<c>/, /journal, /about,
  /styleguide, /rss.xml, /sitemap-index.xml; /<slug> → /blog/<slug>/ 301. /posts/<slug> and
  /tags/<t> already 404 and are not carried over.

## Architecture

blogllermo is a Go library (approach A). Each blog repo has a ~20-line main.go:

```go
//go:embed theme
var themeFS embed.FS

func main() { blogllermo.Run(blogllermo.Site{Theme: themeFS}) }
```

`Site` also accepts extra Go handlers (escape hatch for anything the config cannot express).
Blogs pin blogllermo by version tag in go.mod (`v0.x.y`); a go.work in ~/c (not committed in either
blog) points both blogs at the local ~/c/blogllermo during development. The binary keeps dev's
commands: `serve`, plus one-off migration commands per phase.

Flags/env: ADDR, DB_PATH (default data/blog.db), UPLOADS_DIR (default uploads/), ADMIN_EMAIL,
ADMIN_PASSWORD, and `-dev`, which loads the theme from disk on every request instead of the embedded
copy (no live browser reload).

### Package layout (blogllermo)

- `store/`: SQLite schema, numbered migrations (PRAGMA user_version), posts, fields, terms, blocks,
  revisions.
- `theme/`: loads and validates theme.yml and templates; the `bl` helper FuncMap; default editor
  control templates (bl/composer, bl/chips, bl/terms, bl/term-picker, bl/image-field, bl/publish,
  bl/admin-menu).
- `web/`: routes from theme.yml, page rendering, feed, sitemap, redirects, static files with content
  hashes, auth (from dev's auth.go), the /api endpoints, uploads.
- `blocks/`: splitting HTML into blocks, Markdown rendering (goldmark), reading time.
- `assets/`: blogllermo.js and bl-base.css (structure only, styled through --bl-* variables).

## Themes

A theme is a folder in the blog repo, embedded in the binary:

```
theme/
  theme.yml
  templates/   layout.html, post.html, page.html, one per list template, 404.html
  static/      style.css, fonts, images, theme.js
```

### theme.yml

```yaml
site:
  title: "blog.grillermo"
  base_url: "https://blog.grillermo.com"
  lang: es
  feed: /rss.xml            # dev: /feed.xml
  upload_max_mb: 20
fields:
  title:       { type: text, role: title }
  description: { type: text, role: summary }
  heroImage:   { type: image }
  updated:     { type: date }
  categories:  { type: taxonomy }
  wpId:        { type: text, hidden: true }
routes:
  post: /blog/{slug}/
  page: /{slug}/
  taxonomy:
    categories: /category/{term}/
  lists:
    /:        { template: home, limit: 1 }
    /blog/:   { template: archive }
    /journal: { template: journal }
  redirects:
    - { from: "/{slug}", to: "/blog/{slug}/" }
```

- Field types: `text`, `longtext`, `image` (upload or URL), `date` (ISO 8601), `taxonomy`.
  Each type has its own editor control. `hidden` fields are stored but never shown or edited.
- Roles tell the engine which field is the title (slug source, <title>, feed entry title) and the
  summary (meta description, feed summary). Only `title` is required.
- Posts and pages share the one field set; a page is a post with kind=page, rendered with
  page.html at the page route, left out of lists, feed and taxonomies.
- Startup validation: an unknown field type, a route without its template, a list template that
  does not exist or a missing title role stops the app at start with an error that names it.

### Templates and helpers

Go html/template. Each page type gets data: `.Site`, `.Post` (post/page), `.Posts` and `.Page`
paging (lists), `.Term` (taxonomy pages), `.Admin`, `.Path`. Helpers in the `bl` namespace:

- Data: `bl.Field .Post "description"`, `bl.Terms .Post "categories"`, `bl.AllTerms "categories"`,
  `bl.Blocks .Post`, `bl.TOC .Post`.
- Links: `bl.URL .Post`, `bl.TermURL "categories" "musica"`, `bl.Asset "style.css"` (hashed URL).
- Formatting: `bl.Date .Post.PublishedAt "2 Jan 2006"`, `bl.ReadingTime .Post`.
- Head: `bl.Head .` writes canonical, Open Graph, feed link and, for the admin only, the editor
  CSS and JS.
- Editing: `bl.Editable "title"` (attributes that make an element editable, empty for visitors),
  `bl.Composer`, `bl.Chips`, `bl.TermPicker "categories"`, `bl.ImageField "heroImage"`,
  `bl.Publish`, `bl.AdminMenu`, `bl.NewPost`. Each renders nothing for visitors.

Editor controls render default markup with `bl-*` classes. A theme replaces any control's markup by
defining a template with the same name, e.g. `{{define "bl/composer"}}…{{end}}`, keeping the
`data-bl-*` attributes the JS needs. Editor look comes from the theme: bl-base.css only lays out
controls and reads --bl-accent, --bl-font-ui, --bl-radius, --bl-bg, --bl-fg, --bl-muted,
--bl-error, which the theme's style.css sets.

A visitor's page contains no data-bl-* attributes, bl-* editor markup, blogllermo.js or bl-base.css.

## Storage

One SQLite file per blog.

```sql
posts      (id, kind TEXT 'post'|'page', slug TEXT UNIQUE, draft INTEGER,
            published_at TEXT, updated_at TEXT, reading_min INTEGER)
fields     (post_id, name, value TEXT, PRIMARY KEY (post_id, name))
terms      (id, taxonomy, slug, name, UNIQUE (taxonomy, slug))
post_terms (post_id, term_id, position, PRIMARY KEY (post_id, term_id))
blocks     (id, post_id, position, html TEXT, markdown TEXT NULL)
revisions  (id, post_id, target TEXT, before TEXT, after TEXT, created_at TEXT)
```

- The engine owns only bookkeeping: slug, kind, draft, published_at, updated_at, reading_min, blocks.
  Every content field is a row in fields. Adding a field to theme.yml needs no migration; a field
  removed from theme.yml keeps its values, unshown.
- A draft's slug follows its title field until Publish; then it never changes.
- Terms: typing a new name in the picker creates the term (slug derived from the name). A term with
  no posts disappears from lists but stays in the table.
- Revisions: target is `block:<id>`, `field:<name>`, `terms:<taxonomy>` or `publish`.
- Slugs are stored exactly as the URL segment served today, including percent-encoded WordPress-era
  ones (e.g. %e2%99%aathis-is-the-comeback%e2%99%ab).
- Uploads are files only, no table: `uploads/YYYY/MM/<sanitised-name>-<6 hex>.<ext>`, original bytes,
  images only (checked by content sniffing), size limit from theme.yml. In production Caddy serves
  /uploads/*; the Go app serves it too, for local development.

## Editing API

All endpoints require the admin session cookie (401 otherwise) and a same-origin request (Origin or
Sec-Fetch-Site; 403 otherwise). Posts are addressed by id.

```
POST   /api/posts                        {kind}          new draft → {id, url}
PUT    /api/posts/{id}/fields/{name}     {value}         → {html?, post}
PUT    /api/posts/{id}/terms/{taxonomy}  {names: [...]}  creates missing terms → {html, post}
GET    /api/terms/{taxonomy}?q=                          autocomplete
POST   /api/posts/{id}/blocks            {markdown}      appends a block → {id, html, post}
GET    /api/blocks/{id}                                  → {html, markdown}
PUT    /api/blocks/{id}                  {html|markdown} empty deletes → {html, post}
DELETE /api/blocks/{id}
POST   /api/posts/{id}/publish                           → {url, post}
POST   /api/uploads                      multipart       → {url}
```

`post` in a response is `{id, slug, url, readingMin}`. HTML in a response is rendered on the server
through the theme's templates (the block, or the bl/terms fragment), so the JS never builds markup.
Sign-in stays as in dev: /authz with ADMIN_EMAIL and ADMIN_PASSWORD from .env.

Not in v1: unpublishing, deleting a whole post, reordering blocks.

## blogllermo.js

Served only to the admin; starts itself and finds `data-bl-*` elements. Behaviour carried over from
dev's edit.js: HTML blocks edit in place (contenteditable); Markdown blocks reopen their source;
clicking outside saves, Esc cancels, Cmd/Ctrl+Enter saves, Enter splits a paragraph, clearing a block
deletes it; the composer appends Markdown; chips reveal empty fields; Publish; a warning before
leaving with unsaved edits. New: the term picker (chips plus an input with autocomplete), image fields
(upload or paste a URL), and dropping or pasting an image into the composer, which uploads it and
inserts `![](/uploads/…)` at the cursor.

Events, dispatched on `document` with data in `event.detail`:

| event | detail |
|---|---|
| bl:block-saved, bl:block-added, bl:block-deleted | {id, html, post} |
| bl:field-saved | {name, value, post} |
| bl:terms-saved | {taxonomy, terms, post} |
| bl:post-published | {url, post} |
| bl:error | {message, target} |

`window.blogllermo.api` exposes the API calls for themes that build their own controls.
dev's table-of-contents refresh moves from edit.js into dev's theme.js, listening to bl:block-*.

Errors: a failed save keeps the typed text, leaves the editor open, adds `.bl-has-error` to the
control and fires bl:error.

## Migrations

### dev.grillermo.com (phase 1)

`./blog migrate-to-blogllermo` copies data/blog.db to data/blog.db.bak-<date>, then rewrites it into
the blogllermo schema: title, eyebrow and dek move to fields; published becomes published_at;
blocks and revisions carry over. Check: every post page, signed out, renders the same bytes before
and after.

### blog.grillermo.com (phase 3)

`go run ./cmd/import-astro` in blog_grillermo_com:

1. Builds the Astro site one last time and reads each post's rendered `.prose` content from
   dist/blog/<slug>/index.html. The rendered output is the reference, not the Markdown source.
2. Splits it into blocks: each top-level element is a block; a <p> containing two consecutive <br>
   (whitespace allowed between) is split there into separate <p> blocks; a single <br> stays inside
   its paragraph. Images, embeds and inline styles are copied unchanged.
3. Maps fields: title → title; pubDate → published_at (time kept); updatedDate → updated;
   heroImage → heroImage; categories → terms (name = slug, as shown today); wpId → hidden wpId.
4. Automatic check, all 872 posts: old vs new rendered HTML have the same whitespace-normalised text,
   the same count of paragraph breaks plus single <br>, and the same img/iframe sources. A failing
   post is listed and not imported until the splitter is fixed.
5. Sonnet review: 18 posts (2%), random but stratified by body style (br / p / plain text) and by
   year. With the new app running locally, Sonnet subagents (one or two posts each) take
   screenshots of the live and local pages through the chrome-devtools CLI, compare text, and report
   pass/fail with each difference (lost breaks, merged paragraphs, broken markup, unreadable text).
   Any fail: fix the splitter, rerun steps 4 and 5.

### Cutover (macmini)

1. Run the import and the check.
2. Start the Go app on :4321 through blog_grillermo_com's ./serve (replacing node server.cjs).
3. Add a Caddy block for blog.grillermo.com: /uploads/* from ~/c/blog_grillermo_com/uploads, the rest
   proxied to :4321. Add /uploads/* to dev's :7080 block too (phase 2).
4. Repoint the tunnel to the Caddy port with the cloudflare-routes skill.
5. Request every live URL from "Current state" and expect the same status codes.
6. In a later commit, delete astro/, wordpress/, migrate.js, the GeoLite database and the banning code.

Rollback: point the tunnel back at the Node server, which stays installed until step 6.

## Testing

blogllermo (`go test ./...`):
- store: migrations, fields, terms, revisions, drafts, publish (temporary SQLite files);
- theme loading: each invalid theme.yml fails at startup with an error naming the problem;
- routes: lists, taxonomy pages, redirects, feed, sitemap, against a test theme in testdata/;
- API: 401 signed out, 403 cross-origin, and the expected result for each endpoint; uploads with wrong
  types and oversized files;
- rendering: a signed-out page has no data-bl-*, no bl-* editor markup and no editor assets.
- blogllermo.js: a chrome-devtools CLI script on the test theme covering block editing, composer,
  chips, term picker, image field, image drop, publish and an error path (run by hand, not in CI).

Each blog: golden HTML tests of a few real pages signed out, so an engine upgrade that changes what
visitors see fails that blog's build. dev keeps its existing tests, adapted.

Releases: blogllermo is tagged v0.x.y; each blog bumps with `go get github.com/grillermo/blogllermo@vX`
in its own commit. Both blogs are production services: their commits land only after their tests
pass.

## Phases

Each phase gets its own implementation plan and leaves both sites working.

1. Extract the engine from dev, no visible change: blogllermo store, auth, API, blogllermo.js, theme
   loading and helpers; dev's theme; dev's database migration and byte comparison.
2. Categories, tags, images: terms, term picker, image fields, uploads, Caddy /uploads/* for dev;
   dev's theme declares tags.
3. blog.grillermo.com: its theme ported from the Astro components (same HTML and CSS), the importer
   and its checks, the Sonnet review, cutover, then removing Astro.

## Phase 1 refinements (2026-12-16, from compiling the phase 1 plan)

- Go templates cannot call namespaced helpers like bl.Field, so the theme API is: data through
  .Post.Field "name", .Post.URL, .Post.PublishedAt, .Blocks, .TOC, .Posts; template functions asset,
  editable, postAttrs, field, placeholder; editor controls as named templates
  {{template "bl/composer" .}} (bl/head, bl/scripts, bl/new-post, bl/admin-menu, bl/chip, bl/publish,
  bl/composer), overridden by defining the same name in templates/_*.html.
- theme.yml also has site.timezone, site.feed_type (atom|rss) and editor: {css, js}, the theme's
  admin-only files. Page templates set <title> and the description through {{define}} blocks.
- GET /api/blocks/{id} answers {html, markdown}.
- Redirects whose from has {slug} fire only for a post the visitor can see.
- go.work lives in each blog repo (gitignored), not in ~/c.
- The session cookie is bl_session.

## Decisions

1. blog.grillermo.com retires Astro and its Node server; it runs on the Go engine.
   Why: on-page editing needs a server and a database; a static build cannot provide it.
2. Posts live in SQLite (like dev today), not in Markdown files in git; edits are kept in revisions.
3. The 872 WordPress-era posts are split into paragraph blocks, editable in place (option a).
   A migration script converts them; afterwards Sonnet subagents review a 2% sample of posts
   to confirm they stay readable with the same line breaks.
4. blogllermo supports categories, tags and image upload. Uploaded images are served by Caddy
   (~/c/server/Caddyfile), not by the Go app.
5. The banning / GeoIP logic in astro/server.cjs is dropped.
6. The engine lives in the existing empty repo ~/c/blogllermo.
7. Order: first extract the engine from dev_grillermo_com (dev runs on it with no visible change),
   then port blog.grillermo.com.
8. blog.grillermo.com gets a Caddy block (serves /uploads/* from disk, proxies the rest to the app);
   its Cloudflare tunnel route moves from localhost:4321 to that Caddy port.
9. Uploads are stored in uploads/ in each blog's repo (gitignored, next to data/blog.db).
10. Uploads are stored as the original file only; no resizing or format conversion.
11. dev.grillermo.com gets the new features too (categories, tags, uploads).
12. Themes: editor UI follows each blog's own fonts and colours. blogllermo provides the endpoints,
    the JavaScript functions and common helpers (links, categories, tags, ...); each blog implements
    a theme by importing them and styling the markup.
26. Section 5 (testing, releases by tag, three phases) approved.
