package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/grillermo/blogllermo/blocks"
)

// SetField saves one theme field. When slugSource is true (the theme's title
// field) and the post is a draft, the slug follows the new value; once
// published a slug never changes, so links keep working.
func (s *Store) SetField(id int64, name, value string, slugSource bool) (*Post, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var draft bool
	var slug string
	err = tx.QueryRow("SELECT draft, slug FROM posts WHERE id = ?", id).Scan(&draft, &slug)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	var before string
	err = tx.QueryRow("SELECT value FROM fields WHERE post_id = ? AND name = ?", id, name).Scan(&before)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if slugSource && draft {
		if slug, err = uniqueSlug(tx, Slugify(value), id); err != nil {
			return nil, err
		}
	}
	if _, err := tx.Exec("INSERT INTO fields (post_id, name, value) VALUES (?, ?, ?) ON CONFLICT (post_id, name) DO UPDATE SET value = excluded.value", id, name, value); err != nil {
		return nil, err
	}
	if _, err := tx.Exec("UPDATE posts SET slug = ?, updated_at = ? WHERE id = ?", slug, now(), id); err != nil {
		return nil, err
	}
	if err := addRevision(tx, id, "field:"+name, before, value); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.PostByID(id)
}

// CreateDraft adds an empty, unpublished post whose titleField holds DraftTitle.
func (s *Store) CreateDraft(kind, titleField string) (*Post, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	slug, err := uniqueSlug(tx, Slugify(DraftTitle), 0)
	if err != nil {
		return nil, err
	}
	res, err := tx.Exec("INSERT INTO posts (kind, slug, draft, published_at, updated_at, reading_min) VALUES (?, ?, 1, ?, ?, 1)", kind, slug, now(), now())
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	if _, err := tx.Exec("INSERT INTO fields (post_id, name, value) VALUES (?, ?, ?)", id, titleField, DraftTitle); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.PostByID(id)
}

// Publish makes a draft public, dated now. A post that is not a draft is ErrNotFound.
func (s *Store) Publish(id int64) (*Post, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	res, err := tx.Exec("UPDATE posts SET draft = 0, published_at = ?, updated_at = ? WHERE id = ? AND draft = 1", now(), now(), id)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ErrNotFound
	}
	if err := addRevision(tx, id, "publish", "draft", now()); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.PostByID(id)
}

// SavePost inserts a post with its fields, terms (TermsBy) and HTML blocks, replacing any post
// with the same slug. Importers and tests use it. ReadingMin is computed when 0.
func (s *Store) SavePost(p *Post, htmls []string) (*Post, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := tx.Exec("DELETE FROM posts WHERE slug = ?", p.Slug); err != nil {
		return nil, err
	}
	kind := p.Kind
	if kind == "" {
		kind = "post"
	}
	reading := p.ReadingMin
	if reading == 0 {
		words := 0
		for _, h := range htmls {
			words += blocks.WordCount(h)
		}
		reading = blocks.ReadingMinutes(words)
	}
	updated := p.UpdatedAt
	if updated.IsZero() {
		updated = time.Now()
	}
	res, err := tx.Exec("INSERT INTO posts (kind, slug, draft, published_at, updated_at, reading_min) VALUES (?, ?, ?, ?, ?, ?)",
		kind, p.Slug, p.Draft, Stamp(p.PublishedAt), Stamp(updated), reading)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	for name, value := range p.Fields {
		if _, err := tx.Exec("INSERT INTO fields (post_id, name, value) VALUES (?, ?, ?)", id, name, value); err != nil {
			return nil, err
		}
	}
	for i, h := range htmls {
		if _, err := tx.Exec("INSERT INTO blocks (post_id, position, html) VALUES (?, ?, ?)", id, i, h); err != nil {
			return nil, err
		}
	}
	for taxonomy, terms := range p.TermsBy {
		if _, _, err := setTerms(tx, id, taxonomy, terms); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.PostByID(id)
}

var slugFold = strings.NewReplacer(
	"á", "a", "à", "a", "ä", "a", "â", "a", "ã", "a", "é", "e", "è", "e", "ë", "e", "ê", "e",
	"í", "i", "ì", "i", "ï", "i", "î", "i", "ó", "o", "ò", "o", "ö", "o", "ô", "o", "õ", "o",
	"ú", "u", "ù", "u", "ü", "u", "û", "u", "ñ", "n", "ç", "c",
)

// Fold lowercases s, drops accents and turns every run of other characters
// into one dash: "Cómo revisamos PRs" -> "como-revisamos-prs". It can be "".
func Fold(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range slugFold.Replace(strings.ToLower(s)) {
		if unicode.Is(unicode.Mn, r) {
			continue // the accent of a decomposed (NFD) letter
		}
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.TrimRight(b.String(), "-")
}

// Slugify turns a title into a URL path segment: Fold, at most 80 bytes,
// "untitled" when nothing is left.
func Slugify(title string) string {
	s := Fold(title)
	if len(s) > 80 {
		s = strings.TrimRight(s[:80], "-")
	}
	if s == "" {
		return "untitled"
	}
	return s
}

// reservedSlugs are paths the engine itself uses.
var reservedSlugs = map[string]bool{"api": true, "authz": true, "_bl": true, "uploads": true, "posts": true, "feed": true, "index": true}

// uniqueSlug returns base, or base-2, base-3... if another post (not selfID) has it.
func uniqueSlug(tx *sql.Tx, base string, selfID int64) (string, error) {
	for n := 1; ; n++ {
		cand := base
		if n > 1 {
			cand = fmt.Sprintf("%s-%d", base, n)
		}
		if reservedSlugs[cand] {
			continue
		}
		var id int64
		err := tx.QueryRow("SELECT id FROM posts WHERE slug = ?", cand).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) || err == nil && id == selfID {
			return cand, nil
		}
		if err != nil {
			return "", err
		}
	}
}
