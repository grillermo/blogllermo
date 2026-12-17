// Package web serves a blog: the theme's pages, its feed and static files,
// sign-in, and the editing API for the signed-in admin.
package web

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html/template"
	"log"
	"maps"
	"mime"
	"net/http"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/grillermo/blogllermo/assets"
	"github.com/grillermo/blogllermo/blocks"
	"github.com/grillermo/blogllermo/store"
	"github.com/grillermo/blogllermo/theme"
)

type Options struct {
	Store *store.Store
	Auth  *Auth
	// Theme returns the theme for a request; in -dev mode it reloads it from disk.
	Theme func() (*theme.Theme, error)
	// BaseURL, when set, replaces the theme's site.base_url (for running locally).
	BaseURL string
	// UploadsDir is where POST /api/uploads saves files and GET /uploads/ reads them.
	UploadsDir string
	// Handlers are the blog's own routes (http.ServeMux patterns), tried before the theme's.
	Handlers map[string]http.Handler
}

type Server struct{ Options }

func New(o Options) *Server { return &Server{o} }

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /authz", s.authzPage)
	mux.HandleFunc("POST /authz", s.login)
	mux.HandleFunc("POST /authz/logout", s.logout)
	mux.HandleFunc("POST /api/posts", s.adminOnly(s.newPost))
	mux.HandleFunc("PUT /api/posts/{id}/fields/{name}", s.adminOnly(s.putField))
	mux.HandleFunc("PUT /api/posts/{id}/terms/{taxonomy}", s.adminOnly(s.putTerms))
	mux.HandleFunc("GET /api/terms/{taxonomy}", s.adminOnly(s.findTerms))
	mux.HandleFunc("POST /api/uploads", s.adminOnly(s.upload))
	mux.HandleFunc("GET /uploads/{path...}", s.serveUpload)
	mux.HandleFunc("POST /api/posts/{id}/blocks", s.adminOnly(s.appendBlock))
	mux.HandleFunc("POST /api/posts/{id}/publish", s.adminOnly(s.publish))
	mux.HandleFunc("GET /api/blocks/{id}", s.adminOnly(s.getBlock))
	mux.HandleFunc("PUT /api/blocks/{id}", s.adminOnly(s.putBlock))
	mux.HandleFunc("DELETE /api/blocks/{id}", s.adminOnly(s.deleteBlock))
	mux.HandleFunc("GET /_bl/{name}", s.engineAsset)
	for pattern, h := range s.Handlers {
		mux.Handle(pattern, h)
	}
	mux.HandleFunc("/", s.site)
	// Reject cross-site writes (CSRF) using Sec-Fetch-Site / Origin.
	return headers(http.NewCrossOriginProtection().Handler(mux))
}

// ListenAndServe runs the server on addr until ctx ends, then waits (up to
// 5 s) for requests in flight to finish before returning.
func (s *Server) ListenAndServe(ctx context.Context, addr string) error {
	srv := &http.Server{Addr: addr, Handler: s.Handler(), ReadHeaderTimeout: 10 * time.Second}
	drained := make(chan struct{})
	go func() {
		defer close(drained)
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(sctx); err != nil {
			log.Printf("shutdown: %v", err)
		}
	}()
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	// ListenAndServe returns as soon as Shutdown starts; wait for it to drain.
	<-drained
	return nil
}

func headers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) theme(w http.ResponseWriter) (*theme.Theme, bool) {
	th, err := s.Theme()
	if err != nil {
		log.Printf("theme: %v", err)
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return nil, false
	}
	return th, true
}

func (s *Server) page(r *http.Request, th *theme.Theme) *theme.Page {
	site := th.Config.Site
	if s.BaseURL != "" {
		site.BaseURL = strings.TrimRight(s.BaseURL, "/")
	}
	return &theme.Page{Site: &site, Path: r.URL.EscapedPath(), Admin: s.Auth.IsAdmin(r)}
}

