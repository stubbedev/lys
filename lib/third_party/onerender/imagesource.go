package onerender

import (
	"image"
	"image/color"
	"math"
)

// ImageInfo is a host's answer for one image address ([Options.ImageSource]).
//
// A host that draws the display list itself, on a GPU for instance, answers
// with the natural size and a Handle of its own and never gives pixels: the
// list's image items carry the handle ([ImageData.Host]). A host that has the
// pixels in memory sets Pixels instead, and [Page.ImagePixels] serves them to
// the rasterizer (and to any other backend that asks).
type ImageInfo struct {
	// Width and Height are the natural size in CSS px. When either is not
	// positive and Pixels is set, the size of Pixels is used. An answer with
	// no usable size is treated as an image that failed to load.
	Width, Height float64
	// Handle is an opaque value the display list carries for the image; zero
	// means none.
	Handle uint64
	// Pixels is the decoded image, optional. It is read when a backend asks
	// for pixels and is not modified. Its orientation is taken as upright.
	Pixels image.Image
}

// hostImageInfo is an [ImageInfo] after checking, kept for the life of the
// page.
type hostImageInfo struct {
	w, h   float64
	handle uint64
	img    image.Image
}

func (h *hostImageInfo) pixels() (w, hgt int, rgba []byte) {
	if h.img == nil {
		return 0, 0, nil
	}
	b := h.img.Bounds()
	w, hgt = b.Dx(), b.Dy()
	if w <= 0 || hgt <= 0 || w > 1<<15 || hgt > 1<<15 || w*hgt > 1<<26 {
		return 0, 0, nil
	}
	rgba = make([]byte, 0, w*hgt*4)
	if n, ok := h.img.(*image.NRGBA); ok {
		for y := b.Min.Y; y < b.Max.Y; y++ {
			o := n.PixOffset(b.Min.X, y)
			rgba = append(rgba, n.Pix[o:o+w*4]...)
		}
		return w, hgt, rgba
	}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := color.NRGBAModel.Convert(h.img.At(x, y)).(color.NRGBA)
			rgba = append(rgba, c.R, c.G, c.B, c.A)
		}
	}
	return w, hgt, rgba
}

// hostImage asks the host's image source about an address, once per address
// for the life of the page when it answers. Addresses that are data: URLs
// stay with the page; the source sees the others resolved against the base.
func (p *Page) hostImage(u string) (*hostImageInfo, bool) {
	if p.opts.ImageSource == nil || u == "" || (len(u) > 5 && u[:5] == "data:") {
		return nil, false
	}
	if _, own := p.store[u]; own {
		return nil, false
	}
	u = p.resolveURL(u)
	if hi, ok := p.hostImgs[u]; ok {
		return hi, true
	}
	if _, own := p.store[u]; own {
		return nil, false
	}
	info, ok := p.opts.ImageSource(u)
	if !ok {
		return nil, false
	}
	w, h := info.Width, info.Height
	if info.Pixels != nil && !(w > 0 && h > 0) {
		b := info.Pixels.Bounds()
		w, h = float64(b.Dx()), float64(b.Dy())
	}
	if !(w > 0 && h > 0) || math.IsInf(w, 0) || math.IsInf(h, 0) || w > 1e7 || h > 1e7 {
		return nil, false
	}
	hi := &hostImageInfo{w: w, h: h, handle: info.Handle, img: info.Pixels}
	if p.hostImgs == nil {
		p.hostImgs = map[string]*hostImageInfo{}
	}
	if len(p.hostImgs) < maxPageImages {
		p.hostImgs[u] = hi
	}
	return hi, true
}

// hostHandle returns the host handle of the image behind a page handle, or
// zero.
func (p *Page) hostHandle(h ImageHandle) uint64 {
	if h < 1 || int(h) > len(p.imgs.list) || p.imgs.list[h-1].host == nil {
		return 0
	}
	return p.imgs.list[h-1].host.handle
}

// HostImage returns the handle the host's [ImageInfo] gave for the image
// behind a page [ImageHandle] of the last paint. ok is false for an image the
// host did not supply, or one it gave no handle for.
func (p *Page) HostImage(h ImageHandle) (handle uint64, ok bool) {
	if h > 0xffff {
		if np, nh := p.frameHandle(h); np != p {
			return np.HostImage(nh)
		}
		return 0, false
	}
	v := p.hostHandle(h)
	return v, v != 0
}
