// Package render holds pure drawing and damage primitives. Nothing in here
// touches Wayland; everything is unit-testable.
package render

import (
	"image"
	"math"
)

// Rect is an axis-aligned rectangle in buffer pixel coordinates. A Rect
// with a non-positive width or height is empty and covers no pixels.
type Rect struct {
	X, Y, W, H int
}

func (r Rect) box() [4]float32 {
	return [4]float32{float32(r.X), float32(r.Y), float32(r.X + r.W), float32(r.Y + r.H)}
}

func (r Rect) rectangle() image.Rectangle {
	return image.Rect(r.X, r.Y, r.X+r.W, r.Y+r.H)
}

// Empty reports whether r covers no pixels.
func (r Rect) Empty() bool {
	return r.W <= 0 || r.H <= 0
}

// pixels is how many pixels r covers.
func (r Rect) pixels() int { return max(r.W, 0) * max(r.H, 0) }

// RectAround is the smallest rect that holds (x0, y0) to (x1, y1).
func RectAround(x0, y0, x1, y1 float64) Rect {
	x, y := int(math.Floor(x0)), int(math.Floor(y0))
	return Rect{X: x, Y: y, W: int(math.Ceil(x1)) - x, H: int(math.Ceil(y1)) - y}
}

// Contains reports whether the pixel (x, y) lies inside r. Empty rects
// contain nothing.
func (r Rect) Contains(x, y int) bool {
	if r.Empty() {
		return false
	}
	return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H
}

// Shifted returns r moved by (dx, dy).
func (r Rect) Shifted(dx, dy int) Rect {
	r.X += dx
	r.Y += dy
	return r
}

// Intersect returns the overlap of r and o. Disjoint or empty inputs yield
// an empty Rect.
func (r Rect) Intersect(o Rect) Rect {
	x1 := max(r.X, o.X)
	y1 := max(r.Y, o.Y)
	x2 := min(r.X+r.W, o.X+o.W)
	y2 := min(r.Y+r.H, o.Y+o.H)
	if x2 <= x1 || y2 <= y1 {
		return Rect{}
	}
	return Rect{X: x1, Y: y1, W: x2 - x1, H: y2 - y1}
}

// Union returns the bounding box of r and o. Empty rectangles drop out, so
// the Union of two empty rects is empty.
func (r Rect) Union(o Rect) Rect {
	if r.Empty() {
		return o
	}
	if o.Empty() {
		return r
	}
	x1 := min(r.X, o.X)
	y1 := min(r.Y, o.Y)
	x2 := max(r.X+r.W, o.X+o.W)
	y2 := max(r.Y+r.H, o.Y+o.H)
	return Rect{X: x1, Y: y1, W: x2 - x1, H: y2 - y1}
}

// Subtract returns r with o cut out, as up to four non-overlapping rects
// that tile the remainder exactly. Order is unspecified. A non-intersecting
// or empty o yields [r]; an o that covers r yields nil.
func (r Rect) Subtract(o Rect) []Rect { return r.AppendSubtract(nil, o) }

// AppendSubtract appends to dst what Subtract returns, so a caller
// cutting many rects reuses one buffer.
func (r Rect) AppendSubtract(dst []Rect, o Rect) []Rect {
	clip := r.Intersect(o)
	if clip.Empty() {
		return append(dst, r)
	}
	pieces, n := uncut(r.rectangle(), clip.rectangle())
	for _, p := range pieces[:n] {
		dst = append(dst, Rect{X: p.Min.X, Y: p.Min.Y, W: p.Dx(), H: p.Dy()})
	}
	return dst
}

// AppendSubtracted appends what is left of r outside o to out, as
// [Rect.AppendSubtract] does.
func AppendSubtracted(out []image.Rectangle, r, o image.Rectangle) []image.Rectangle {
	clip := r.Intersect(o)
	if clip.Empty() {
		return append(out, r)
	}
	pieces, n := uncut(r, clip)
	return append(out, pieces[:n]...)
}

func uncut(r, clip image.Rectangle) (pieces [4]image.Rectangle, n int) {
	for _, p := range [4]image.Rectangle{
		{Min: r.Min, Max: image.Pt(r.Max.X, clip.Min.Y)},
		{Min: image.Pt(r.Min.X, clip.Min.Y), Max: image.Pt(clip.Min.X, clip.Max.Y)},
		{Min: image.Pt(clip.Max.X, clip.Min.Y), Max: image.Pt(r.Max.X, clip.Max.Y)},
		{Min: image.Pt(r.Min.X, clip.Max.Y), Max: r.Max},
	} {
		if !p.Empty() {
			pieces[n] = p
			n++
		}
	}
	return pieces, n
}

// UnionAll returns the bounding box of all rects. Nil and empty inputs
// yield an empty Rect.
func UnionAll(rects []Rect) Rect {
	var out Rect
	for _, r := range rects {
		out = out.Union(r)
	}
	return out
}
