package render

import (
	"bytes"
	"testing"
)

type roundedShape struct {
	name  string
	r     Rect
	radii Corners
	scale DeviceScale
	col   Color
	clip  Rect
}

func roundedShapes() []roundedShape {
	return []roundedShape{
		{"panel", Rect{X: 10, Y: 12, W: 980, H: 780}, UniformCorners(16), DeviceScale{Num: 1, Denom: 1}, RGBA(20, 40, 60, 180), Rect{}},
		{"scaled", Rect{X: 3, Y: 5, W: 600, H: 400}, Corners{TopLeft: 12, TopRight: 4, BottomRight: 30, BottomLeft: 0}, DeviceScale{Num: 3, Denom: 2}, RGBA(200, 10, 90, 255), Rect{}},
		{"pill", Rect{X: 7, Y: 9, W: 400, H: 41}, UniformCorners(999), DeviceScale{Num: 5, Denom: 4}, RGBA(0, 0, 0, 77), Rect{}},
		{"circle", Rect{X: 20, Y: 20, W: 301, H: 301}, UniformCorners(200), DeviceScale{Num: 1, Denom: 1}, RGBA(90, 90, 255, 255), Rect{}},
		{"clipped", Rect{X: 0, Y: 0, W: 700, H: 500}, UniformCorners(24), DeviceScale{Num: 1, Denom: 1}, RGBA(10, 120, 10, 128), Rect{X: 5, Y: 30, W: 600, H: 300}},
		{"square", Rect{X: 4, Y: 4, W: 500, H: 300}, Corners{}, DeviceScale{Num: 1, Denom: 1}, RGBA(10, 10, 10, 30), Rect{}},
	}
}

func (s roundedShape) canvas() *Canvas {
	const w, h = 1100, 900
	cv := NewScaled(make([]byte, Stride(w)*h), Stride(w), w, h, s.scale)
	cv.Clear(cv.Rect(), RGB(240, 230, 220))
	if !s.clip.Empty() {
		cv.clip = cv.clip.Intersect(s.clip)
	}
	cv.ResetTouched()
	return cv
}

func TestRoundedRectEvaluatesItsDistanceOnlyAlongItsEdges(t *testing.T) {
	for _, s := range roundedShapes() {
		if s.radii != UniformCorners(s.radii.TopLeft) {
			continue
		}
		t.Run(s.name, func(t *testing.T) {
			got := s.canvas()
			got.RoundedRect(s.r, s.radii.TopLeft, s.col)
			want := s.canvas()
			full := want.MapRect(s.r)
			box := want.clip.Intersect(full)
			rad := RoundedRadius(full, s.radii.TopLeft, s.scale)
			for y := box.Y; y < box.Y+box.H; y++ {
				for x := box.X; x < box.X+box.W; x++ {
					blendCovF(want, x, y, s.col, EdgeCoverage(RoundRectDistance(float32(x)+0.5, float32(y)+0.5, full.box(), rad)))
				}
			}
			checkCoverageRows(t, got, want, box)
		})
	}
}

func TestRoundedRectCornersEvaluatesItsDistanceOnlyAlongItsEdges(t *testing.T) {
	for _, s := range roundedShapes() {
		t.Run(s.name, func(t *testing.T) {
			got := s.canvas()
			got.RoundedRectCorners(s.r, s.radii, s.col)
			want := s.canvas()
			b, rc := want.devBox(s.r, s.radii)
			sp := want.span(b)
			for y := sp.Y; y < sp.Y+sp.H; y++ {
				for x := sp.X; x < sp.X+sp.W; x++ {
					blendCovF(want, x, y, s.col, EdgeCoverage(BoxDistance(float32(x)+0.5, float32(y)+0.5, b.array(), rc)))
				}
			}
			checkCoverageRows(t, got, want, sp)
		})
	}
}

func checkCoverageRows(t *testing.T, got, want *Canvas, box Rect) {
	t.Helper()
	if !bytes.Equal(got.data, want.data) {
		t.Error("the painted shape differs from evaluating every pixel")
	}
	if got.Touched() != want.Touched() {
		t.Errorf("touched %d pixels, want the %d the shape covers", got.Touched(), want.Touched())
	}
	if limit := 4 * (2*box.W + 2*box.H); got.sdEvals > limit {
		t.Errorf("evaluated the distance %d times over a %dx%d box, want at most %d, four times its perimeter", got.sdEvals, box.W, box.H, limit)
	}
}

func TestAClippedAwayRoundedRectEvaluatesNothing(t *testing.T) {
	cv := roundedShapes()[0].canvas()
	cv.clip = Rect{X: 1050, Y: 850, W: 10, H: 10}
	cv.RoundedRect(Rect{X: 10, Y: 10, W: 400, H: 300}, 16, RGBA(0, 0, 0, 128))
	cv.RoundedRectCorners(Rect{X: 10, Y: 10, W: 400, H: 300}, UniformCorners(16), RGBA(0, 0, 0, 128))
	if cv.sdEvals != 0 || cv.Touched() != 0 {
		t.Errorf("a shape outside the clip evaluated %d distances and touched %d pixels, want none", cv.sdEvals, cv.Touched())
	}
}
