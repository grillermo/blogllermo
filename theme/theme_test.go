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
	if th.Config.Site.UploadMaxMB != 1 {
		t.Fatalf("upload_max_mb %d", th.Config.Site.UploadMaxMB)
	}
	m := testTheme(t)
	m["theme.yml"].Data = []byte(strings.Replace(string(m["theme.yml"].Data), "  upload_max_mb: 1\n", "", 1))
	if th, err := Load(m); err != nil || th.Config.Site.UploadMaxMB != 20 {
		t.Fatalf("default upload_max_mb: %v", err)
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
		"unknown type":                   {"theme.yml", "dek: { type: text", "dek: { type: html", `field "dek": type "html"`},
		"no title":                       {"theme.yml", "role: title", "role: summary", "role summary"},
		"unknown key":                    {"theme.yml", "lang: en", "langu: en", "langu"},
		"bad pattern":                    {"theme.yml", "post: /{slug}/", "post: /{id}/", "only variable is {slug}"},
		"post needs slug":                {"theme.yml", "post: /{slug}/", "post: /posts/", "needs {slug}"},
		"missing list tpl":               {"theme.yml", "template: home, limit: 1", "template: archive", "templates/archive.html"},
		"missing editor":                 {"theme.yml", "css: admin.css", "css: nope.css", `"nope.css" is not in static/`},
		"template syntax":                {"templates/post.html", "{{.Post.Field \"title\"}}</h1>", "{{.Post.Field \"title\"</h1>", "post.html"},
		"taxonomy route on a text field": {"theme.yml", "tags: /tags/{term}/", "dek: /tags/{term}/", `"dek" is not a field of type taxonomy`},
		"taxonomy route without {term}":  {"theme.yml", "tags: /tags/{term}/", "tags: /tags/{slug}/", "only variable is {term}"},
		"role on a taxonomy":             {"theme.yml", "tags: { type: taxonomy", "tags: { type: taxonomy, role: title", "role title needs type text or longtext"},
		"negative upload size":           {"theme.yml", "upload_max_mb: 1", "upload_max_mb: -1", "site.upload_max_mb"},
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
	p, _ := ParsePattern("/blog/{slug}/", "slug")
	if s, ok := p.Match("/blog/hello/"); !ok || s != "hello" {
		t.Fatal(s, ok)
	}
	for _, miss := range []string{"/blog/hello", "/blog//", "/hello/", "/blog/a/b/"} {
		if _, ok := p.Match(miss); ok {
			t.Fatalf("matched %q", miss)
		}
	}
	if p.Expand("x") != "/blog/x/" || !p.HasVar() {
		t.Fatal(p.Expand("x"))
	}
	if _, err := ParsePattern("blog/{slug}", "slug"); err == nil {
		t.Fatal("pattern without leading slash")
	}
	tp, err := ParsePattern("/category/{term}/", "term")
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := tp.Match("/category/musica/"); !ok || v != "musica" || tp.Expand("x") != "/category/x/" {
		t.Fatal(v, ok, tp.Expand("x"))
	}
	if _, err := ParsePattern("/category/{slug}/", "term"); err == nil || !strings.Contains(err.Error(), "only variable is {term}") {
		t.Fatalf("{slug} where {term} belongs: %v", err)
	}
	if _, err := ParsePattern("/{slug}/{slug}/", "slug"); err == nil {
		t.Fatal("two variables")
	}
	plain, _ := ParsePattern("/index.html", "slug")
	if plain.HasVar() || plain.Expand("x") != "/index.html" {
		t.Fatal("a pattern without its variable")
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

func TestTaxonomyNeedsTermTemplate(t *testing.T) {
	m := testTheme(t)
	delete(m, "templates/term.html")
	if _, err := Load(m); err == nil || !strings.Contains(err.Error(), "templates/term.html") {
		t.Fatalf("got %v", err)
	}
}

func TestTermsControls(t *testing.T) {
	th, err := Load(testTheme(t))
	if err != nil {
		t.Fatal(err)
	}
	post := &store.Post{ID: 3, Slug: "hello", PublishedAt: time.Now(), Fields: map[string]string{"title": "Hello"},
		TermsBy: map[string][]store.Term{"tags": {{Taxonomy: "tags", Slug: "go", Name: "Go"}, {Taxonomy: "tags", Slug: "bases-de-datos", Name: "Bases de datos"}}}}
	render := func(admin bool) string {
		var b bytes.Buffer
		if err := th.Render(&b, "post", &Page{Site: &th.Config.Site, Path: "/hello/", Admin: admin, Post: post}); err != nil {
			t.Fatal(err)
		}
		return b.String()
	}
	visitor := render(false)
	if !strings.Contains(visitor, `<p class="tags">Tags: <span class="terms"><a href="/tags/go/" rel="tag">Go</a>, <a href="/tags/bases-de-datos/" rel="tag">Bases de datos</a></span></p>`) {
		t.Fatalf("visitor:\n%s", visitor)
	}
	admin := render(true)
	for _, want := range []string{`<span class="terms" data-bl-terms="tags">`, `data-bl-term-picker="tags"`, `data-bl-term="Bases de datos"`, `placeholder="+ tags"`, `<template><li class="bl-term-chip" data-bl-term="">`} {
		if !strings.Contains(admin, want) {
			t.Fatalf("admin page lacks %q:\n%s", want, admin)
		}
	}
	post.TermsBy = nil
	if strings.Contains(render(false), `class="tags"`) {
		t.Fatal("a post without tags shows the tags line")
	}
	var b bytes.Buffer
	if err := th.RenderTerms(&b, &Page{Site: &th.Config.Site, Admin: true, Post: post}, "tags"); err != nil || b.String() != `<span class="terms" data-bl-terms="tags"></span>` {
		t.Fatalf("%q %v", b.String(), err)
	}
	if err := th.RenderTerms(&b, &Page{Site: &th.Config.Site, Admin: true, Post: post}, "dek"); err == nil {
		t.Fatal("dek is not a taxonomy")
	}
	if th.TermURL(store.Term{Taxonomy: "tags", Slug: "go"}) != "/tags/go/" || th.TermURL(store.Term{Taxonomy: "other", Slug: "go"}) != "" {
		t.Fatal("TermURL")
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

func TestImageFieldControl(t *testing.T) {
	th, err := Load(testTheme(t))
	if err != nil {
		t.Fatal(err)
	}
	post := &store.Post{ID: 3, Slug: "hello", PublishedAt: time.Now(), Fields: map[string]string{"title": "Hello", "cover": "/uploads/2026/12/sea-1b2c3d.png"}}
	render := func(admin bool) string {
		var b bytes.Buffer
		if err := th.Render(&b, "post", &Page{Site: &th.Config.Site, Path: "/hello/", Admin: admin, Post: post}); err != nil {
			t.Fatal(err)
		}
		return b.String()
	}
	if v := render(false); !strings.Contains(v, `<img class="cover" src="/uploads/2026/12/sea-1b2c3d.png" alt="" />`) || strings.Contains(v, "bl-") {
		t.Fatalf("visitor:\n%s", v)
	}
	admin := render(true)
	for _, want := range []string{`data-bl-image-field="cover"`, `src="/uploads/2026/12/sea-1b2c3d.png"`, `value="/uploads/2026/12/sea-1b2c3d.png"`, `<span data-bl-image-set>Replace</span><input`, `<span data-bl-image-empty hidden>`} {
		if !strings.Contains(admin, want) {
			t.Fatalf("admin page lacks %q:\n%s", want, admin)
		}
	}
	post.Fields["cover"] = ""
	if admin := render(true); !strings.Contains(admin, `<span data-bl-image-empty>+ cover</span><span data-bl-image-set hidden>Replace</span><input`) {
		t.Fatalf("empty image field:\n%s", admin)
	}
	if strings.Contains(render(false), "<img") {
		t.Fatal("visitor sees an empty image")
	}
}
