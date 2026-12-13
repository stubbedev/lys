package app

import (
	"fmt"
	"testing"

	"github.com/stubbedev/lys/lib/render"

	"github.com/stubbedev/lys/ui/widget"
)

// A label whose text ticks - a clock, a counter, a percentage, a media
// time - repaints the glyphs that changed, not its whole bounds, and
// the frame shows what painting the whole window shows, at 1x and 1.5x:
// a centred clock's minute turns its last digit, a start-aligned
// counter growing a digit and an end-aligned percentage shifting left
// repaint the glyphs that moved. It counts work, never time.
func TestALabelTickRepaintsTheGlyphsThatChanged(t *testing.T) {
	face, err := Font("sans", 14)
	if err != nil {
		t.Skip(err)
	}
	for _, frac := range []uint32{120, 180} {
		clock := widget.NewLabel(widget.TextFace{Font: face, Px: 40}, "12:58", 0)
		clock.SetAlignment(render.AlignCenter)
		count := widget.NewLabel(widget.TextFace{Font: face, Px: 14}, "7 items", 0)
		pct := widget.NewLabel(widget.TextFace{Font: face, Px: 14}, "9%", 0)
		pct.SetAlignment(render.AlignEnd)
		media := widget.NewLabel(widget.TextFace{Font: face, Px: 14}, "0:58 / 3:20", 0)
		root := widget.NewBox(widget.Column, 4, 8).Append(clock, false).Append(count, false).Append(pct, false).Append(media, false)
		h := newPaintHarness(root, 400, 200)
		h.wnd.frac120 = frac
		widget.SetDeviceScale(root, render.DeviceScale{Num: int(frac), Denom: 120})
		h.warm(func() { media.SetText(media.Text()) }, 3)
		h.frame()
		dev := func(r render.Rect) int { return r.W * r.H * int(frac) * int(frac) / (120 * 120) }
		steps := []struct {
			set  func()
			name string
			most int
		}{
			{func() { clock.SetText("12:59") }, "the clock's minute", dev(clock.Bounds()) / 4},
			{func() { clock.SetText("13:00") }, "the clock's hour", dev(clock.Bounds()) / 2},
			{func() { count.SetText("8 items") }, "the counter", dev(count.Bounds()) / 4},
			{func() { count.SetText("10 items") }, "the counter growing a digit", dev(count.Bounds())},
			{func() { pct.SetText("10%") }, "the percentage", dev(pct.Bounds()) / 4},
			{func() { media.SetText("0:59 / 3:20") }, "the media time", dev(media.Bounds()) / 4},
		}
		for i, s := range steps {
			s.set()
			painted, _ := h.frame()
			if painted > s.most {
				t.Errorf("%d/120: %s painted %d px, want at most %d", frac, s.name, painted, s.most)
			}
			assertShowsWholePaint(t, h, i)
		}
		count.SetText(fmt.Sprintf("%d items, and a line too long to stay in the box it was laid out in", 11))
		h.frame()
		assertShowsWholePaint(t, h, len(steps))
	}
}
