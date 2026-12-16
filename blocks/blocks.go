// Package blocks splits post HTML into editable top-level elements, renders
// Markdown, builds the table of contents and counts reading time.
package blocks

import (
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"strings"

	"golang.org/x/net/html"
)

var voidTags = map[string]bool{
	"area": true, "base": true, "br": true, "col": true, "embed": true, "hr": true, "img": true,
	"input": true, "link": true, "meta": true, "source": true, "track": true, "wbr": true,
}

// Split cuts an HTML fragment into its top-level elements, keeping each
// one's source text exactly as written (no re-serialisation).
func Split(src string) ([]string, error) {
	z := html.NewTokenizer(strings.NewReader(src))
	var out []string
	var cur strings.Builder
	var stack []string
	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			if errors.Is(z.Err(), io.EOF) {
				break
			}
			return nil, z.Err()
		}
		raw := string(z.Raw())
		switch tt {
		case html.StartTagToken:
			name, _ := z.TagName()
			if len(stack) == 0 {
				cur.Reset()
			}
			cur.WriteString(raw)
			if voidTags[string(name)] {
				if len(stack) == 0 {
					out = append(out, cur.String())
				}
				continue
			}
			stack = append(stack, string(name))
		case html.SelfClosingTagToken:
			if len(stack) == 0 {
				out = append(out, raw)
				continue
			}
			cur.WriteString(raw)
		case html.EndTagToken:
			name, _ := z.TagName()
			if voidTags[string(name)] {
				continue
			}
			if len(stack) == 0 {
				return nil, fmt.Errorf("closing tag %s has no opening tag", raw)
			}
			if top := stack[len(stack)-1]; top != string(name) {
				return nil, fmt.Errorf("<%s> is closed by %s", top, raw)
			}
			stack = stack[:len(stack)-1]
			cur.WriteString(raw)
			if len(stack) == 0 {
				out = append(out, cur.String())
			}
		case html.TextToken:
			if len(stack) == 0 {
				if strings.TrimSpace(raw) != "" {
					return nil, fmt.Errorf("text %q is outside any element; wrap it in <p>…</p>", strings.TrimSpace(raw))
				}
				continue
			}
			cur.WriteString(raw)
		default: // comments, doctype
			if len(stack) > 0 {
				cur.WriteString(raw)
			}
		}
	}
	if len(stack) > 0 {
		return nil, fmt.Errorf("<%s> is never closed", stack[len(stack)-1])
	}
	return out, nil
}

var inlineStart = regexp.MustCompile(`^<(a|abbr|b|br|code|em|i|img|kbd|mark|q|s|small|span|strong|sub|sup|time|u)[\s>/]`)

var blankLine = regexp.MustCompile(`\n\s*\n`)

// ParseEdit turns what was typed into the editor into blocks. Plain text, or
// text starting with an inline tag, becomes a paragraph; a blank line splits
// plain text into several paragraphs.
func ParseEdit(src string) ([]string, error) {
	src = strings.TrimSpace(src)
	if src == "" {
		return nil, nil
	}
	if !strings.HasPrefix(src, "<") || inlineStart.MatchString(src) {
		var paras []string
		for _, p := range blankLine.Split(src, -1) {
			if p = strings.TrimSpace(p); p != "" {
				paras = append(paras, "<p>"+p+"</p>")
			}
		}
		src = strings.Join(paras, "\n")
	}
	return Split(src)
}

// WithAttr adds attr to the opening tag of a block: "<p class=x>" -> "<p data-bl-block=\"7\" class=x>".
func WithAttr(block, attr string) string {
	i := strings.IndexAny(block, " \t\n/>")
	if !strings.HasPrefix(block, "<") || i < 0 {
		return block
	}
	return block[:i] + " " + attr + block[i:]
}

// TocEntry is one line of a post's table of contents, from an <h2 id>.
type TocEntry struct{ ID, Label string }

// TOC returns the contents entry for a block that is an <h2> with an id. A
// <span class="num"> inside the heading becomes a prefix: "07 · Title".
func TOC(block string) (TocEntry, bool) {
	if !strings.HasPrefix(block, "<h2") {
		return TocEntry{}, false
	}
	z := html.NewTokenizer(strings.NewReader(block))
	var e TocEntry
	var num, title strings.Builder
	inNum := 0
	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			break
		}
		t := z.Token()
		switch tt {
		case html.StartTagToken:
			if t.Data == "h2" {
				for _, a := range t.Attr {
					if a.Key == "id" {
						e.ID = a.Val
					}
				}
			}
			if inNum > 0 {
				inNum++
			} else if t.Data == "span" {
				for _, a := range t.Attr {
					if a.Key == "class" && strings.Contains(" "+a.Val+" ", " num ") {
						inNum = 1
					}
				}
			}
		case html.EndTagToken:
			if inNum > 0 {
				inNum--
			}
		case html.TextToken:
			if inNum > 0 {
				num.WriteString(t.Data)
			} else {
				title.WriteString(t.Data)
			}
		}
	}
	if e.ID == "" {
		return e, false
	}
	e.Label = strings.TrimSpace(title.String())
	if n := strings.TrimSpace(num.String()); n != "" {
		e.Label = n + " · " + e.Label
	}
	return e, true
}

// Text returns the text of an HTML fragment, words separated by spaces.
func Text(fragment string) string {
	z := html.NewTokenizer(strings.NewReader(fragment))
	var b strings.Builder
	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			return b.String()
		}
		if tt == html.TextToken {
			b.Write(z.Text())
			b.WriteByte(' ')
		}
	}
}

func WordCount(fragment string) int { return len(strings.Fields(Text(fragment))) }

// wordsPerMinute is calibrated so dev.grillermo's posts keep the reading times they were published with.
const wordsPerMinute = 250

func ReadingMinutes(words int) int {
	return max(1, int(math.Round(float64(words)/wordsPerMinute)))
}
