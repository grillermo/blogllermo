// Package assets holds the editor files blogllermo serves at /_bl/ to the signed-in admin.
package assets

import "embed"

//go:embed blogllermo.js bl-base.css
var FS embed.FS
