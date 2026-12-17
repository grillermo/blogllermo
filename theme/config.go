package theme

import (
	"bytes"
	"fmt"

	"go.yaml.in/yaml/v3"
)

// Config is a theme's theme.yml.
type Config struct {
	Site   Site             `yaml:"site"`
	Fields map[string]Field `yaml:"fields"`
	Routes Routes           `yaml:"routes"`
	Editor Editor           `yaml:"editor"`
}

type Site struct {
	Title       string `yaml:"title"`
	BaseURL     string `yaml:"base_url"` // no trailing slash
	Lang        string `yaml:"lang"`
	Timezone    string `yaml:"timezone"`      // IANA name; dates render in it. Default UTC.
	Feed        string `yaml:"feed"`          // path of the feed, rendered from templates/feed.xml; empty: no feed
	FeedType    string `yaml:"feed_type"`     // atom (default) or rss
	UploadMaxMB int    `yaml:"upload_max_mb"` // largest upload, in MB; default 20
}

// Field is one content field. Its value is text; Type picks the editor control.
type Field struct {
	Type   string `yaml:"type"`   // text, longtext, image or taxonomy
	Role   string `yaml:"role"`   // title or summary: what the engine uses it for
	Label  string `yaml:"label"`  // shown on its "+ label" chip; default the field name
	Hidden bool   `yaml:"hidden"` // stored but never shown or edited
}

type Routes struct {
	Post      string            `yaml:"post"`      // e.g. /{slug}/
	Lists     map[string]List   `yaml:"lists"`     // exact path -> list page
	Taxonomy  map[string]string `yaml:"taxonomy"`  // taxonomy field -> its term page, e.g. /tags/{term}/
	Redirects []Redirect        `yaml:"redirects"` // tried, in order, after everything else
}

type List struct {
	Template string `yaml:"template"` // templates/<template>.html
	Limit    int    `yaml:"limit"`    // 0: every post
}

// Redirect is a permanent redirect. When From has {slug}, it only fires for a
// post the visitor can see.
type Redirect struct {
	From string `yaml:"from"`
	To   string `yaml:"to"`
}

// Editor names the theme's own editor files in static/, loaded only for the admin
// after blogllermo's: CSS that sets the --bl-* variables and styles the bl-* classes,
// JS that listens for bl:* events.
type Editor struct {
	CSS string `yaml:"css"`
	JS  string `yaml:"js"`
}

// fieldTypes are the field types, in the order error messages list them.
var fieldTypes = []string{"text", "longtext", "image", "taxonomy"}

var fieldRoles = map[string]bool{"title": true, "summary": true}

func parseConfig(b []byte) (Config, error) {
	var c Config
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil {
		return c, fmt.Errorf("theme.yml: %w", err)
	}
	return c, nil
}
