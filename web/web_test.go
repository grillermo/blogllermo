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
	return testServerIn(t, "../testdata/theme")
}

// testServerIn is testServer with the theme in dir.
func testServerIn(t *testing.T, dir string) (*httptest.Server, *store.Store) {
	t.Helper()
	th, err := theme.Load(os.DirFS(dir))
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
	a.failDelay = 0 // fast tests; the delay itself does not change any answer
	s := New(Options{Store: st, Auth: a, Theme: func() (*theme.Theme, error) { return th, nil }, UploadsDir: t.TempDir()})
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
	if res.StatusCode != 200 || res.Header.Get("Cache-Control") != "public, max-age=31536000, immutable" || !strings.Contains(body, "bl:block-saved") || !strings.Contains(body, "[data-bl-term-picker]") || !strings.Contains(body, "[data-bl-image-field]") {
		t.Fatalf("%s: %d %v", src, res.StatusCode, res.Header)
	}
}