// render writes a page. Pages for the admin and the sign-in page are never cached.
func (s *Server) render(w http.ResponseWriter, th *theme.Theme, status int, name string, p *theme.Page) {
	var b bytes.Buffer
	if err := th.Render(&b, name, p); err != nil {
		s.fail(w, fmt.Errorf("render %s: %w", name, err))
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Vary", "Cookie")
	if p.Admin || name == "authz" {
		h.Set("Cache-Control", "private, no-store")
	} else {
		h.Set("Cache-Control", "public, max-age=0, must-revalidate")
	}
	w.WriteHeader(status)
	w.Write(b.Bytes())
}

func (s *Server) fail(w http.ResponseWriter, err error) {
	log.Printf("error: %v", err)
	http.Error(w, "Internal error", http.StatusInternalServerError)
}

// site serves everything that is not the engine's own: the feed, list pages,
// posts, the theme's static files and its redirects, in that order.
func (s *Server) site(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}
	th, ok := s.theme(w)
	if !ok {
		return
	}
	p := r.URL.EscapedPath()
	admin := s.Auth.IsAdmin(r)
	if th.HasFeed() && p == th.Config.Site.Feed {
		s.feed(w, r, th)
		return
	}
	if l, ok := th.Lists[p]; ok {
		s.list(w, r, th, l)
		return
	}
	// In name order, so that overlapping patterns resolve the same every time.
	for _, taxonomy := range slices.Sorted(maps.Keys(th.Taxonomies)) {
		if slug, ok := th.Taxonomies[taxonomy].Match(p); ok && s.termPage(w, r, th, taxonomy, slug) {
			return
		}
	}
	if slug, ok := th.Post.Match(p); ok {
		post, err := s.visiblePost(slug, admin)
		if err == nil {
			s.post(w, r, th, post)
			return
		}
		if !errors.Is(err, store.ErrNotFound) {
			s.fail(w, err)
			return
		}
	}
	name := strings.TrimPrefix(p, "/")
	if b, ok := th.StaticFile(name); ok {
		serveFile(w, r, name, b, th.Version(name))
		return
	}
	for _, rd := range th.Redirects {
		slug, ok := rd.From.Match(p)
		if !ok {
			continue
		}
		if rd.From.HasVar() {
			if _, err := s.visiblePost(slug, admin); err != nil {
				continue
			}
		}
		if admin {
			// It may lead to a draft, which no shared cache may remember.
			w.Header().Set("Cache-Control", "private, no-store")
		}
		http.Redirect(w, r, rd.To.Expand(slug), http.StatusMovedPermanently)
		return
	}
	s.notFound(w, r, th)
}

// visiblePost is a post the visitor may see: published, or any post for the admin.
func (s *Server) visiblePost(slug string, admin bool) (*store.Post, error) {
	p, err := s.Store.PostBySlug(slug)
	if err != nil {
		return nil, err
	}
	if p.Kind != "post" || p.Draft && !admin {
		return nil, store.ErrNotFound
	}
	return p, nil
}

func (s *Server) post(w http.ResponseWriter, r *http.Request, th *theme.Theme, p *store.Post) {
	bl, err := s.Store.Blocks(p.ID)
	if err != nil {
		s.fail(w, err)
		return
	}
	p.URL = th.PostURL(p)
	pg := s.page(r, th)
	pg.Post = p
	pg.Blocks, pg.TOC = renderBlocks(bl, pg.Admin)
	s.render(w, th, http.StatusOK, "post", pg)
}

func (s *Server) list(w http.ResponseWriter, r *http.Request, th *theme.Theme, l theme.List) {
	pg := s.page(r, th)
	posts, err := s.Store.Posts("post", pg.Admin)
	if err != nil {
		s.fail(w, err)
		return
	}
	if l.Limit > 0 && len(posts) > l.Limit {
		posts = posts[:l.Limit]
	}
	for _, p := range posts {
		p.URL = th.PostURL(p)
	}
	pg.Posts = posts
	s.render(w, th, http.StatusOK, l.Template, pg)
}

