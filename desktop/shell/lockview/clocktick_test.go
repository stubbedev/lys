package lockview

import (
	"bytes"
	"image"
	"testing"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"

	"github.com/stubbedev/lys/desktop/shell/treetest"
)

// tickFrames is the lock screen at the owner's laptop size, 1920x1200 at
// scale 1.5, its clock reading 09:41, drawn and settled.
func tickFrames(t *testing.T, opaque bool) (*Surface, *treetest.Frames) {
	t.Helper()
	treetest.PinFrameClock(t)
	s := glassSurface(t, wallpaper(800, 500), opaque, "09:41")
	d := treetest.NewFrames(treetest.DrawRaster)
	d.Start(t, s.Root, 1920, 1200, 180, render.Color(0xff000000))
	d.Settle(t, 4)
	return s, d
}

// A minute tick repaints the clock's glyphs, not the width of the
// screen: the clock is laid out at its own width, centred, so the
// damage of its new text is the union of the old and the new text's
// boxes, in ink as in glass. It counts work, never time.
func TestAClockTickRepaintsOnlyTheClock(t *testing.T) {
	for _, c := range []struct {
		name   string
		opaque bool
	}{{"ink", true}, {"glass", false}} {
		t.Run(c.name, func(t *testing.T) {
			s, d := tickFrames(t, c.opaque)
			s.Prompt.SetTime("09:42", "Saturday 28 November")
			f := d.Frame(t)
			clock := d.DeviceRect(widget.InkOutset(s.Prompt.Clock).Grow(s.Prompt.Clock.Bounds()))
			screen := d.DeviceRect(render.Rect{W: 1920, H: 1200})
			t.Logf("tick painted %d device px, the clock's box %v", f.Painted, clock)
			if clock.W > screen.W/2 {
				t.Errorf("the clock is laid out %d device px wide on a %d px screen, want its own width", clock.W, screen.W)
			}
			if f.Painted > clock.W*clock.H {
				t.Errorf("the tick painted %d device px, want at most the clock's box, %d", f.Painted, clock.W*clock.H)
			}
		})
	}
}

// A minute change composites the glass only where the digit that
// changed reaches, and the face it makes is the face a whole composite
// makes. It counts work, never time.
func TestAMinuteChangeCompositesOnlyTheDigitThatChanged(t *testing.T) {
	s, d := tickFrames(t, false)
	g := s.Prompt.glass
	whole := g.shown.out.W * g.shown.out.H
	before := g.composed
	s.Prompt.SetTime("09:42", "Saturday 28 November")
	d.Frame(t)
	got := g.composed - before
	t.Logf("the minute change composited %d device px of the face's %d", got, whole)
	if got == 0 || got > whole/3 {
		t.Errorf("the minute change composited %d device px, want the last digit's reach, at most a third of the face's %d", got, whole)
	}
	f := g.shown
	full := &glassFace{key: f.key, glyphs: f.glyphs, frost: f.frost}
	mask := maskOf(f.glyphs, f.key.dev)
	full.out = full.extent(mask)
	full.img.RGBA = image.NewRGBA(image.Rect(0, 0, full.out.W, full.out.H))
	full.fill(mask, full.out)
	if full.out != f.out || !bytes.Equal(full.img.Pix, f.img.Pix) {
		t.Error("the face composited in part differs from the whole composite of the same glyphs")
	}
}
