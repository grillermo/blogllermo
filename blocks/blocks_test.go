package blocks

import (
	"reflect"
	"strings"
	"testing"
)

func TestSplitKeepsSourceText(t *testing.T) {
	src := "<p class=\"lede\">It's <em>cheap</em>.</p>\n\n<h2 id=\"a\"><span class=\"num\">00</span>A</h2>\n<hr>\n<ol>\n\t<li>one<br>two</li>\n</ol>"
	got, err := Split(src)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"<p class=\"lede\">It's <em>cheap</em>.</p>", "<h2 id=\"a\"><span class=\"num\">00</span>A</h2>", "<hr>", "<ol>\n\t<li>one<br>two</li>\n</ol>"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q", got)
	}
}

func TestParseEdit(t *testing.T) {
	cases := []struct {
		in   string
		want []string
		bad  bool
	}{
		{in: "  ", want: nil},
		{in: "Plain text", want: []string{"<p>Plain text</p>"}},
		{in: "<em>Hi</em> there\n\nSecond", want: []string{"<p><em>Hi</em> there</p>", "<p>Second</p>"}},
		{in: "<p>a</p><p>b</p>", want: []string{"<p>a</p>", "<p>b</p>"}},
		{in: "<p>unclosed <em>x</p>", bad: true},
		{in: "<p>a</p> stray", bad: true},
	}
	for _, c := range cases {
		got, err := ParseEdit(c.in)
		if c.bad {
			if err == nil {
				t.Errorf("%q: want an error, got %q", c.in, got)
			}
			continue
		}
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q: got %q, %v", c.in, got, err)
		}
	}
}

func TestTOC(t *testing.T) {
	e, ok := TOC("<h2 id=\"x\"><span class=\"num\">07</span>Trunk-based development</h2>")
	if !ok || e.ID != "x" || e.Label != "07 · Trunk-based development" {
		t.Fatalf("got %+v %v", e, ok)
	}
	if _, ok := TOC("<h2>No id</h2>"); ok {
		t.Fatal("a heading without id is not in the TOC")
	}
}

func TestWithAttr(t *testing.T) {
	if got := WithAttr("<p class=\"a\">x</p>", "data-bl-block=\"3\""); got != "<p data-bl-block=\"3\" class=\"a\">x</p>" {
		t.Fatal(got)
	}
	if got := WithAttr("<hr>", "data-bl-block=\"3\""); got != "<hr data-bl-block=\"3\">" {
		t.Fatal(got)
	}
}

func TestMarkdown(t *testing.T) {
	got, err := Markdown("## Why it matters\n\nAgents write **fast**.")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"<h2 id=\"why-it-matters\">", "<strong>fast</strong>"} {
		if !strings.Contains(got, want) {
			t.Fatalf("%q lacks %q", got, want)
		}
	}
}

func TestReadingMinutes(t *testing.T) {
	if ReadingMinutes(0) != 1 || ReadingMinutes(500) != 2 || ReadingMinutes(624) != 2 || ReadingMinutes(625) != 3 {
		t.Fatal("reading minutes changed")
	}
}
