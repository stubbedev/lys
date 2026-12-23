package render

import "github.com/stubbedev/lys/lib/hexcolor"

// ParseHex reads a CSS hex color — #rgb, #rgba, #rrggbb or #rrggbbaa,
// in straight alpha, a short form doubling each digit — into a
// premultiplied Color through [RGBA].
func ParseHex(s string) (Color, bool) {
	c, ok := ParseStraightHex(s)
	return RGBA(c.R, c.G, c.B, c.A), ok
}

// ParseStraightHex reads the forms [ParseHex] reads, keeping straight alpha.
func ParseStraightHex(s string) (Straight, bool) {
	c, ok := hexcolor.Parse(s)
	return straightOf(c), ok
}

// FormatHex writes c as the hex form [ParseHex] reads back, in straight
// alpha: #rrggbb when opaque, #rrggbbaa otherwise.
func FormatHex(c Color) string {
	return FormatStraightHex(straightOf(c.Straight()))
}

// FormatStraightHex writes c as [FormatHex] does, without unpremultiplying.
func FormatStraightHex(c Straight) string {
	return hexcolor.RGBA{c.R, c.G, c.B, c.A}.String()
}
