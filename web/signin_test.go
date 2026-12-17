package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestLoginBodyIsLimited(t *testing.T) {
	ts, _ := testServer(t)
	form := url.Values{"email": {"me@example.com"}, "password": {"s3cret"}, "pad": {strings.Repeat("x", 64<<10)}}
	res, err := client(ts).PostForm(ts.URL+"/authz", form)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode == http.StatusSeeOther {
		t.Fatal("a sign-in form over 64 KiB was read")
	}
	delete(form, "pad")
	if res, err := client(ts).PostForm(ts.URL+"/authz", form); err != nil || res.StatusCode != http.StatusSeeOther {
		t.Fatalf("normal sign-in: %v %v", err, res)
	}
}
