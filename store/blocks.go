package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/grillermo/blogllermo/blocks"
)

// Block is one top-level element of a post body (a Markdown block can render to several).
type Block struct {
	ID       int64
	PostID   int64
	Position int
	HTML     string  // what visitors get
	Markdown *string // the source, for blocks written in Markdown
}

const blockCols = "id, post_id, position, html, markdown"

func scanBlock(row interface{ Scan(...any) error }) (Block, error) {
	var b Block
	var src sql.NullString
	err := row.Scan(&b.ID, &b.PostID, &b.Position, &b.HTML, &src)
	if errors.Is(err, sql.ErrNoRows) {
		return b, ErrNotFound
	}
	if src.Valid {
		b.Markdown = &src.String
	}
	return b, err
}

func (s *Store) Blocks(postID int64) ([]Block, error) {
	rows, err := s.db.Query("SELECT "+blockCols+" FROM blocks WHERE post_id = ? ORDER BY position", postID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Block
	for rows.Next() {
		b, err := scanBlock(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (s *Store) Block(id int64) (Block, error) {
	return scanBlock(s.db.QueryRow("SELECT "+blockCols+" FROM blocks WHERE id = ?", id))
}

// ReplaceBlock swaps one block for zero or more new ones: an edit can delete a
// block (empty text) or split it in two (two paragraphs). It returns the new blocks.
func (s *Store) ReplaceBlock(id int64, htmls []string) ([]Block, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	old, err := scanBlock(tx.QueryRow("SELECT "+blockCols+" FROM blocks WHERE id = ?", id))
	if err != nil {
		return nil, err
	}

	var out []Block
	if shift := len(htmls) - 1; shift != 0 {
		if _, err := tx.Exec("UPDATE blocks SET position = position + ? WHERE post_id = ? AND position > ?", shift, old.PostID, old.Position); err != nil {
			return nil, err
		}
	}
	if len(htmls) == 0 {
		if _, err := tx.Exec("DELETE FROM blocks WHERE id = ?", id); err != nil {
			return nil, err
		}
	} else {
		if _, err := tx.Exec("UPDATE blocks SET html = ?, markdown = NULL WHERE id = ?", htmls[0], id); err != nil {
			return nil, err
		}
		out = append(out, Block{ID: id, PostID: old.PostID, Position: old.Position, HTML: htmls[0]})
		for i, h := range htmls[1:] {
			pos := old.Position + 1 + i
			res, err := tx.Exec("INSERT INTO blocks (post_id, position, html) VALUES (?, ?, ?)", old.PostID, pos, h)
			if err != nil {
				return nil, err
			}
			nid, _ := res.LastInsertId()
			out = append(out, Block{ID: nid, PostID: old.PostID, Position: pos, HTML: h})
		}
	}
	before := old.HTML
	if old.Markdown != nil {
		before = *old.Markdown
	}
	if err := addRevision(tx, old.PostID, fmt.Sprintf("block:%d", id), before, strings.Join(htmls, "\n")); err != nil {
		return nil, err
	}
	if err := touchPost(tx, old.PostID); err != nil {
		return nil, err
	}
	return out, tx.Commit()
}

// AppendMarkdown adds a block written in Markdown at the end of a post.
func (s *Store) AppendMarkdown(postID int64, src, html string) (Block, error) {
	if strings.TrimSpace(src) == "" {
		return Block{}, errors.New("empty markdown")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return Block{}, err
	}
	defer tx.Rollback()
	var n int
	if err := tx.QueryRow("SELECT count(*) FROM posts WHERE id = ?", postID).Scan(&n); err != nil {
		return Block{}, err
	}
	if n == 0 {
		return Block{}, ErrNotFound
	}
	var pos int
	if err := tx.QueryRow("SELECT COALESCE(MAX(position) + 1, 0) FROM blocks WHERE post_id = ?", postID).Scan(&pos); err != nil {
		return Block{}, err
	}
	res, err := tx.Exec("INSERT INTO blocks (post_id, position, html, markdown) VALUES (?, ?, ?, ?)", postID, pos, html, src)
	if err != nil {
		return Block{}, err
	}
	id, _ := res.LastInsertId()
	if err := addRevision(tx, postID, fmt.Sprintf("block:%d", id), "", src); err != nil {
		return Block{}, err
	}
	if err := touchPost(tx, postID); err != nil {
		return Block{}, err
	}
	return Block{ID: id, PostID: postID, Position: pos, HTML: html, Markdown: &src}, tx.Commit()
}

// ReplaceMarkdown saves new source for a Markdown block; blank source deletes it.
func (s *Store) ReplaceMarkdown(id int64, src, html string) ([]Block, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	old, err := scanBlock(tx.QueryRow("SELECT "+blockCols+" FROM blocks WHERE id = ?", id))
	if err != nil {
		return nil, err
	}
	var out []Block
	if strings.TrimSpace(src) == "" {
		src = ""
		if _, err := tx.Exec("DELETE FROM blocks WHERE id = ?", id); err != nil {
			return nil, err
		}
		if _, err := tx.Exec("UPDATE blocks SET position = position - 1 WHERE post_id = ? AND position > ?", old.PostID, old.Position); err != nil {
			return nil, err
		}
	} else {
		if _, err := tx.Exec("UPDATE blocks SET html = ?, markdown = ? WHERE id = ?", html, src, id); err != nil {
			return nil, err
		}
		out = append(out, Block{ID: id, PostID: old.PostID, Position: old.Position, HTML: html, Markdown: &src})
	}
	before := old.HTML
	if old.Markdown != nil {
		before = *old.Markdown
	}
	if err := addRevision(tx, old.PostID, fmt.Sprintf("block:%d", id), before, src); err != nil {
		return nil, err
	}
	if err := touchPost(tx, old.PostID); err != nil {
		return nil, err
	}
	return out, tx.Commit()
}

// touchPost bumps updated_at and recomputes the reading time.
func touchPost(tx *sql.Tx, postID int64) error {
	rows, err := tx.Query("SELECT html FROM blocks WHERE post_id = ?", postID)
	if err != nil {
		return err
	}
	words := 0
	for rows.Next() {
		var h string
		if err := rows.Scan(&h); err != nil {
			rows.Close()
			return err
		}
		words += blocks.WordCount(h)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	_, err = tx.Exec("UPDATE posts SET updated_at = ?, reading_min = ? WHERE id = ?", now(), blocks.ReadingMinutes(words), postID)
	return err
}
