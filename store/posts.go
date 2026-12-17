package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Post is one post or page. Fields holds the theme's fields by name.
type Post struct {
	ID          int64
	Kind        string // "post" or "page"
	Slug        string
	Draft       bool
	PublishedAt time.Time
	UpdatedAt   time.Time
	ReadingMin  int
	Fields      map[string]string
	TermsBy     map[string][]Term // the post's terms by taxonomy, in order
	URL         string            // set by the web layer from the theme's routes
}

// Field returns the value of a theme field, "" when it is not set.
func (p *Post) Field(name string) string { return p.Fields[name] }

// DraftTitle is what a new post's title field holds until it gets a title.
const DraftTitle = "Untitled"

const postCols = "id, kind, slug, draft, published_at, updated_at, reading_min"

func (s *Store) scanPost(row interface{ Scan(...any) error }) (*Post, error) {
	p := &Post{Fields: map[string]string{}, TermsBy: map[string][]Term{}}
	var pub, upd string
	err := row.Scan(&p.ID, &p.Kind, &p.Slug, &p.Draft, &pub, &upd, &p.ReadingMin)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if p.PublishedAt, err = s.parseTime(pub); err != nil {
		return nil, fmt.Errorf("post %d published_at: %w", p.ID, err)
	}
	if p.UpdatedAt, err = s.parseTime(upd); err != nil {
		return nil, fmt.Errorf("post %d updated_at: %w", p.ID, err)
	}
	return p, nil
}

// byID indexes posts and gives the "?,?,..." and arguments that select them.
func byID(posts []*Post) (map[int64]*Post, string, []any) {
	m := make(map[int64]*Post, len(posts))
	args := make([]any, 0, len(posts))
	marks := make([]string, 0, len(posts))
	for _, p := range posts {
		m[p.ID] = p
		args = append(args, p.ID)
		marks = append(marks, "?")
	}
	return m, strings.Join(marks, ","), args
}

// loadMeta fills in the posts' fields and terms.
func (s *Store) loadMeta(posts ...*Post) error {
	if len(posts) == 0 {
		return nil
	}
	m, marks, args := byID(posts)
	rows, err := s.db.Query("SELECT post_id, name, value FROM fields WHERE post_id IN ("+marks+")", args...)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id int64
		var name, value string
		if err := rows.Scan(&id, &name, &value); err != nil {
			rows.Close()
			return err
		}
		m[id].Fields[name] = value
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	return s.loadTerms(m, marks, args)
}

func (s *Store) onePost(query string, arg any) (*Post, error) {
	p, err := s.scanPost(s.db.QueryRow("SELECT "+postCols+" FROM posts WHERE "+query, arg))
	if err != nil {
		return nil, err
	}
	return p, s.loadMeta(p)
}

func (s *Store) PostBySlug(slug string) (*Post, error) { return s.onePost("slug = ?", slug) }

func (s *Store) PostByID(id int64) (*Post, error) { return s.onePost("id = ?", id) }

// Posts lists the posts of one kind, newest first; with drafts, those come first.
func (s *Store) Posts(kind string, withDrafts bool) ([]*Post, error) {
	return s.listPosts("kind = ?", withDrafts, kind)
}

// PostsWithTerm lists the posts carrying a term, in the order of Posts.
func (s *Store) PostsWithTerm(termID int64, withDrafts bool) ([]*Post, error) {
	return s.listPosts("kind = 'post' AND id IN (SELECT post_id FROM post_terms WHERE term_id = ?)", withDrafts, termID)
}

func (s *Store) listPosts(where string, withDrafts bool, args ...any) ([]*Post, error) {
	q := "SELECT " + postCols + " FROM posts WHERE " + where
	if !withDrafts {
		q += " AND draft = 0"
	}
	rows, err := s.db.Query(q+" ORDER BY draft DESC, published_at DESC, id DESC", args...)
	if err != nil {
		return nil, err
	}
	var posts []*Post
	for rows.Next() {
		p, err := s.scanPost(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		posts = append(posts, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return posts, s.loadMeta(posts...)
}
