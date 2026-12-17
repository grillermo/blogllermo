package web

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/grillermo/blogllermo/theme"
)

func TestSafeNext(t *testing.T) {
	for in, want := range map[string]string{
		"/\t/evil.com":  "/",
		"/%09/evil.com": "/%09/evil.com", // escaped: stays a path on this site
		"/\\x":          "/",
		"/\x7f/x":       "/",
		"https://x":     "/",
		"//evil.com":    "/",
		"evil.com":      "/",
		"":              "/",
		"/ok?a=b":       "/ok?a=b",
	} {
		if got := safeNext(in); got != want {
			t.Errorf("safeNext(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLoginTabRedirectStaysLocal(t *testing.T) {
	ts, _ := testServer(t)
	res, err := client(ts).PostForm(ts.URL+"/authz", url.Values{"email": {"me@example.com"}, "password": {"s3cret"}, "next": {"/\t/evil.com"}})
	if err != nil || res.StatusCode != http.StatusSeeOther || res.Header.Get("Location") != "/" {
		t.Fatalf("login: %v %v", err, res)
	}
}

func TestSuccessfulSignInClearsFailures(t *testing.T) {
	ts, _ := testServer(t)
	c := client(ts)
	fail := func() int {
		res, _ := c.PostForm(ts.URL+"/authz", url.Values{"email": {"me@example.com"}, "password": {"nope"}})
		return res.StatusCode
	}
	for range maxFailures - 1 {
		fail()
	}
	signIn(t, ts)
	for i := range maxFailures {
		if code := fail(); code != http.StatusUnauthorized {
			t.Fatalf("failure %d after a good sign-in: %d", i+1, code)
		}
	}
}

func TestParallelLoginsCannotPassTheLimit(t *testing.T) {
	ts, _ := testServer(t)
	var mu sync.Mutex
	var wg sync.WaitGroup
	codes := map[int]int{}
	for range 3 * maxFailures {
		wg.Go(func() {
			res, err := client(ts).PostForm(ts.URL+"/authz", url.Values{"email": {"me@example.com"}, "password": {"nope"}})
			if err != nil {
				t.Error(err)
				return
			}
			mu.Lock()
			codes[res.StatusCode]++
			mu.Unlock()
		})
	}
	wg.Wait()
	if codes[http.StatusUnauthorized] != maxFailures || codes[http.StatusTooManyRequests] != 2*maxFailures {
		t.Fatalf("codes: %v", codes)
	}
}

func TestTamperedSessionIsAnonymous(t *testing.T) {
	ts, _ := testServer(t)
	a, _ := NewAuth("me@example.com", "s3cret", "") // same key as the server's
	future := time.Now().Add(time.Hour).Unix()
	past := time.Now().Add(-time.Hour).Unix()
	f, p := strconv.FormatInt(future, 10), strconv.FormatInt(past, 10)
	for name, value := range map[string]string{
		"bad signature": f + "." + a.sign(future+1),
		"past expiry":   p + "." + a.sign(past),
		"no dot":        f + a.sign(future),
		"other secret":  f + "." + func() string { o, _ := NewAuth("me@example.com", "other", ""); return o.sign(future) }(),
	} {
		req, _ := http.NewRequest("PUT", ts.URL+"/api/blocks/1", strings.NewReader(`{"html":"<p>x</p>"}`))
		req.AddCookie(&http.Cookie{Name: sessionCookie, Value: value})
		res, err := ts.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s: %d", name, res.StatusCode)
		}
	}
	// The control: a correctly signed cookie works.
	req, _ := http.NewRequest("GET", ts.URL+"/api/blocks/1", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: f + "." + a.sign(future)})
	if res, err := ts.Client().Do(req); err != nil || res.StatusCode != http.StatusOK {
		t.Fatalf("valid cookie: %v %v", err, res)
	}
}

func TestThemeErrorIsNotShown(t *testing.T) {
	a, _ := NewAuth("me@example.com", "s3cret", "")
	s := New(Options{Auth: a, Theme: func() (*theme.Theme, error) { return nil, errors.New("open /srv/secret/theme.yml: denied") }})
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	if w.Code != http.StatusInternalServerError || strings.Contains(w.Body.String(), "secret") || !strings.Contains(w.Body.String(), "Internal Server Error") {
		t.Fatalf("%d %q", w.Code, w.Body.String())
	}
}
