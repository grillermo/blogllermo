package theme

import (
	"fmt"
	"strings"
)

// Pattern is a URL path from theme.yml such as /{slug}/ or /blog/{slug}/.
// {slug} stands for one whole path segment. Paths are compared escaped.
type Pattern struct {
	raw   string
	parts []string
}

func ParsePattern(s string) (Pattern, error) {
	if !strings.HasPrefix(s, "/") {
		return Pattern{}, fmt.Errorf("%q must start with /", s)
	}
	p := Pattern{raw: s, parts: strings.Split(s, "/")}
	vars := 0
	for _, part := range p.parts {
		if strings.ContainsAny(part, "{}") {
			if part != "{slug}" {
				return Pattern{}, fmt.Errorf("%q: the only variable is {slug}, as a whole segment", s)
			}
			vars++
		}
	}
	if vars > 1 {
		return Pattern{}, fmt.Errorf("%q: {slug} can appear once", s)
	}
	return p, nil
}

func (p Pattern) HasSlug() bool { return strings.Contains(p.raw, "{slug}") }

func (p Pattern) String() string { return p.raw }

// Match reports whether path fits the pattern and returns the {slug} segment.
func (p Pattern) Match(path string) (string, bool) {
	segs := strings.Split(path, "/")
	if len(segs) != len(p.parts) {
		return "", false
	}
	slug := ""
	for i, part := range p.parts {
		switch {
		case part == "{slug}":
			if segs[i] == "" {
				return "", false
			}
			slug = segs[i]
		case part != segs[i]:
			return "", false
		}
	}
	return slug, true
}

// Expand fills in {slug}.
func (p Pattern) Expand(slug string) string { return strings.Replace(p.raw, "{slug}", slug, 1) }
