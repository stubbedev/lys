package render

import (
	"strings"
	"testing"
)

// A line drawn again unchanged changes nothing; one whose last glyph
// changes changes that glyph's ink alone, inside both lines' ink, at
// 1x and 1.5x; a line past the glyphs it compares cannot vouch.
func TestTextChangeIsTheInkOfTheGlyphsThatDiffer(t *testing.T) {
	f := fixtureFace(t)
	a, b := f.Shape("12:58", 20), f.Shape("12:59", 20)
	for _, num := range []int{120, 180} {
		if r, ok := TextChange(a, 10, 30, a, 10, 30, DeviceScale{Num: num, Denom: 120}); !ok || !r.Empty() {
			t.Errorf("%d/120: an unchanged line changes %v (%v), want nothing", num, r, ok)
		}
		r, ok := TextChange(a, 10, 30, b, 10, 30, DeviceScale{Num: num, Denom: 120})
		if !ok || r.Empty() {
			t.Fatalf("%d/120: the changed minute changes %v (%v)", num, r, ok)
		}
		if lead := 10 + int(f.Shape("12:5", 20).Advance()); r.X < lead-3 || r.X+r.W > 10+int(a.Advance())+3 {
			t.Errorf("%d/120: the changed minute changes %v, want the last digit's ink from about x %d", num, r, lead)
		}
		if r, ok := TextChange(a, 10, 30, a, 11, 30, DeviceScale{Num: num, Denom: 120}); !ok || r.W < int(a.Advance()) {
			t.Errorf("%d/120: a line moved a pixel changes %v (%v), want all of it", num, r, ok)
		}
	}
	long := f.Shape(strings.Repeat("x", maxTextChangeGlyphs+1), 20)
	if _, ok := TextChange(long, 0, 30, a, 0, 30, DeviceScale{Num: 120, Denom: 120}); ok {
		t.Error("a line past the compared glyphs vouched for a change")
	}
}
