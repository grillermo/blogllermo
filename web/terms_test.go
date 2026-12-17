package web

import (
	"net/http"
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
