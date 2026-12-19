package style

// ParseColor parses a serialized color (a computed `color` or
// `background-color` value, or any CSS color) as the cascade would. It reports
// false when s is not exactly one color. The checker uses it to read computed
// colors in any color space.
func ParseColor(s string) (Color, bool) {
	v, ok := textValue(s)
	if !ok {
		return Color{}, false
	}
	cc := &colorCtx{}
	c := v.cursor()
	col, ok := cc.parseColor(c)
	if !ok || !c.done() {
		return Color{}, false
	}
	return col, true
}
