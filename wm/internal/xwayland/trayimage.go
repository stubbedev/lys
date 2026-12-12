package xwayland

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"math/bits"

	"github.com/stubbedev/lys/wm/internal/xdamage"
	"github.com/stubbedev/lys/wm/third_party/xgb/xproto"
)

type pixelFormat struct {
	bpp, pad         int
	order            binary.ByteOrder
	red, green, blue uint32
	alpha            uint32
}

type pixelFormats struct {
	order   binary.ByteOrder
	formats []xproto.Format
	visuals map[xproto.Visualid]xproto.VisualInfo
}

func newPixelFormats(setup *xproto.SetupInfo, screen *xproto.ScreenInfo) pixelFormats {
	f := pixelFormats{order: binary.LittleEndian, formats: setup.PixmapFormats, visuals: map[xproto.Visualid]xproto.VisualInfo{}}
	if setup.ImageByteOrder == xproto.ImageOrderMSBFirst {
		f.order = binary.BigEndian
	}
	for _, d := range screen.AllowedDepths {
		for _, v := range d.Visuals {
			f.visuals[v.VisualId] = v
		}
	}
	return f
}

func (f pixelFormats) of(depth byte, visual xproto.Visualid) (pixelFormat, error) {
	v, ok := f.visuals[visual]
	switch {
	case !ok:
		return pixelFormat{}, fmt.Errorf("visual %#x is not on the screen", visual)
	case v.Class != xproto.VisualClassTrueColor && v.Class != xproto.VisualClassDirectColor:
		return pixelFormat{}, fmt.Errorf("visual %#x is of class %d, not true or direct colour", visual, v.Class)
	}
	p := pixelFormat{order: f.order, red: v.RedMask, green: v.GreenMask, blue: v.BlueMask}
	if colour := v.RedMask | v.GreenMask | v.BlueMask; int(depth) > bits.OnesCount32(colour) {
		p.alpha = ^colour & (1<<depth - 1)
	}
	for _, pf := range f.formats {
		if pf.Depth == depth {
			p.bpp, p.pad = int(pf.BitsPerPixel), int(pf.ScanlinePad)
		}
	}
	if p.bpp != 8 && p.bpp != 16 && p.bpp != 24 && p.bpp != 32 {
		return pixelFormat{}, fmt.Errorf("depth %d is stored at %d bits a pixel, which tray icons are not read at", depth, p.bpp)
	}
	return p, nil
}

func channel(px, mask uint32) uint32 {
	if mask == 0 {
		return 0
	}
	v := (px & mask) >> bits.TrailingZeros32(mask)
	if width := bits.OnesCount32(mask); width != 8 {
		v = v * 255 / (1<<width - 1)
	}
	return v
}

func unpremultiply(c, a uint32) uint8 {
	return uint8(min(255, (c*255+a/2)/a))
}

func decodeImage(data []byte, size image.Point, f pixelFormat) (*image.NRGBA, error) {
	bytesPP := f.bpp / 8
	stride := (size.X*f.bpp + f.pad - 1) / f.pad * f.pad / 8
	if len(data) < stride*size.Y {
		return nil, fmt.Errorf("a %v image at %d bytes a row has %d bytes, want %d", size, stride, len(data), stride*size.Y)
	}
	img := image.NewNRGBA(image.Rectangle{Max: size})
	var word [4]byte
	for y := range size.Y {
		row := data[y*stride:]
		for x := range size.X {
			src := row[x*bytesPP : (x+1)*bytesPP]
			clear(word[:])
			if f.order == binary.BigEndian {
				copy(word[4-bytesPP:], src)
			} else {
				copy(word[:], src)
			}
			px := f.order.Uint32(word[:])
			r, g, b, a := channel(px, f.red), channel(px, f.green), channel(px, f.blue), uint32(255)
			if f.alpha != 0 {
				a = channel(px, f.alpha)
			}
			o := img.PixOffset(x, y)
			switch a {
			case 0:
				clear(img.Pix[o : o+4])
			case 255:
				img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = uint8(r), uint8(g), uint8(b), 255 //nolint:gosec // channels are bytes
			default:
				img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = unpremultiply(r, a), unpremultiply(g, a), unpremultiply(b, a), uint8(a)
			}
		}
	}
	return img, nil
}

func (c *xconn) painted(e xdamage.Notify) {
	xdamage.Subtract(c.x, e.Damage)
	win := xproto.Window(e.Drawable)
	size := image.Pt(min(e.Geometry.Dx(), trayIconSize), min(e.Geometry.Dy(), trayIconSize))
	if size.X <= 0 || size.Y <= 0 {
		return
	}
	r, err := xproto.GetImage(c.x, xproto.ImageFormatZPixmap, e.Drawable, 0, 0, uint16(size.X), uint16(size.Y), ^uint32(0)).Reply() //nolint:gosec // at most trayIconSize
	if err != nil {
		if hiddenOrGone(err) {
			return
		}
		c.report(fmt.Errorf("xwayland: read the pixels of tray icon %#x: %w", win, err))
		return
	}
	f, err := c.pixels.of(r.Depth, r.Visual)
	if err != nil {
		c.report(fmt.Errorf("xwayland: read the pixels of tray icon %#x: %w", win, err))
		return
	}
	img, err := decodeImage(r.Data, size, f)
	if err != nil {
		c.report(fmt.Errorf("xwayland: read the pixels of tray icon %#x: %w", win, err))
		return
	}
	c.post(func(m *wm) error { return m.trayPainted(win, img) })
}

func hiddenOrGone(err error) bool {
	_, window := errors.AsType[xproto.WindowError](err)
	_, drawable := errors.AsType[xproto.DrawableError](err)
	_, match := errors.AsType[xproto.MatchError](err)
	return window || drawable || match
}
