package web

import (
	"net/http"
	"testing"
)

func TestAdminRedirectsAreNotCached(t *testing.T) {
	ts, _ := testServer(t)
	c := signIn(t, ts)
	if code, out := send(t, c, "POST", ts.URL+"/api/posts", `{"kind":"post"}`); code != http.StatusOK || out["url"] != "/untitled/" {
		t.Fatalf("new post: %d %v", code, out)
	}
	res, _ := get(t, c, ts.URL+"/untitled")
	if res.StatusCode != http.StatusMovedPermanently || res.Header.Get("Location") != "/untitled/" || res.Header.Get("Cache-Control") != "private, no-store" {
		t.Fatalf("admin: %d %v", res.StatusCode, res.Header)
	}
	if res, _ := get(t, client(ts), ts.URL+"/untitled"); res.StatusCode != http.StatusNotFound {
		t.Fatalf("visitor: %d", res.StatusCode)
	}
}
