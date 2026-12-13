package compositor

import (
	"image"
	"math"

	swlr "github.com/stubbedev/lys/wm/internal/protocol/server/wlrlayershell"
	"github.com/stubbedev/lys/wm/internal/shell"
)

type arranged struct {
	box image.Rectangle
	ok  bool
}

func centred(lo, span, size int) int {
	return lo + int(math.Round(float64(float64(span)/2)-float64(float64(size)/2)))
}

type layerAxis struct {
	lo, span, size     int
	marginLo, marginHi int
	anchorLo, anchorHi bool
}

func layerAxes(bounds image.Rectangle, size image.Point, anchor shell.Edges) (x, y layerAxis) {
	x = layerAxis{lo: bounds.Min.X, span: bounds.Dx(), size: size.X, anchorLo: anchor.Has(swlr.ZwlrLayerSurfaceV1AnchorLeft), anchorHi: anchor.Has(swlr.ZwlrLayerSurfaceV1AnchorRight)}
	y = layerAxis{lo: bounds.Min.Y, span: bounds.Dy(), size: size.Y, anchorLo: anchor.Has(swlr.ZwlrLayerSurfaceV1AnchorTop), anchorHi: anchor.Has(swlr.ZwlrLayerSurfaceV1AnchorBottom)}
	return x, y
}

func (a layerAxis) align() int {
	switch {
	case a.anchorLo == a.anchorHi:
		return centred(a.lo, a.span, a.size)
	case a.anchorLo:
		return a.lo
	}
	return a.lo + a.span - a.size
}

func (a layerAxis) place() (int, int) {
	start := a.lo
	if a.size != 0 {
		start = a.align()
	}
	switch {
	case a.size == 0:
		return start + a.marginLo, a.span - a.marginLo - a.marginHi
	case a.anchorLo && a.anchorHi:
	case a.anchorLo:
		start += a.marginLo
	case a.anchorHi:
		start -= a.marginHi
	}
	return start, a.size
}

func within(slot image.Rectangle, size image.Point, anchor shell.Edges) image.Rectangle {
	if size.X <= 0 || size.Y <= 0 || size == slot.Size() {
		return slot
	}
	ax, ay := layerAxes(slot, size, anchor)
	x, y := ax.align(), ay.align()
	return image.Rectangle{Min: image.Pt(x, y), Max: image.Pt(x+size.X, y+size.Y)}
}

func exclusiveEdge(s shell.LayerState) shell.Edges {
	const (
		top    = swlr.ZwlrLayerSurfaceV1AnchorTop
		bottom = swlr.ZwlrLayerSurfaceV1AnchorBottom
		left   = swlr.ZwlrLayerSurfaceV1AnchorLeft
		right  = swlr.ZwlrLayerSurfaceV1AnchorRight
	)
	if s.ExclusiveEdge != 0 {
		return s.ExclusiveEdge
	}
	switch s.Anchor {
	case top, top | left | right:
		return top
	case bottom, bottom | left | right:
		return bottom
	case left, left | top | bottom:
		return left
	case right, right | top | bottom:
		return right
	}
	return 0
}

func reserve(usable image.Rectangle, s shell.LayerState) image.Rectangle {
	if s.ExclusiveZone <= 0 {
		return usable
	}
	m := s.Margin
	switch exclusiveEdge(s) {
	case swlr.ZwlrLayerSurfaceV1AnchorTop:
		if d := s.ExclusiveZone + m.Top; d > 0 {
			usable.Min.Y += d
		}
	case swlr.ZwlrLayerSurfaceV1AnchorBottom:
		if d := s.ExclusiveZone + m.Bottom; d > 0 {
			usable.Max.Y -= d
		}
	case swlr.ZwlrLayerSurfaceV1AnchorLeft:
		if d := s.ExclusiveZone + m.Left; d > 0 {
			usable.Min.X += d
		}
	case swlr.ZwlrLayerSurfaceV1AnchorRight:
		if d := s.ExclusiveZone + m.Right; d > 0 {
			usable.Max.X -= d
		}
	}
	return usable
}

func arrangeLayers(full image.Rectangle, states []shell.LayerState) ([]arranged, image.Rectangle) {
	out := make([]arranged, len(states))
	usable := full
	for _, exclusive := range []bool{true, false} {
		for layer := swlr.ZwlrLayerShellV1LayerBackground; layer <= swlr.ZwlrLayerShellV1LayerOverlay; layer++ {
			for i, s := range states {
				if s.Layer != layer || (s.ExclusiveZone > 0) != exclusive {
					continue
				}
				bounds := usable
				if s.ExclusiveZone == -1 {
					bounds = full
				}
				ax, ay := layerAxes(bounds, s.Size, s.Anchor)
				ax.marginLo, ax.marginHi = s.Margin.Left, s.Margin.Right
				ay.marginLo, ay.marginHi = s.Margin.Top, s.Margin.Bottom
				x, w := ax.place()
				y, h := ay.place()
				if w <= 0 || h <= 0 {
					continue
				}
				out[i] = arranged{image.Rect(x, y, x+w, y+h), true}
				usable = reserve(usable, s)
			}
		}
	}
	return out, usable
}
