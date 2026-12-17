package web

import (
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/grillermo/blogllermo/store"
	"github.com/grillermo/blogllermo/theme"
)

const (
	maxTerms       = 50  // per post and taxonomy
	maxTermName    = 100 // characters
	maxSuggestions = 10
)

// editableTaxonomy reports whether name is a taxonomy field the admin may
// edit, answering 422 itself when it is not.
func editableTaxonomy(w http.ResponseWriter, th *theme.Theme, name string) bool {
	f, ok := th.Config.Fields[name]
	if !ok || f.Type != "taxonomy" || f.Hidden {
		unprocessable(w, fmt.Sprintf("%q is not a taxonomy you can edit", name))
		return false
	}
	return true
}

func termsJSON(th *theme.Theme, terms []store.Term) []map[string]any {
	out := make([]map[string]any, 0, len(terms))
	for _, t := range terms {
		out = append(out, map[string]any{"name": t.Name, "slug": t.Slug, "url": th.TermURL(t)})
	}
	return out
}

// putTerms sets a post's terms of one taxonomy:
// {"names": [...]} -> {"html", "terms", "post"}, html being the theme's bl/terms.
func (s *Server) putTerms(w http.ResponseWriter, r *http.Request) {
	th, ok := s.theme(w)
	if !ok {
		return
	}
	taxonomy := r.PathValue("taxonomy")
	if !editableTaxonomy(w, th, taxonomy) {
		return
	}
	var in struct {
		Names []string `json:"names"`
	}
	if err := readJSON(r, &in); err != nil {
		badRequest(w)
		return
	}
	if len(in.Names) > maxTerms {
		unprocessable(w, fmt.Sprintf("At most %d %s per post.", maxTerms, taxonomy))
		return
	}
	for _, n := range in.Names {
		name := store.TermName(n)
		if utf8.RuneCountInString(name) > maxTermName {
			unprocessable(w, fmt.Sprintf("Keep each of the %s under %d characters.", taxonomy, maxTermName))
			return
		}
		// Its slug would be Slugify's "untitled", one term for all such names.
		if name != "" && store.Fold(name) == "" {
			unprocessable(w, fmt.Sprintf("Each of the %s needs letters or digits: %s.", taxonomy, name))
			return
		}
	}
	p, err := s.Store.SetTerms(pathID(r), taxonomy, in.Names)
	if errors.Is(err, store.ErrNotFound) {
		gone(w, "post")
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	pg := s.page(r, th)
	pg.Post = p
	var b strings.Builder
	if err := th.RenderTerms(&b, pg, taxonomy); err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"html": b.String(), "terms": termsJSON(th, p.Terms(taxonomy)), "post": postJSON(th, p)})
}

// findTerms suggests terms for the picker: ?q= -> {"terms": [{name, slug, url, count}]}.
func (s *Server) findTerms(w http.ResponseWriter, r *http.Request) {
	th, ok := s.theme(w)
	if !ok {
		return
	}
	taxonomy := r.PathValue("taxonomy")
	if !editableTaxonomy(w, th, taxonomy) {
		return
	}
	all, err := s.Store.AllTerms(taxonomy, true)
	if err != nil {
		s.fail(w, err)
		return
	}
	q := strings.ToLower(store.TermName(r.URL.Query().Get("q")))
	fq := store.Fold(q)
	var hits []store.Term
	for _, t := range all {
		if q == "" || strings.Contains(strings.ToLower(t.Name), q) || fq != "" && strings.Contains(store.Fold(t.Name), fq) {
			hits = append(hits, t)
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].Count > hits[j].Count })
	if len(hits) > maxSuggestions {
		hits = hits[:maxSuggestions]
	}
	out := termsJSON(th, hits)
	for i := range out {
		out[i]["count"] = hits[i].Count
	}
	writeJSON(w, http.StatusOK, map[string]any{"terms": out})
}
