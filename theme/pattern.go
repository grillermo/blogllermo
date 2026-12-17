package theme

import (
	"fmt"
	"strings"
)

// Pattern is a URL path from theme.yml such as /{slug}/ or /category/{term}/.
// Its one variable stands for one whole path segment. Paths are compared escaped.
type Pattern struct {
	raw   string
	parts []string
	name  string // the variable's name; "" when the path has none
}

// ParsePattern reads s, whose only variable may be {name}, at most once.
func ParsePattern(s, name string) (Pattern, error) {
	if !strings.HasPrefix(s, "/") {
		return Pattern{}, fmt.Errorf("%q must start with /", s)
	}
	p := Pattern{raw: s, parts: strings.Split(s, "/")}
	v := "{" + name + "}"
	for _, part := range p.parts {
		if !strings.ContainsAny(part, "{}") {
			continue
		}
		if part != v {
			return Pattern{}, fmt.Errorf("%q: the only variable is %s, as a whole segment", s, v)
		}
		if p.name != "" {
			return Pattern{}, fmt.Errorf("%q: %s can appear once", s, v)
		}
		p.name = name
	}
	return p, nil
}

// HasVar reports whether the path has its variable.
func (p Pattern) HasVar() bool { return p.name != "" }

func (p Pattern) String() string { return p.raw }

// Match reports whether path fits the pattern and returns the variable's segment.
func (p Pattern) Match(path string) (string, bool) {
	segs := strings.Split(path, "/")
	if len(segs) != len(p.parts) {
		return "", false
	}
	val := ""
	for i, part := range p.parts {
		switch {
		case p.name != "" && part == "{"+p.name+"}":
			if segs[i] == "" {
				return "", false
			}
			val = segs[i]
		case part != segs[i]:
			return "", false
		}
	}
	return val, true
}

// Expand fills in the variable.
func (p Pattern) Expand(v string) string {
	if p.name == "" {
		return p.raw
	}
	return strings.Replace(p.raw, "{"+p.name+"}", v, 1)
}
