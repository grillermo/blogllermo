package blocks

import (
	"bytes"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer/html"
)

// md renders blocks written in Markdown: GitHub-flavoured (tables, strikethrough,
// autolinks, task lists), with ids on headings so h2s land in the contents list.
// Raw HTML is let through because only the signed-in admin writes posts.
var md = goldmark.New(
	goldmark.WithExtensions(extension.GFM),
	goldmark.WithParserOptions(parser.WithAutoHeadingID()),
	goldmark.WithRendererOptions(html.WithUnsafe()),
)

// Markdown renders src to HTML.
func Markdown(src string) (string, error) {
	var b bytes.Buffer
	if err := md.Convert([]byte(src), &b); err != nil {
		return "", err
	}
	return strings.TrimSpace(b.String()), nil
}
