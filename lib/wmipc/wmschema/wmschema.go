// Package wmschema names what lys-wm's config schema says of a string beyond
// its type, so that an editor of the config can offer what fits.
package wmschema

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
