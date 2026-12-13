package widget

import "github.com/stubbedev/lys/lib/render"

// TextFace is how a widget's text is set: the font that shapes and
// paints it, at Px pixels. Text widgets take one TextFace rather than
// the font and its size apart, so the pair travels as one value.
type TextFace struct {
	// Font shapes and paints the text.
	Font render.Font
	// Px is the text's size in pixels.
	Px float64
}
