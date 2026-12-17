package web

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTermPages(t *testing.T) {
	ts, st := testServer(t)
	hello, _ := st.PostBySlug("hello")
	st.SetTerms(hello.ID, "tags", []string{"Go"})
	d, _ := st.CreateDraft("post", "title")
	st.SetTerms(d.ID, "tags", []string{"Go", "Secret plans"})
	anon := client(ts)
	res, body := get(t, anon, ts.URL+"/tags/go/")
	if res.StatusCode != 200 || !strings.Contains(body, "<h1>Tagged Go</h1>") || !strings.Contains(body, `<a href="/hello/">Hello</a>`) ||
		!strings.Contains(body, "<title>Go · Test blog</title>") || strings.Contains(body, "Untitled") {
		t.Fatalf("term page: %d\n%s", res.StatusCode, body)
	}
	for _, path := range []string{"/tags/secret-plans/", "/tags/nope/", "/tags/go"} {
		if res, _ := get(t, anon, ts.URL+path); res.StatusCode != http.StatusNotFound {
			t.Errorf("%s: %d", path, res.StatusCode)
		}
	}
	if _, body := get(t, anon, ts.URL+"/hello/"); !strings.Contains(body, `<a href="/tags/go/" rel="tag">Go</a>`) {
		t.Fatalf("post page lacks its tag:\n%s", body)
	}
	c := signIn(t, ts)
	if res, body := get(t, c, ts.URL+"/tags/secret-plans/"); res.StatusCode != 200 || !strings.Contains(body, "Untitled") {
		t.Fatalf("admin term page: %d\n%s", res.StatusCode, body)
	}
}

// Taxonomies whose term pages overlap are tried in name order, every time.
func TestOverlappingTaxonomies(t *testing.T) {
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS("../testdata/theme")); err != nil {
		t.Fatal(err)
	}
	yml, _ := os.ReadFile(filepath.Join(dir, "theme.yml"))
	s := strings.Replace(string(yml), "  tags: { type: taxonomy, label: tags }", "  tags: { type: taxonomy, label: tags }\n  categories: { type: taxonomy }", 1)
	s = strings.Replace(s, "    tags: /tags/{term}/", "    tags: /tags/{term}/\n    categories: /tags/{term}/", 1)
	if err := os.WriteFile(filepath.Join(dir, "theme.yml"), []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
	ts, st := testServerIn(t, dir)
	hello, _ := st.PostBySlug("hello")
	st.SetTerms(hello.ID, "tags", []string{"Go"})
	st.SetTerms(hello.ID, "categories", []string{"GO"})
	anon := client(ts)
	for range 20 {
		if _, body := get(t, anon, ts.URL+"/tags/go/"); !strings.Contains(body, "<h1>Tagged GO</h1>") {
			t.Fatalf("not the categories term:\n%s", body)
		}
	}
}

func suggestions(out map[string]any) []string {
	var names []string
	for _, t := range out["terms"].([]any) {
		names = append(names, t.(map[string]any)["name"].(string))
	}
	return names
}

func TestTermsAPI(t *testing.T) {
	ts, st := testServer(t)
	anon := client(ts)
	if code, _ := send(t, anon, "PUT", ts.URL+"/api/posts/1/terms/tags", `{"names":["Go"]}`); code != http.StatusUnauthorized {
		t.Fatalf("anonymous PUT: %d", code)
	}
	if code, _ := send(t, anon, "GET", ts.URL+"/api/terms/tags?q=g", ""); code != http.StatusUnauthorized {
		t.Fatalf("anonymous GET: %d", code)
	}
	c := signIn(t, ts)
	code, out := send(t, c, "PUT", ts.URL+"/api/posts/1/terms/tags", `{"names":["Go","Bases de datos"," go "]}`)
	want := `<span class="terms" data-bl-terms="tags"><a href="/tags/go/" rel="tag">Go</a>, <a href="/tags/bases-de-datos/" rel="tag">Bases de datos</a></span>`
	if code != 200 || out["html"] != want || post(out)["url"] != "/hello/" {
		t.Fatalf("PUT: %d %v", code, out)
	}
	if terms := out["terms"].([]any); len(terms) != 2 || terms[1].(map[string]any)["url"] != "/tags/bases-de-datos/" {
		t.Fatalf("terms %v", out["terms"])
	}
	if p, _ := st.PostBySlug("hello"); len(p.Terms("tags")) != 2 {
		t.Fatalf("stored %v", p.Terms("tags"))
	}
	// The same list again answers the same.
	if code, again := send(t, c, "PUT", ts.URL+"/api/posts/1/terms/tags", `{"names":["Go","Bases de datos"]}`); code != 200 || again["html"] != want || len(again["terms"].([]any)) != 2 {
		t.Fatalf("same list: %d %v", code, again)
	}

	// Suggestions: the most used first; by name or folded name.
	d, _ := st.CreateDraft("post", "title")
	st.SetTerms(d.ID, "tags", []string{"Bases de datos"})
	if _, out := send(t, c, "GET", ts.URL+"/api/terms/tags?q=", ""); strings.Join(suggestions(out), "|") != "Bases de datos|Go" {
		t.Fatalf("all: %v", out)
	}
	if _, out := send(t, c, "GET", ts.URL+"/api/terms/tags?q=BAS%C3%89S", ""); strings.Join(suggestions(out), "|") != "Bases de datos" {
		t.Fatalf("folded: %v", out)
	}
	if _, out := send(t, c, "GET", ts.URL+"/api/terms/tags?q=zzz", ""); len(suggestions(out)) != 0 {
		t.Fatalf("no match: %v", out)
	}

	// What is refused.
	many, _ := json.Marshal(map[string]any{"names": strings.Split(strings.Repeat("x,", 51), ",")[:51]})
	long, _ := json.Marshal(map[string]any{"names": []string{strings.Repeat("a", 101)}})
	for _, tc := range []struct{ method, path, body string }{
		{"PUT", "/api/posts/1/terms/dek", `{"names":["x"]}`},
		{"PUT", "/api/posts/1/terms/nope", `{"names":["x"]}`},
		{"GET", "/api/terms/dek?q=x", ""},
		{"PUT", "/api/posts/1/fields/tags", `{"value":"x"}`},
		{"PUT", "/api/posts/1/terms/tags", string(many)},
		{"PUT", "/api/posts/1/terms/tags", string(long)},
		{"PUT", "/api/posts/1/terms/tags", `{"names":["Go","日本語"]}`},
		{"PUT", "/api/posts/1/terms/tags", `{"names":["🎸"]}`},
		{"PUT", "/api/posts/1/terms/tags", `{"names":["++"]}`},
	} {
		if code, _ := send(t, c, tc.method, ts.URL+tc.path, tc.body); code != http.StatusUnprocessableEntity {
			t.Errorf("%s %s: %d", tc.method, tc.path, code)
		}
	}
	// A name with no letter or digit to slug would share "untitled" with any other.
	if _, out := send(t, c, "PUT", ts.URL+"/api/posts/1/terms/tags", `{"names":[" 日本語 "]}`); out["error"] != "Each of the tags needs letters or digits: 日本語." {
		t.Errorf("no letters: %v", out)
	}
	if p, _ := st.PostBySlug("hello"); len(p.Terms("tags")) != 2 {
		t.Errorf("a refused list changed the terms: %v", p.Terms("tags"))
	}
	if code, _ := send(t, c, "PUT", ts.URL+"/api/posts/99/terms/tags", `{"names":["x"]}`); code != http.StatusNotFound {
		t.Errorf("missing post: %d", code)
	}
}
