// Sign-in: one admin account whose email and password come from the
// environment, and a signed, stateless session cookie.
package web

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	sessionCookie = "bl_session"
	sessionTTL    = 30 * 24 * time.Hour
	maxFailures   = 5
	lockout       = 15 * time.Minute
	// maxTotalFailures caps failures across every address within lockout,
	// so an attacker with many addresses is stopped too.
	maxTotalFailures = 50
)

// Auth is a single admin account whose email and password come from the
// environment, and a signed, stateless session cookie.
type Auth struct {
	email, password string
	key             []byte

	// failDelay slows each failed sign-in down; tests set it to 0.
	failDelay time.Duration

	mu    sync.Mutex
	fails map[string]*failures
}

type failures struct {
	n     int
	first time.Time
}

// NewAuth needs the admin email and password; secret may be empty.
func NewAuth(email, password, secret string) (*Auth, error) {
	if email == "" || password == "" {
		return nil, errors.New("ADMIN_EMAIL and ADMIN_PASSWORD must be set (in .env)")
	}
	if secret == "" {
		// Derived from the credentials, so changing the password signs everyone out.
		secret = "blogllermo session|" + email + "|" + password
	}
	k := sha256.Sum256([]byte(secret))
	return &Auth{email: strings.ToLower(strings.TrimSpace(email)), password: password, key: k[:], failDelay: 500 * time.Millisecond, fails: map[string]*failures{}}, nil
}

func sameSecret(a, b string) bool {
	ha, hb := sha256.Sum256([]byte(a)), sha256.Sum256([]byte(b))
	return subtle.ConstantTimeCompare(ha[:], hb[:]) == 1
}

func (a *Auth) check(email, password string) bool {
	okEmail := sameSecret(strings.ToLower(strings.TrimSpace(email)), a.email)
	okPass := sameSecret(password, a.password)
	return okEmail && okPass
}

// attempt reports whether ip may try to sign in now and, if it may, counts
// the try as a failure until clearFailures records a success. Checking and
// counting in one locked step keeps parallel requests from all slipping in
// before any of their failures is recorded.
// Entries older than lockout are dropped on every call, and once
// maxTotalFailures failures are counted across all addresses, everyone is
// refused until the oldest of them expire.
func (a *Auth) attempt(ip string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	total := 0
	for k, f := range a.fails {
		if now.Sub(f.first) > lockout {
			delete(a.fails, k)
			continue
		}
		total += f.n
	}
	if total >= maxTotalFailures {
		return false
	}
	key := bucket(ip)
	f := a.fails[key]
	if f == nil {
		f = &failures{first: now}
		a.fails[key] = f
	}
	if f.n >= maxFailures {
		return false
	}
	f.n++
	return true
}

func (a *Auth) clearFailures(ip string) {
	a.mu.Lock()
	delete(a.fails, bucket(ip))
	a.mu.Unlock()
}

// bucket is the key failures are counted under: an IPv4 address as is, an
// IPv6 address by its /64, since one host usually holds a whole /64.
func bucket(ip string) string {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return ip
	}
	addr = addr.Unmap()
	if addr.Is4() {
		return addr.String()
	}
	p, err := addr.WithZone("").Prefix(64)
	if err != nil {
		return addr.String()
	}
	return p.String()
}

func (a *Auth) sign(exp int64) string {
	m := hmac.New(sha256.New, a.key)
	m.Write([]byte("admin|" + strconv.FormatInt(exp, 10)))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func (a *Auth) setSession(w http.ResponseWriter) {
	exp := time.Now().Add(sessionTTL).Unix()
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: strconv.FormatInt(exp, 10) + "." + a.sign(exp),
		Path: "/", MaxAge: int(sessionTTL.Seconds()),
		HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
	})
}

func clearSession(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode})
}

// IsAdmin reports whether the request carries a valid admin session.
func (a *Auth) IsAdmin(r *http.Request) bool {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return false
	}
	expStr, sig, ok := strings.Cut(c.Value, ".")
	if !ok {
		return false
	}
	exp, err := strconv.ParseInt(expStr, 10, 64)
	if err != nil || time.Now().Unix() > exp {
		return false
	}
	return hmac.Equal([]byte(sig), []byte(a.sign(exp)))
}

// clientIP prefers the address Cloudflare saw; the app only listens on localhost behind Caddy.
func clientIP(r *http.Request) string {
	if ip := r.Header.Get("CF-Connecting-IP"); ip != "" {
		return ip
	}
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		first, _, _ := strings.Cut(xff, ",")
		return strings.TrimSpace(first)
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
