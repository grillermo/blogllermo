package web

import (
	"net/http"
	"testing"
)

func TestImageFieldValues(t *testing.T) {
	ts, st := testServer(t)
	c := signIn(t, ts)
	for value, want := range map[string]int{
		"/uploads/2026/12/a-1b2c3d.png": http.StatusOK,
		"https://example.org/a.png":     http.StatusOK,
		"":                              http.StatusOK,
		"javascript:alert(1)":           http.StatusUnprocessableEntity,
		"/etc/passwd":                   http.StatusUnprocessableEntity,
		"/uploads/../t.db":              http.StatusUnprocessableEntity,
		"ftp://example.org/a.png":       http.StatusUnprocessableEntity,
	} {
		if code, _ := send(t, c, "PUT", ts.URL+"/api/posts/1/fields/cover", `{"value":"`+value+`"}`); code != want {
			t.Errorf("%q: %d, want %d", value, code, want)
		}
	}
	// A refused value leaves the field as it was.
	send(t, c, "PUT", ts.URL+"/api/posts/1/fields/cover", `{"value":"https://example.org/b.png"}`)
	send(t, c, "PUT", ts.URL+"/api/posts/1/fields/cover", `{"value":"javascript:alert(1)"}`)
	if p, _ := st.PostBySlug("hello"); p.Field("cover") != "https://example.org/b.png" {
		t.Fatalf("cover %q", p.Field("cover"))
	}
}
