package widget

import (
	"image"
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
