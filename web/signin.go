package web

import (
	"log"
	"net/http"
	"strings"
	"time"
)

// safeNext keeps redirects on this site.
func safeNext(next string) string {
	if !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") || strings.HasPrefix(next, "/\\") {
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
	ip := clientIP(r)
	pg := s.page(r, th)
	pg.Next = safeNext(r.FormValue("next"))
	if !s.Auth.allowed(ip) {
		pg.Error = "Too many attempts. Try again in a few minutes."
		s.render(w, th, http.StatusTooManyRequests, "authz", pg)
		return
	}
	if !s.Auth.check(r.FormValue("email"), r.FormValue("password")) {
		s.Auth.recordFailure(ip)
		log.Printf("failed sign-in from %s", ip)
		time.Sleep(500 * time.Millisecond)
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
