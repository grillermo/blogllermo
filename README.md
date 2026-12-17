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
every request while you work on it (except `site.timezone`, which the
database is opened with: restart after changing it). Environment: `ADDR`, `DB_PATH`
(default `data/blog.db`), `ADMIN_EMAIL`, `ADMIN_PASSWORD`, `SESSION_SECRET`,
`BASE_URL`, `THEME_DIR`.
The session cookie is `Secure`, so signing in locally over
`http://127.0.0.1` needs a browser that accepts Secure cookies there (Chrome,
Firefox; not Safari).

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
