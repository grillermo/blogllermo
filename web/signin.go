package web

import (
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// safeNext keeps redirects on this site: only a plain local path is kept.
// Control characters and backslashes are refused outright, because browsers
// drop or rewrite them ("/\t/evil.com" and "/\\evil.com" both become
// "//evil.com"), and http.Redirect passes an unparsable path through as is.
func safeNext(next string) string {
	for _, c := range next {
		if c < 0x20 || c == 0x7f || c == '\\' {
			return "/"
		}
	}
	u, err := url.Parse(next)
	if err != nil || u.Scheme != "" || u.Host != "" || !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") {
		return "/"
	}
	return next
}

func (s *Server) authzPage(w http.ResponseWriter, r *http.Request) {
	th, ok := s.theme(w)
	if !ok {
		return
	}
	pg := s.page(r, th)
	pg.Next = safeNext(r.URL.Query().Get("next"))
	s.render(w, th, http.StatusOK, "authz", pg)
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	th, ok := s.theme(w)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10) // a sign-in form is tiny
	ip := clientIP(r)
	pg := s.page(r, th)
	pg.Next = safeNext(r.FormValue("next"))
	if !s.Auth.attempt(ip) {
		pg.Error = "Too many attempts. Try again in a few minutes."
		s.render(w, th, http.StatusTooManyRequests, "authz", pg)
		return
	}
	if !s.Auth.check(r.FormValue("email"), r.FormValue("password")) {
		log.Printf("failed sign-in from %s", ip)
		time.Sleep(s.Auth.failDelay)
		pg.Error = "That email and password don't match."
		s.render(w, th, http.StatusUnauthorized, "authz", pg)
		return
	}
	s.Auth.clearFailures(ip)
	s.Auth.setSession(w)
	http.Redirect(w, r, pg.Next, http.StatusSeeOther)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	clearSession(w)
	http.Redirect(w, r, safeNext(r.FormValue("next")), http.StatusSeeOther)
}
