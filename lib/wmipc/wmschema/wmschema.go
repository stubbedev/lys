// Package wmschema names what lys-wm's config schema says of a string beyond
// its type, so that an editor of the config can offer what fits, and holds how
// the config writes what lys-wm and such an editor both read.
package wmschema

import "strings"

// The formats of a string.
const (
	Color     = "lys-wm-color"
	FontFile  = "lys-wm-font-file"
	IconTheme = "lys-wm-icon-theme"
	Layout    = "lys-wm-xkb-layout"
	Variant   = "lys-wm-xkb-variant"
	Options   = "lys-wm-xkb-options"
	Model     = "lys-wm-xkb-model"
	Rules     = "lys-wm-xkb-rules"
	DRMDevice = "lys-wm-drm-device"
	Action    = "lys-wm-action"
	Chord     = "lys-wm-chord"
	Command   = "lys-wm-command"
)

// AccentColor is the name a colour of the config has the desktop's accent by.
const AccentColor = "accent"

const byDescription = "desc:"

// MatchDescription is how the config names the outputs whose description
// begins with description, in place of a connector.
func MatchDescription(description string) string { return byDescription + description }

// MatchedDescription is the description that match names outputs by, if it
// does not name a connector.
func MatchedDescription(match string) (string, bool) { return strings.CutPrefix(match, byDescription) }
