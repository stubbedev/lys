package widget

import (
	"bytes"
	"image"
	"image/draw"
	"testing"

	"github.com/stubbedev/lys/lib/render"
)

func pickAt(t *testing.T, s *ScreenPick, p Point) (render.Color, bool) {
	t.Helper()
	var got render.Color
	picks := 0
	s.OnPick = func(c render.Color) { got = c; picks++ }
	s.ClickAt(p)
	if picks > 1 {
		t.Fatalf("a click at %v picked %d times", p, picks)
	}
	return got, picks == 1
}

func devCentre(logical int) int { return (2*logical + 1) * gridNum / (2 * gridDenom) }

func srcColor(img *image.RGBA, x, y int) render.Color {
	c := img.RGBAAt(x, y)
	return render.RGBA(c.R, c.G, c.B, c.A)
}

func TestTheEyedropperPicksThePixelShownUnderTheClickAtAFractionalScale(t *testing.T) {
	for _, at := range oddOrigins {
		src := patternRGBA(gridDev, gridDev)
		s := NewScreenPick(src)
		data := paintBoxAt(s, s.Paint, at[0], at[1])
		for _, off := range [][2]int{{0, 0}, {1, 1}, {20, 11}, {31, 17}, {gridSide - 1, gridSide - 1}} {
			p := Point{X: at[0] + off[0], Y: at[1] + off[1]}
			got, ok := pickAt(t, s, p)
			want := px(data, gridCanvas, devCentre(p.X), devCentre(p.Y))
			if !ok || got != want {
				t.Errorf("at %v: a click at %v picked %v (%v), want %v, the pixel drawn under it", at, p, got, ok, want)
			}
		}
	}
}

func TestTheEyedropperClampsClicksPastTheCaptureToItsEdge(t *testing.T) {
	src := patternRGBA(gridDev, gridDev/2)
	s := NewScreenPick(src)
	at := [2]int{7, 10}
	paintBoxAt(s, s.Paint, at[0], at[1])
	last := gridDev - 1
	for _, tc := range []struct {
		name string
		p    Point
		x, y int
	}{
		{"the letterbox above the capture", Point{X: at[0], Y: at[1]}, 1, 0},
		{"the letterbox below the capture", Point{X: at[0] + gridSide - 1, Y: at[1] + gridSide - 1}, last, gridDev/2 - 1},
		{"left of the view", Point{X: at[0] - 5, Y: at[1] + gridSide/2}, 0, gridDev / 4},
		{"right of the view", Point{X: at[0] + gridSide + 5, Y: at[1] + gridSide/2}, last, gridDev / 4},
	} {
		got, ok := pickAt(t, s, tc.p)
		if want := srcColor(src, tc.x, tc.y); !ok || got != want {
			t.Errorf("%s: a click at %v picked %v (%v), want source pixel %d,%d's %v", tc.name, tc.p, got, ok, tc.x, tc.y, want)
		}
	}
}

func TestAClickBeforeTheEyedropperDrawsPicksNothing(t *testing.T) {
	s := NewScreenPick(patternRGBA(4, 4))
	if got, ok := pickAt(t, s, Point{X: 1, Y: 1}); ok {
		t.Errorf("a click on an undrawn eyedropper picked %v", got)
	}
}

func offsetCapture(w, h int, at image.Point) (*image.RGBA, *image.RGBA) {
	whole := patternRGBA(at.X+w+5, at.Y+h+5)
	capture := whole.SubImage(image.Rectangle{Min: at, Max: at.Add(image.Pt(w, h))}).(*image.RGBA)
	zeroBased := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(zeroBased, zeroBased.Rect, capture, capture.Rect.Min, draw.Src)
	return capture, zeroBased
}

func TestTheEyedropperDrawsACaptureWhoseBoundsStartPastTheOrigin(t *testing.T) {
	for _, tc := range []struct {
		name string
		w, h int
	}{
		{"one to one", gridDev, gridDev},
		{"scaled to fit", 2 * gridDev, gridDev},
	} {
		capture, zeroBased := offsetCapture(tc.w, tc.h, image.Pt(13, 7))
		at := [2]int{7, 10}
		s := NewScreenPick(capture)
		got := paintBoxAt(s, s.Paint, at[0], at[1])
		ref := NewScreenPick(zeroBased)
		if want := paintBoxAt(ref, ref.Paint, at[0], at[1]); !bytes.Equal(got, want) {
			t.Errorf("%s: a capture at %v drew other pixels than the same capture at 0,0", tc.name, capture.Rect.Min)
		}
	}
}

func TestTheEyedropperPicksTheShownPixelOfACaptureWhoseBoundsStartPastTheOrigin(t *testing.T) {
	capture, _ := offsetCapture(gridDev, gridDev, image.Pt(13, 7))
	s := NewScreenPick(capture)
	data := paintBoxAt(s, s.Paint, 0, 0)
	for _, p := range []Point{{X: 0, Y: 0}, {X: 31, Y: 17}, {X: gridSide - 1, Y: gridSide - 1}} {
		got, ok := pickAt(t, s, p)
		x, y := capture.Rect.Min.X+devCentre(p.X), capture.Rect.Min.Y+devCentre(p.Y)
		if want := srcColor(capture, x, y); !ok || got != want {
			t.Errorf("a click at %v picked %v (%v), want capture pixel %d,%d's %v", p, got, ok, x, y, want)
		}
		if shown := px(data, gridCanvas, devCentre(p.X), devCentre(p.Y)); got != shown {
			t.Errorf("a click at %v picked %v, but %v is drawn under it", p, got, shown)
		}
	}
}
