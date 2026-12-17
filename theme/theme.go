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
	"slices"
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
	Lists        map[string]List    // exact path -> list page
	Taxonomies   map[string]Pattern // taxonomy field -> its term page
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
	switch n := t.Config.Site.UploadMaxMB; {
	case n < 0:
		return nil, fmt.Errorf("theme.yml: site.upload_max_mb is %d; use a positive number of MB", n)
	case n == 0:
		t.Config.Site.UploadMaxMB = 20
	}
	t.Config.Site.BaseURL = strings.TrimRight(cfg.Site.BaseURL, "/")
	if err := t.loadStatic(fsys); err != nil {
		return nil, err
	}
	names := []string{"post", "authz", "404"}
	for _, l := range cfg.Routes.Lists {
		names = append(names, l.Template)
	}
	if len(t.Taxonomies) > 0 {
		names = append(names, "term")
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
		if !slices.Contains(fieldTypes, f.Type) {
			return fmt.Errorf("theme.yml: field %q: type %q is not one of %s", name, f.Type, strings.Join(fieldTypes, ", "))
		}
		if f.Role != "" && !fieldRoles[f.Role] {
			return fmt.Errorf("theme.yml: field %q: role %q is not one of title, summary", name, f.Role)
		}
		if f.Role != "" && f.Type != "text" && f.Type != "longtext" {
			return fmt.Errorf("theme.yml: field %q: role %s needs type text or longtext", name, f.Role)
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
	if t.Post, err = ParsePattern(r.Post, "slug"); err != nil {
		return fmt.Errorf("theme.yml: routes.post: %w", err)
	}
	if !t.Post.HasVar() {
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
		from, err := ParsePattern(rd.From, "slug")
		if err != nil {
			return fmt.Errorf("theme.yml: routes.redirects[%d].from: %w", i, err)
		}
		to, err := ParsePattern(rd.To, "slug")
		if err != nil {
			return fmt.Errorf("theme.yml: routes.redirects[%d].to: %w", i, err)
		}
		if to.HasVar() && !from.HasVar() {
			return fmt.Errorf("theme.yml: routes.redirects[%d]: to has {slug} but from does not", i)
		}
		t.Redirects = append(t.Redirects, RedirectRule{From: from, To: to})
	}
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
			ref := FieldRef{Page: p, Name: name, Label: t.label(name)}
			if p.Post != nil {
				ref.Value = p.Post.Field(name)
			}
			return ref
		},
		// terms is the data for {{template "bl/terms" (terms . "tags")}} and bl/term-picker.
		"terms":   t.termsRef,
		"termURL": t.TermURL,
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
