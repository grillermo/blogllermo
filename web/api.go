package web

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/grillermo/blogllermo/blocks"
	"github.com/grillermo/blogllermo/store"
	"github.com/grillermo/blogllermo/theme"
)

// The editing API. Every endpoint needs the admin session (401 otherwise);
// cross-site writes are refused (403) by the CSRF check in Handler.

func (s *Server) adminOnly(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		if !s.Auth.IsAdmin(r) {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "You are signed out. Sign in at /authz in another tab, then click outside the box again."})
			return
		}
		h(w, r)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func readJSON(r *http.Request, v any) error {
	return json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(v)
}

func unprocessable(w http.ResponseWriter, msg string) {
	writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": msg})
}

func badRequest(w http.ResponseWriter) {
	writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad request"})
}

func gone(w http.ResponseWriter, what string) {
	writeJSON(w, http.StatusNotFound, map[string]string{"error": "That " + what + " no longer exists; reload the page."})
}

func pathID(r *http.Request) int64 {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id
}

// postJSON is the post summary every API answer carries.
func postJSON(th *theme.Theme, p *store.Post) map[string]any {
	return map[string]any{"id": p.ID, "slug": p.Slug, "url": th.PostURL(p), "readingMin": p.ReadingMin}
}

// newPost creates an empty draft: {"kind": "post"} -> {"id", "url"}.
func (s *Server) newPost(w http.ResponseWriter, r *http.Request) {
	th, ok := s.theme(w)
	if !ok {
		return
	}
	var in struct {
		Kind string `json:"kind"`
	}
	if err := readJSON(r, &in); err != nil && !errors.Is(err, io.EOF) {
		badRequest(w)
		return
	}
	if in.Kind == "" {
		in.Kind = "post"
	}
	if in.Kind != "post" {
		unprocessable(w, fmt.Sprintf("kind %q is not supported", in.Kind))
		return
	}
	p, err := s.Store.CreateDraft(in.Kind, th.TitleField)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": p.ID, "url": th.PostURL(p)})
}

// putField saves one theme field: {"value": ...} -> {"value", "post"}.
func (s *Server) putField(w http.ResponseWriter, r *http.Request) {
	th, ok := s.theme(w)
	if !ok {
		return
	}
	var in struct {
		Value string `json:"value"`
	}
	if err := readJSON(r, &in); err != nil {
		badRequest(w)
		return
	}
	name := r.PathValue("name")
	f, ok := th.Config.Fields[name]
	if !ok || f.Hidden {
		unprocessable(w, fmt.Sprintf("field %q cannot be edited", name))
		return
	}
	if f.Type == "taxonomy" {
		unprocessable(w, fmt.Sprintf("%q is a taxonomy: save it through /api/posts/{id}/terms/%s", name, name))
		return
	}
	if f.Type == "image" && strings.TrimSpace(in.Value) != "" && !imageURL(strings.TrimSpace(in.Value)) {
		unprocessable(w, "An image is an upload (/uploads/…) or an http(s) URL.")
		return
	}
	value := strings.TrimSpace(in.Value)
	if f.Type == "text" {
		value = strings.Join(strings.Fields(value), " ")
	}
	if value == "" && name == th.TitleField {
		unprocessable(w, "A post needs a title.")
		return
	}
	p, err := s.Store.SetField(pathID(r), name, value, name == th.TitleField)
	if errors.Is(err, store.ErrNotFound) {
		gone(w, "post")
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"value": value, "post": postJSON(th, p)})
}

// imageURL reports whether v may be stored in an image field: an upload's
// path or an absolute http(s) URL.
func imageURL(v string) bool {
	if name, ok := strings.CutPrefix(v, "/uploads/"); ok {
		// Upload names are folded to safe characters: a "%" can only be an
		// attempt to smuggle "..", or worse, past this check.
		return name != "" && !strings.Contains(name, "..") && !strings.Contains(name, "%")
	}
	u, err := url.Parse(v)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != ""
}

// publish makes a draft public: -> {"url", "post"}.
func (s *Server) publish(w http.ResponseWriter, r *http.Request) {
	th, ok := s.theme(w)
	if !ok {
		return
	}
	p, err := s.Store.Publish(pathID(r))
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "That post is already published, or gone; reload the page."})
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"url": th.PostURL(p), "post": postJSON(th, p)})
}

