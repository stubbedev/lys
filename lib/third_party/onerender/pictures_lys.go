package onerender

import (
	"math"
	"regexp"
)

// PictureName names a picture a document shows: its address, resolved
// against the document's base, and whether it shows as stored, whatever
// orientation it records (image-orientation: none).
type PictureName struct {
	Address string
	Stored  bool
}

// PictureSource is a host that decodes the pictures of a document itself
// ([Options].Pictures): the picture name names, whose encoded bytes read
// gives, or false for one that does not show. The page asks as it lays out
// and as it paints.
type PictureSource func(name PictureName, read func() ([]byte, bool)) (Picture, bool)

// Picture is a picture of a [PictureSource].
type Picture interface {
	// Size is the picture's natural size in px, both sides positive.
	Size() (w, h int)
	// Pixels are the picture's pixels to draw it w by h device pixels
	// large, at most its natural size; false while there are none, and
	// nothing is drawn in its place. A host whose picture gets its pixels
	// later draws again what [Page.PictureDamage] covers.
	Pixels(w, h int) (PicturePixels, bool)
}

// PicturePixels is a raster of a whole picture, at any scale: straight-alpha
// RGBA, four bytes per pixel, rows top to bottom and W pixels apart.
type PicturePixels struct {
	W, H int
	Pix  []byte
}

// picture asks the host's [PictureSource] for the picture at url.
func (p *Page) picture(url string, stored bool) (Picture, bool) {
	return p.opts.Pictures(PictureName{Address: p.resolveURL(url), Stored: stored}, func() ([]byte, bool) {
		data, _, ok := p.resource(url)
		return data, ok
	})
}

// vector is the SVG document at url, which the page draws itself also where a
// host decodes its pictures.
func (p *Page) vector(url string) (data []byte, mime string, ok bool) {
	const inline = "data:"
	if hasPrefix(asciiLower(url[:min(len(url), len(inline))]), inline) && !hasPrefix(asciiLower(url[:min(len(url), len(inline)+len(svgMIME))]), inline+svgMIME) {
		return nil, "", false
	}
	data, mime, ok = p.resource(url)
	return data, mime, ok && len(data) > 0 && (mime == svgMIME || svgLike(data)) && (p.opts.Pictures == nil || !svgPictureTag.Match(data))
}

const svgMIME = "image/svg+xml"

// svgPicture are the SVG elements that name a picture, svgPictureTag one of
// them in a document. Where a host decodes the page's pictures nothing would
// bound those: a drawing in the page goes without them, and a document with
// one is not drawn.
var (
	svgPicture    = map[string]bool{"image": true, "feimage": true}
	svgPictureTag = regexp.MustCompile(`(?i)<(?:[\w.-]+:)?(?:fe)?image\b`)
)

// altEdge is how much of the text's colour the edge of a missing picture's
// box has.
const altEdge = 0.35

// altBoxStyle is the style of the box that shows the alternative text of the
// image element id in place of its picture: as large as the text, or as the
// picture where st or its attributes say how large that is, for the page not
// to move when it loads. That one has an edge, and its text is cut to it.
func (p *Page) altBoxStyle(id NodeID, st *Style) *Style {
	c := *st
	if c.Display == DisplayInline {
		c.Display = DisplayInlineBlock
	}
	ratio := p.attrRatio(id)
	auto := func(l Length) bool { return l.Kind == LengthAuto }
	if auto(st.Width) && auto(st.Height) || ratio == 0 && (auto(st.Width) || auto(st.Height)) {
		if st.Display == DisplayInline {
			c.Width, c.Height = Length{}, Length{}
		}
		return &c
	}
	if auto(st.Width) || auto(st.Height) {
		c.AspectRatio, c.AspectAuto = ratio, false
	}
	c.OverflowX, c.OverflowY = OverflowHidden, OverflowHidden
	if c.BorderWidth == ([4]float64{}) && c.Paint.Outline == (OutlineSpec{}) {
		edge := c.Color
		edge.A *= altEdge
		c.Paint.Outline = OutlineSpec{Style: BorderSolid, Width: 1, Offset: -1, Color: edge}
	}
	return &c
}

// pictureBehind is the host's picture behind a handle of the last paint, a
// nested document's too; nil for another image.
func (p *Page) pictureBehind(h ImageHandle) Picture {
	if h > 0xffff {
		if np, nh := p.frameHandle(h); np != p {
			return np.pictureBehind(nh)
		}
		return nil
	}
	if h < 1 || int(h) > len(p.imgs.list) {
		return nil
	}
	return p.imgs.list[h-1].pic
}

// DrawnPicture is a picture as an image item draws it: its pixels, nil
// while there are none, and the part of them the item shows.
type DrawnPicture struct {
	PicturePixels
	Src Rect
}

// PictureToDraw is the picture an image item shows w by h device pixels
// large, for a rasterizer; false for an image that is not from the page's
// [PictureSource].
func (p *Page) PictureToDraw(d *ImageData, w, h float64) (DrawnPicture, bool) {
	pic := p.pictureBehind(d.Image)
	if pic == nil {
		return DrawnPicture{}, false
	}
	pw, ph := pic.Size()
	nw, nh := float64(pw), float64(ph)
	src := d.Src
	if !(src.W > 0 && src.H > 0) {
		src = Rect{W: nw, H: nh}
	}
	px, ok := pic.Pixels(pixelsAcross(nw*w/src.W, pw), pixelsAcross(nh*h/src.H, ph))
	if !ok {
		return DrawnPicture{}, true
	}
	kx, ky := float64(px.W)/nw, float64(px.H)/nh
	return DrawnPicture{px, Rect{float64(src.X * kx), float64(src.Y * ky), float64(src.W * kx), float64(src.H * ky)}}, true
}

// pixelsSlack is how far past a whole number of device pixels a length may
// lie by rounding alone.
const pixelsSlack = 1e-6

// pixelsAcross is the whole pixels a side drawn length device pixels long
// needs, 1 to natural.
func pixelsAcross(length float64, natural int) int {
	if !(length > 1) {
		return 1
	}
	return int(math.Min(math.Ceil(length-pixelsSlack), float64(natural)))
}

// PictureDamage adds to d the root bounds of every item of l, a list this
// page painted, that draws pic.
func (p *Page) PictureDamage(l *DisplayList, pic Picture, d *DamageRegion) {
	for i := range l.items {
		it := &l.items[i]
		if it.Kind == ItemImage && p.pictureBehind(l.images[it.aux].Image) == pic {
			d.Add(it.Root)
		}
	}
}
