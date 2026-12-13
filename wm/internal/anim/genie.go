package anim

import (
	"image"
	"math"
)

const (
	GenieStrips  = 64
	genieOpening = 0.35
	genieLag     = 0.3
)

type GenieStrip struct {
	From, Size float64
	Rect       image.Rectangle
	heading    genieHeading
}

func (s GenieStrip) Source(size image.Point) (x, y, w, h float64) {
	if s.heading.alongX() {
		return s.From * float64(size.X), 0, s.Size * float64(size.X), float64(size.Y)
	}
	return 0, s.From * float64(size.Y), float64(size.X), s.Size * float64(size.Y)
}

type genieHeading uint8

const (
	headingDown genieHeading = iota
	headingUp
	headingRight
	headingLeft
)

func genieHeadingOf(from, to image.Rectangle) genieHeading {
	dx := float64(to.Min.X + to.Max.X - from.Min.X - from.Max.X)
	dy := float64(to.Min.Y + to.Max.Y - from.Min.Y - from.Max.Y)
	switch {
	case math.Abs(dx) > math.Abs(dy) && dx < 0:
		return headingLeft
	case math.Abs(dx) > math.Abs(dy):
		return headingRight
	case dy < 0:
		return headingUp
	}
	return headingDown
}

func (h genieHeading) alongX() bool {
	return h == headingRight || h == headingLeft
}

func (h genieHeading) reversed() bool {
	return h == headingUp || h == headingLeft
}

type genieSpan struct {
	along0, along1, cross0, cross1 float64
}

func (h genieHeading) span(r image.Rectangle) genieSpan {
	s := genieSpan{float64(r.Min.Y), float64(r.Max.Y), float64(r.Min.X), float64(r.Max.X)}
	if h.alongX() {
		s = genieSpan{float64(r.Min.X), float64(r.Max.X), float64(r.Min.Y), float64(r.Max.Y)}
	}
	if h.reversed() {
		s.along0, s.along1 = -s.along1, -s.along0
	}
	return s
}

func smoothstep(t float64) float64 {
	t = min(max(t, 0), 1)
	return t * t * (3 - float64(2*t))
}

// GenieLayout cuts from into strips across the direction to to lies in and places
// them at progress p, 0 at from and 1 at to: the strips nearest to set off
// first, sliding down a funnel that narrows from from's width to to's.
func GenieLayout(out []GenieStrip, from, to image.Rectangle, p float64) []GenieStrip {
	p = min(max(p, 0), 1)
	h := genieHeadingOf(from, to)
	a, b := h.span(from), h.span(to)
	opening := min(p/genieOpening, 1)
	place := func(v float64) float64 {
		travel := smoothstep((p - float64(genieLag*(1-v))) / (1 - genieLag))
		return Lerp(a.along0+float64((a.along1-a.along0)*v), b.along0+float64((b.along1-b.along0)*v), travel)
	}
	funnel := func(at float64) float64 {
		if b.along0 <= a.along0 {
			return p
		}
		return smoothstep((at - a.along0) / (b.along0 - a.along0))
	}
	cross := func(at float64) (float64, float64) {
		k := float64(opening * funnel(at))
		return Lerp(a.cross0, b.cross0, k), Lerp(a.cross1, b.cross1, k)
	}
	out = out[:0]
	for i := range GenieStrips {
		v0, v1 := float64(float64(i)/GenieStrips), float64(float64(i+1)/GenieStrips)
		at0, at1 := place(v0), place(v1)
		lo, hi := cross(float64((at0 + at1) / 2))
		r := image.Rect(int(math.Round(lo)), int(math.Round(at0)), int(math.Round(hi)), int(math.Round(at1)))
		if h.reversed() {
			r = image.Rect(r.Min.X, -r.Max.Y, r.Max.X, -r.Min.Y)
		}
		if h.alongX() {
			r = image.Rect(r.Min.Y, r.Min.X, r.Max.Y, r.Max.X)
		}
		src := v0
		if h.reversed() {
			src = 1 - v1
		}
		out = append(out, GenieStrip{From: src, Size: v1 - v0, Rect: r, heading: h})
	}
	return out
}