// termPage lists the posts carrying a term. It reports false, having written
// nothing, when there is no such term or no post the visitor may see has it.
func (s *Server) termPage(w http.ResponseWriter, r *http.Request, th *theme.Theme, taxonomy, slug string) bool {
	term, err := s.Store.TermBySlug(taxonomy, slug)
	if errors.Is(err, store.ErrNotFound) {
		return false
	}
	if err != nil {
		s.fail(w, err)
		return true
	}
	pg := s.page(r, th)
	posts, err := s.Store.PostsWithTerm(term.ID, pg.Admin)
	if err != nil {
		s.fail(w, err)
		return true
	}
	if len(posts) == 0 {
		return false
	}
	for _, p := range posts {
		p.URL = th.PostURL(p)
	}
	pg.Term, pg.Posts = &term, posts
	s.render(w, th, http.StatusOK, "term", pg)
	return true
}

func (s *Server) notFound(w http.ResponseWriter, r *http.Request, th *theme.Theme) {
	s.render(w, th, http.StatusNotFound, "404", s.page(r, th))
}

func (s *Server) feed(w http.ResponseWriter, r *http.Request, th *theme.Theme) {
	posts, err := s.Store.Posts("post", false)
	if err != nil {
		s.fail(w, err)
		return
	}
	f := theme.Feed{Site: s.page(r, th).Site}
	var updated time.Time
	for _, p := range posts {
		bl, err := s.Store.Blocks(p.ID)
		if err != nil {
			s.fail(w, err)
			return
		}
		var b strings.Builder
		for _, x := range bl {
			b.WriteString(x.HTML)
			b.WriteString("\n\n")
		}
		p.URL = th.PostURL(p)
		f.Entries = append(f.Entries, theme.FeedEntry{Post: p, Content: b.String()})
		if p.UpdatedAt.After(updated) {
			updated = p.UpdatedAt
		}
	}
	f.Updated = updated.Format(time.RFC3339)
	var b bytes.Buffer
	if err := th.RenderFeed(&b, f); err != nil {
		s.fail(w, fmt.Errorf("feed: %w", err))
		return
	}
	ct := "application/atom+xml; charset=utf-8"
	if th.Config.Site.FeedType == "rss" {
		ct = "application/rss+xml; charset=utf-8"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "public, max-age=300")
	w.Write(b.Bytes())
}

// engineAsset serves blogllermo's own editor files under /_bl/.
func (s *Server) engineAsset(w http.ResponseWriter, r *http.Request) {
	th, ok := s.theme(w)
	if !ok {
		return
	}
	name := r.PathValue("name")
	b, err := assets.FS.ReadFile(name)
	if err != nil {
		s.notFound(w, r, th)
		return
	}
	serveFile(w, r, name, b, th.Version("_bl/"+name))
}

// serveFile answers with a static file. A URL carrying the file's current
// version (?v=) may be cached for a year; anything else for an hour.
func serveFile(w http.ResponseWriter, r *http.Request, name string, b []byte, version string) {
	ct := mime.TypeByExtension(path.Ext(name))
	if ct == "" {
		ct = http.DetectContentType(b)
	}
	w.Header().Set("Content-Type", ct)
	if version != "" && r.URL.Query().Get("v") == version {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "public, max-age=3600")
	}
	w.Write(b)
}

// renderBlocks returns the body HTML, one top-level element at a time, and the
// table of contents. A Markdown block can render to several elements. For the
// admin, each element carries its block's id (and data-bl-md for Markdown
// blocks) so the editor can find it.
func renderBlocks(bl []store.Block, admin bool) ([]template.HTML, []blocks.TocEntry) {
	out := make([]template.HTML, 0, len(bl))
	var toc []blocks.TocEntry
	for _, b := range bl {
		parts, err := blocks.Split(b.HTML)
		if err != nil || len(parts) == 0 {
			parts = []string{b.HTML}
		}
		attr := fmt.Sprintf(`data-bl-block="%d"`, b.ID)
		if b.Markdown != nil {
			attr += " data-bl-md"
		}
		for _, h := range parts {
			if e, ok := blocks.TOC(h); ok {
				toc = append(toc, e)
			}
			if admin {
				h = blocks.WithAttr(h, attr)
			}
			out = append(out, template.HTML(h)) // trusted: only the admin writes blocks
		}
	}
	return out, toc
}