// getBlock answers {"html", "markdown"}; markdown is null for HTML blocks.
func (s *Server) getBlock(w http.ResponseWriter, r *http.Request) {
	b, err := s.Store.Block(pathID(r))
	if errors.Is(err, store.ErrNotFound) {
		gone(w, "block")
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"html": b.HTML, "markdown": b.Markdown})
}

// putBlock saves an edited block: {"markdown": ...} for Markdown blocks,
// {"html": ...} for HTML blocks. Empty deletes it. -> {"html", "post"}.
func (s *Server) putBlock(w http.ResponseWriter, r *http.Request) {
	id := pathID(r)
	var in struct {
		HTML     *string `json:"html"`
		Markdown *string `json:"markdown"`
	}
	if err := readJSON(r, &in); err != nil {
		badRequest(w)
		return
	}
	old, err := s.Store.Block(id)
	if errors.Is(err, store.ErrNotFound) {
		gone(w, "block")
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	if (in.Markdown != nil) != (old.Markdown != nil) {
		unprocessable(w, "That block changed type; reload the page.")
		return
	}
	var changed []store.Block
	if in.Markdown != nil {
		src := strings.TrimSpace(*in.Markdown)
		h, ok := markdownHTML(w, src, true)
		if !ok {
			return
		}
		changed, err = s.Store.ReplaceMarkdown(id, src, h)
	} else {
		if in.HTML == nil {
			unprocessable(w, "Send the block's html; an empty string deletes it.")
			return
		}
		htmls, perr := blocks.ParseEdit(*in.HTML)
		if perr != nil {
			unprocessable(w, perr.Error())
			return
		}
		changed, err = s.Store.ReplaceBlock(id, htmls)
	}
	if errors.Is(err, store.ErrNotFound) {
		gone(w, "block")
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	s.writeBlocks(w, old.PostID, changed, nil)
}

func (s *Server) deleteBlock(w http.ResponseWriter, r *http.Request) {
	old, err := s.Store.Block(pathID(r))
	if errors.Is(err, store.ErrNotFound) {
		gone(w, "block")
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	_, err = s.Store.ReplaceBlock(old.ID, nil)
	if errors.Is(err, store.ErrNotFound) {
		gone(w, "block")
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	s.writeBlocks(w, old.PostID, nil, nil)
}

// appendBlock adds Markdown at the end of a post: {"markdown"} -> {"id", "html", "post"}.
func (s *Server) appendBlock(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Markdown string `json:"markdown"`
	}
	if err := readJSON(r, &in); err != nil {
		badRequest(w)
		return
	}
	src := strings.TrimSpace(in.Markdown)
	h, ok := markdownHTML(w, src, false)
	if !ok {
		return
	}
	b, err := s.Store.AppendMarkdown(pathID(r), src, h)
	if errors.Is(err, store.ErrNotFound) {
		gone(w, "post")
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	s.writeBlocks(w, b.PostID, []store.Block{b}, map[string]any{"id": b.ID})
}

// markdownHTML renders src, answering 422 itself when there is nothing to show.
// Empty source is fine when it means deleting a block.
func markdownHTML(w http.ResponseWriter, src string, emptyOK bool) (string, bool) {
	if src == "" {
		if !emptyOK {
			unprocessable(w, "Write something first.")
		}
		return "", emptyOK
	}
	h, err := blocks.Markdown(src)
	if err != nil {
		unprocessable(w, err.Error())
		return "", false
	}
	if h == "" {
		unprocessable(w, "That Markdown shows nothing on the page.")
		return "", false
	}
	return h, true
}

// writeBlocks answers with the admin HTML of the changed blocks and the post summary.
func (s *Server) writeBlocks(w http.ResponseWriter, postID int64, changed []store.Block, extra map[string]any) {
	th, ok := s.theme(w)
	if !ok {
		return
	}
	p, err := s.Store.PostByID(postID)
	if err != nil {
		s.fail(w, err)
		return
	}
	rendered, _ := renderBlocks(changed, true)
	var out strings.Builder
	for _, h := range rendered {
		out.WriteString(string(h))
		out.WriteString("\n")
	}
	res := map[string]any{"html": out.String(), "post": postJSON(th, p)}
	for k, v := range extra {
		res[k] = v
	}
	writeJSON(w, http.StatusOK, res)
}
