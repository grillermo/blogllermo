package theme

import (
	"html/template"

	"github.com/grillermo/blogllermo/blocks"
	"github.com/grillermo/blogllermo/store"
)

// Page is what every page template gets as its data (the "." in layout.html).
type Page struct {
	Site   *Site
	Path   string // the request path, escaped
	Admin  bool   // the signed-in admin is looking
	Post   *store.Post
	Posts  []*store.Post     // list pages
	Term   *store.Term       // term pages: the term listed
	Blocks []template.HTML   // the post body; for the admin each element carries data-bl-block
	TOC    []blocks.TocEntry // h2 headings with an id
	Next   string            // sign-in page: where to go after
	Error  string            // sign-in page: what went wrong
}

// FieldRef is the data of the bl/chip control: one field of the page's post.
type FieldRef struct {
	Page  *Page
	Name  string
	Label string
	Value string
}

// TermsRef is the data of the bl/terms and bl/term-picker controls: one
// taxonomy of the page's post.
type TermsRef struct {
	Page     *Page
	Taxonomy string
	Label    string
	Terms    []store.Term
}

// Feed is what templates/feed.xml gets.
type Feed struct {
	Site    *Site
	Updated string // RFC 3339, the newest post's updated time
	Entries []FeedEntry
}

type FeedEntry struct {
	*store.Post
	Content string // the post body as HTML
}
