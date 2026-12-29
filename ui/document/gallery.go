package document

import (
	"image"
	"math"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

// galleryRow is pictures side by side, each with its pixels.
type galleryRow struct{ pictures []pictureRow }

// galleryGap is the space between two pictures.
func (p *page) galleryGap() int { return int(math.Round(p.px / 2)) }

// gallerySizes are the sizes of the pictures of c in a column width wide.
func (p *page) gallerySizes(c galleryRow, width int) []image.Point {
	out := make([]image.Point, len(c.pictures))
	taken := 0
	for i, one := range c.pictures {
		w, h := p.pictureSize(one.size, width)
		out[i] = image.Pt(w, h)
		taken += w
	}
	room := max(len(out), width-p.galleryGap()*(len(out)-1))
	if taken <= room {
		return out
	}
	for i, one := range c.pictures {
		w := max(1, out[i].X*room/taken)
		out[i] = image.Pt(w, pictureHeight(one.size, float64(w)))
	}
	return out
}

// across is how wide pictures of the sizes stand side by side.
func (p *page) across(sizes []image.Point) int {
	w := p.galleryGap() * (len(sizes) - 1)
	for _, s := range sizes {
		w += s.X
	}
	return w
}

func tallest(sizes []image.Point) int {
	h := 0
	for _, s := range sizes {
		h = max(h, s.Y)
	}
	return h
}

func (c galleryRow) estimate(_ metrics, _ int, cw float64) int {
	return pictureHeight(c.pictures[0].size, cw)
}

func (c galleryRow) layout(p *page, l *layout, _ row, x0, cw int) {
	for i, size := range p.gallerySizes(c, cw) {
		p.addPicture(l, c.pictures[i], render.Rect{X: x0, W: size.X, H: size.Y})
		x0 += size.X + p.galleryGap()
	}
}

func (galleryRow) paint(*render.Canvas, render.Rect, *widget.Theme, *layout) {}
