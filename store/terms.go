package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
)

// Term is one category, tag, ... of a taxonomy (a theme field of type taxonomy).
type Term struct {
	ID       int64
	Taxonomy string
	Slug     string // the URL segment, exactly as served
	Name     string
	Count    int // posts carrying it; set by AllTerms only
}

// Terms returns the post's terms of one taxonomy, in the order they were given.
func (p *Post) Terms(taxonomy string) []Term { return p.TermsBy[taxonomy] }

// TermName tidies a typed name: trimmed, inner runs of spaces made one.
func TermName(name string) string { return strings.Join(strings.Fields(name), " ") }

func (s *Store) loadTerms(m map[int64]*Post, marks string, args []any) error {
	rows, err := s.db.Query(`SELECT pt.post_id, t.id, t.taxonomy, t.slug, t.name
		FROM post_terms pt JOIN terms t ON t.id = pt.term_id
		WHERE pt.post_id IN (`+marks+`) ORDER BY pt.post_id, pt.position`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var t Term
		if err := rows.Scan(&id, &t.ID, &t.Taxonomy, &t.Slug, &t.Name); err != nil {
			return err
		}
		m[id].TermsBy[t.Taxonomy] = append(m[id].TermsBy[t.Taxonomy], t)
	}
	return rows.Err()
}

// setTerms makes the post's terms of taxonomy exactly want, in that order. A
// term is matched by slug (Slugify of its name when Slug is empty); a missing
// one is created, an existing one keeps its name. Blank names and repeated
// slugs are skipped. It returns the names before and the terms after.
func setTerms(tx *sql.Tx, postID int64, taxonomy string, want []Term) ([]string, []Term, error) {
	before := []string{}
	rows, err := tx.Query(`SELECT t.name FROM post_terms pt JOIN terms t ON t.id = pt.term_id
		WHERE pt.post_id = ? AND t.taxonomy = ? ORDER BY pt.position`, postID, taxonomy)
	if err != nil {
		return nil, nil, err
	}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			return nil, nil, err
		}
		before = append(before, name)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	if _, err := tx.Exec("DELETE FROM post_terms WHERE post_id = ? AND term_id IN (SELECT id FROM terms WHERE taxonomy = ?)", postID, taxonomy); err != nil {
		return nil, nil, err
	}
	after := []Term{}
	seen := map[string]bool{}
	for _, w := range want {
		if w.Name == "" {
			continue
		}
		t := Term{Taxonomy: taxonomy, Slug: w.Slug}
		if t.Slug == "" {
			t.Slug = Slugify(w.Name)
		}
		if seen[t.Slug] {
			continue
		}
		seen[t.Slug] = true
		err := tx.QueryRow("SELECT id, name FROM terms WHERE taxonomy = ? AND slug = ?", taxonomy, t.Slug).Scan(&t.ID, &t.Name)
		if errors.Is(err, sql.ErrNoRows) {
			t.Name = w.Name
			res, err := tx.Exec("INSERT INTO terms (taxonomy, slug, name) VALUES (?, ?, ?)", taxonomy, t.Slug, t.Name)
			if err != nil {
				return nil, nil, err
			}
			t.ID, _ = res.LastInsertId()
		} else if err != nil {
			return nil, nil, err
		}
		if _, err := tx.Exec("INSERT INTO post_terms (post_id, term_id, position) VALUES (?, ?, ?)", postID, t.ID, len(after)); err != nil {
			return nil, nil, err
		}
		after = append(after, t)
	}
	return before, after, nil
}

// SetTerms replaces a post's terms of one taxonomy with names, in that order,
// creating the missing ones. Names are tidied with TermName. The change is kept
// as a terms:<taxonomy> revision whose before and after are JSON lists of names;
// the list the post already has is no change, and writes nothing.
func (s *Store) SetTerms(postID int64, taxonomy string, names []string) (*Post, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var n int
	if err := tx.QueryRow("SELECT count(*) FROM posts WHERE id = ?", postID).Scan(&n); err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, ErrNotFound
	}
	want := make([]Term, 0, len(names))
	for _, name := range names {
		want = append(want, Term{Name: TermName(name)})
	}
	before, after, err := setTerms(tx, postID, taxonomy, want)
	if err != nil {
		return nil, err
	}
	afterNames := make([]string, 0, len(after))
	for _, t := range after {
		afterNames = append(afterNames, t.Name)
	}
	if slices.Equal(before, afterNames) {
		// The same list again: undo the rewrite, keep updated_at, add no revision.
		if err := tx.Rollback(); err != nil {
			return nil, err
		}
		return s.PostByID(postID)
	}
	b, _ := json.Marshal(before)
	a, _ := json.Marshal(afterNames)
	if err := addRevision(tx, postID, "terms:"+taxonomy, string(b), string(a)); err != nil {
		return nil, err
	}
	if _, err := tx.Exec("UPDATE posts SET updated_at = ? WHERE id = ?", now(), postID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.PostByID(postID)
}

// AllTerms lists the terms of a taxonomy that are on at least one post a
// visitor can see (withDrafts: on any post), by name, with Count set.
func (s *Store) AllTerms(taxonomy string, withDrafts bool) ([]Term, error) {
	q := `SELECT t.id, t.taxonomy, t.slug, t.name, count(*) FROM terms t
		JOIN post_terms pt ON pt.term_id = t.id JOIN posts p ON p.id = pt.post_id
		WHERE t.taxonomy = ? AND p.kind = 'post'`
	if !withDrafts {
		q += " AND p.draft = 0"
	}
	rows, err := s.db.Query(q+" GROUP BY t.id ORDER BY t.name COLLATE NOCASE, t.id", taxonomy)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Term
	for rows.Next() {
		var t Term
		if err := rows.Scan(&t.ID, &t.Taxonomy, &t.Slug, &t.Name, &t.Count); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// TermBySlug finds a term, whether or not any post carries it.
func (s *Store) TermBySlug(taxonomy, slug string) (Term, error) {
	t := Term{Taxonomy: taxonomy, Slug: slug}
	err := s.db.QueryRow("SELECT id, name FROM terms WHERE taxonomy = ? AND slug = ?", taxonomy, slug).Scan(&t.ID, &t.Name)
	if errors.Is(err, sql.ErrNoRows) {
		return t, ErrNotFound
	}
	return t, err
}
