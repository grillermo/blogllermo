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

A directory pattern skips files starting with `_` or `.`, and partials must be
named `templates/_*.html`, so once the theme has one, embed them too
(`//go:embed theme theme/templates/_*.html`) or use `//go:embed all:theme`;
without that the built binary says "no such template" while `-dev` works.

`blog serve` runs the site; `blog serve -dev` reloads `./theme` from disk on
every request while you work on it (except `site.timezone`, which the
database is opened with: restart after changing it). Environment: `ADDR`, `DB_PATH`
(default `data/blog.db`), `UPLOADS_DIR` (default `uploads`), `ADMIN_EMAIL`,
`ADMIN_PASSWORD`, `SESSION_SECRET`, `BASE_URL`, `THEME_DIR`.
The session cookie is `Secure`, so signing in locally over
`http://127.0.0.1` needs a browser that accepts Secure cookies there (Chrome,
Firefox; not Safari).

Uploaded images are saved as `UPLOADS_DIR/YYYY/MM/<name>-<6 hex>.<ext>` (JPEG,
PNG, GIF, WebP, AVIF; at most `site.upload_max_mb`, default 20) and served at
`/uploads/…`. The app serves them itself, but in production let the web server
answer `/uploads/*` from that folder (Caddy: `handle_path /uploads/*` with
`root` and `file_server`, plus `Cache-Control: public, max-age=31536000, immutable`).
Keep the folder out of git and in your backups.

## A theme

```
theme/theme.yml        site, fields, routes, editor files
theme/templates/       layout.html ({{define "layout"}}), post.html, authz.html,
                       404.html, one per list route, term.html when routes.taxonomy is set,
                       feed.xml when site.feed is set,
                       _*.html partials (and overrides of bl/* controls)
theme/static/          served at /<name>; asset "style.css" adds ?v=<hash>
```

Fields (`fields:` in theme.yml) are `text`, `longtext`, `image` (an upload or a
URL) or `taxonomy` (categories, tags: a list of terms). A taxonomy gets a page
per term with `routes.taxonomy: {tags: /tags/{term}/}`, drawn by `term.html`.

Page data: `.Site`, `.Path`, `.Admin`, `.Post` (`.Field "name"`, `.Terms "tags"`,
`.URL`, `.PublishedAt`, `.UpdatedAt`, `.ReadingMin`, `.Draft`), `.Posts`,
`.Term` (term pages: `.Name`, `.Slug`, `.Taxonomy`), `.Blocks`, `.TOC`,
`.Next`, `.Error`.

Functions: `asset`, `editable . "field"` (attributes making an element its
field's editor), `postAttrs .` (on the element around a post), `field . "name"`
(data for `bl/chip` and `bl/image-field`), `terms . "tags"` (data for
`bl/terms` and `bl/term-picker`), `termURL` (a term's page), `placeholder .`.

Editor controls, each empty for visitors: `{{template "bl/head" .}}`,
`bl/scripts`, `bl/new-post`, `bl/admin-menu`, `bl/chip`, `bl/publish`,
`bl/composer` (drop or paste images into it), `bl/term-picker`, `bl/image-field`.
`bl/terms` shows a post's terms to everyone (as `<span class="terms">` links)
and is what the editor redraws after a change. Style the controls with the
`bl-*` classes and `--bl-*` variables (see `assets/bl-base.css`); react to edits
in the theme's editor JS with the `bl:*` events documented at the top of
`assets/blogllermo.js`.

## Tests

```bash
go test ./...
```
