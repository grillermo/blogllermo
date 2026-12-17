package web

import (
	"strconv"
	"testing"
	"time"
)

func testAuth(t *testing.T) *Auth {
	t.Helper()
	a, err := NewAuth("me@example.com", "s3cret", "")
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestAttemptSweepsStaleEntries(t *testing.T) {
	a := testAuth(t)
	a.fails["192.0.2.1"] = &failures{n: maxFailures, first: time.Now().Add(-lockout - time.Second)}
	a.fails["192.0.2.2"] = &failures{n: 1, first: time.Now()}
	if !a.attempt("192.0.2.3") {
		t.Fatal("refused")
	}
	if _, ok := a.fails["192.0.2.1"]; ok {
		t.Fatal("stale entry kept")
	}
	if _, ok := a.fails["192.0.2.2"]; !ok {
		t.Fatal("fresh entry dropped")
	}
}

func TestAttemptBucketsIPv6By64(t *testing.T) {
	a := testAuth(t)
	for range maxFailures {
		if !a.attempt("2001:db8:1:2::1") {
			t.Fatal("refused too early")
		}
	}
	if a.attempt("2001:db8:1:2:ffff::9") {
		t.Fatal("another address in the same /64 was let in")
	}
	if !a.attempt("2001:db8:1:3::1") {
		t.Fatal("a different /64 was refused")
	}
	if !a.attempt("192.0.2.1") || !a.attempt("192.0.2.2") {
		t.Fatal("IPv4 addresses must count apart")
	}
	a.clearFailures("2001:db8:1:2::7")
	if !a.attempt("2001:db8:1:2::1") {
		t.Fatal("clearing the /64 did not let it in again")
	}
	for in, want := range map[string]string{
		"192.0.2.1":        "192.0.2.1",
		"::ffff:192.0.2.1": "192.0.2.1",
		"2001:db8::1":      "2001:db8::/64",
		"fe80::1%eth0":     "fe80::/64",
		"not an ip":        "not an ip",
	} {
		if got := bucket(in); got != want {
			t.Errorf("bucket(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestAttemptGlobalCap(t *testing.T) {
	a := testAuth(t)
	for i := range maxTotalFailures {
		if !a.attempt("198.51.100." + strconv.Itoa(i/maxFailures)) {
			t.Fatalf("refused at failure %d", i+1)
		}
	}
	if a.attempt("203.0.113.1") {
		t.Fatal("a fresh address got in past the global cap")
	}
	// Once those failures age out, sign-in opens again.
	for _, f := range a.fails {
		f.first = time.Now().Add(-lockout - time.Second)
	}
	if !a.attempt("203.0.113.1") {
		t.Fatal("still refused after the window passed")
	}
}
