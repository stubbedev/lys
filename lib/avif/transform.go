package avif

import (
	"fmt"
	"image"
)

// raster is the pixel buffer of one of the image types toImage makes.
type raster struct {
	pix           []uint8
	stride, bpp   int
	width, height int
}

func rasterOf(img image.Image) raster {
	switch m := img.(type) {
	case *image.RGBA:
		return raster{m.Pix, m.Stride, 4, m.Rect.Dx(), m.Rect.Dy()}
	case *image.NRGBA:
		return raster{m.Pix, m.Stride, 4, m.Rect.Dx(), m.Rect.Dy()}
	case *image.RGBA64:
		return raster{m.Pix, m.Stride, 8, m.Rect.Dx(), m.Rect.Dy()}
	case *image.NRGBA64:
		return raster{m.Pix, m.Stride, 8, m.Rect.Dx(), m.Rect.Dy()}
	}
	panic(fmt.Sprintf("avif: no raster for a %T", img))
}

// like is r as an image of the same type as img.
func (r raster) like(img image.Image) image.Image {
	rect := image.Rect(0, 0, r.width, r.height)
	switch img.(type) {
	case *image.RGBA:
		return &image.RGBA{Pix: r.pix, Stride: r.stride, Rect: rect}
	case *image.NRGBA:
		return &image.NRGBA{Pix: r.pix, Stride: r.stride, Rect: rect}
	case *image.RGBA64:
		return &image.RGBA64{Pix: r.pix, Stride: r.stride, Rect: rect}
	}
	return &image.NRGBA64{Pix: r.pix, Stride: r.stride, Rect: rect}
}

func (r raster) at(x, y int) []uint8 {
	o := y*r.stride + x*r.bpp
	return r.pix[o : o+r.bpp : o+r.bpp]
}

// apply shows img as t says: the clean aperture cut out, turned, then
// mirrored, as libavif's avifdec applies them.
func (t transform) apply(img image.Image) image.Image {
	if t.crop == nil && t.turns == 0 && !t.mirror {
		return img
	}
	r := rasterOf(img)
	if c := t.crop; c != nil {
		o := c.y*r.stride + c.x*r.bpp
		r = raster{pix: r.pix[o:], stride: r.stride, bpp: r.bpp, width: c.width, height: c.height}
	}
	if t.turns != 0 {
		r = r.turn(t.turns)
	} else if t.crop != nil {
		r = r.compact()
	}
	if t.mirror {
		r.mirror(t.mirrorX)
	}
	return r.like(img)
}

// compact is r copied into a buffer of its own size.
func (r raster) compact() raster {
	out := raster{pix: make([]uint8, r.width*r.height*r.bpp), stride: r.width * r.bpp, bpp: r.bpp, width: r.width, height: r.height}
	for y := range r.height {
		copy(out.pix[y*out.stride:(y+1)*out.stride], r.pix[y*r.stride:])
	}
	return out
}

// turn is r turned quarter turns anti-clockwise.
func (r raster) turn(quarter int) raster {
	w, h := r.width, r.height
	if quarter%2 == 1 {
		w, h = h, w
	}
	out := raster{pix: make([]uint8, w*h*r.bpp), stride: w * r.bpp, bpp: r.bpp, width: w, height: h}
	for y := range r.height {
		for x := range r.width {
			dx, dy := x, y
			switch quarter {
			case 1:
				dx, dy = y, r.width-1-x
			case 2:
				dx, dy = r.width-1-x, r.height-1-y
			case 3:
				dx, dy = r.height-1-y, x
			}
			copy(out.at(dx, dy), r.at(x, y))
		}
	}
	return out
}

// mirror flips r in place: left for right about a vertical axis when
// leftRight, top for bottom otherwise.
func (r raster) mirror(leftRight bool) {
	if leftRight {
		tmp := make([]uint8, r.bpp)
		for y := range r.height {
			for x := range r.width / 2 {
				a, b := r.at(x, y), r.at(r.width-1-x, y)
				copy(tmp, a)
				copy(a, b)
				copy(b, tmp)
			}
		}
		return
	}
	n := r.width * r.bpp
	tmp := make([]uint8, n)
	for y := range r.height / 2 {
		a, b := r.pix[y*r.stride:y*r.stride+n], r.pix[(r.height-1-y)*r.stride:(r.height-1-y)*r.stride+n]
		copy(tmp, a)
		copy(a, b)
		copy(b, tmp)
	}
}

// size is the shown size of a w x h picture.
func (t transform) size(w, h int) (int, int) {
	if t.crop != nil {
		w, h = t.crop.width, t.crop.height
	}
	if t.turns%2 == 1 {
		w, h = h, w
	}
	return w, h
}
